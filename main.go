package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"syscall"
	"time"
)

const supervisorSocket = "supervisor.sock"

var ownedSocket = regexp.MustCompile(`^ssh-[0-9a-f]{16}\.sock$`)

type request struct {
	Action, Machine, Target, URL, ID string
}

type response struct {
	Error   string       `json:"error,omitempty"`
	Tunnels []tunnelInfo `json:"tunnels"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 2 || !filepath.IsAbs(args[0]) {
		return errors.New("expected the absolute app state directory and an SSH Links command")
	}
	state := args[0]
	req := request{Action: args[1]}
	fields := args[2:]
	opener := ""
	switch {
	case req.Action == "open" && len(fields) == 3:
		req.Machine, req.Target, req.URL = fields[0], fields[1], fields[2]
		if _, _, ok := endpoint(req.URL); !ok {
			os.Exit(10)
		}
		var err error
		opener, err = browser()
		if err != nil {
			return err
		}
	case (req.Action == "list" || req.Action == "serve") && len(fields) == 0:
	case req.Action == "stop" && len(fields) == 1:
		req.ID = fields[0]
	default:
		return errors.New("invalid SSH Links command")
	}
	if req.Action == "open" {
		if err := os.Mkdir(state, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	info, err := os.Lstat(state)
	if errors.Is(err, os.ErrNotExist) && req.Action == "list" {
		return json.NewEncoder(os.Stdout).Encode(response{Tunnels: []tunnelInfo{}})
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return errors.New("SSH Links state directory must be private and owned by you")
	}
	if err := os.Chdir(state); err != nil {
		return err
	}
	if req.Action == "serve" {
		return serve()
	}
	conn, err := dial()
	if req.Action == "open" && noSupervisor(err) {
		conn, err = startSupervisor(state)
	}
	if req.Action == "list" && noSupervisor(err) {
		return json.NewEncoder(os.Stdout).Encode(response{Tunnels: []tunnelInfo{}})
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(22 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	var reply response
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return err
	}
	if reply.Error != "" {
		return errors.New(reply.Error)
	}
	if req.Action == "open" {
		return openBrowser(opener, req.URL)
	}
	return json.NewEncoder(os.Stdout).Encode(reply)
}

func dial() (net.Conn, error) { return net.DialTimeout("unix", supervisorSocket, time.Second) }

func noSupervisor(err error) bool {
	return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED)
}

func startSupervisor(state string) (net.Conn, error) {
	lock, err := os.OpenFile("start.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	if conn, err := dial(); !noSupervisor(err) {
		return conn, err
	}
	if err := os.Remove(supervisorSocket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, state, "serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case err := <-done:
			return nil, fmt.Errorf("SSH Links supervisor stopped during startup: %v", err)
		case <-deadline.C:
			_ = cmd.Process.Kill()
			<-done
			return nil, errors.New("SSH Links supervisor did not start")
		case <-ticker.C:
			if conn, err := dial(); err == nil {
				return conn, nil
			}
		}
	}
}

func serve() error {
	listener, err := net.Listen("unix", supervisorSocket)
	if err != nil {
		return err
	}
	m := &manager{tunnels: make(map[string]*tunnel)}
	defer m.shutdown()
	var inFlight sync.WaitGroup
	defer inFlight.Wait()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	cleanUpOldMasters(ctx)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		inFlight.Add(1)
		go func() {
			defer inFlight.Done()
			handle(ctx, conn, m)
		}()
	}
}

func cleanUpOldMasters(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	entries, _ := os.ReadDir(".")
	for _, entry := range entries {
		if entry.Type()&os.ModeSocket != 0 && ownedSocket.MatchString(entry.Name()) && ctx.Err() == nil {
			_ = control(ctx, entry.Name(), "exit")
		}
	}
}

func handle(ctx context.Context, conn net.Conn, m *manager) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(22 * time.Second))
	var req request
	if err := json.NewDecoder(io.LimitReader(conn, 128<<10)).Decode(&req); err != nil {
		return
	}
	var reply response
	switch req.Action {
	case "open":
		ctx, cancel := context.WithTimeout(ctx, 19*time.Second)
		defer cancel()
		if err := m.open(ctx, req); err != nil {
			reply.Error = err.Error()
		}
	case "list":
		reply.Tunnels = m.list()
	case "stop":
		m.stop(req.ID)
		reply.Tunnels = m.list()
	default:
		reply.Error = "unknown SSH Links command"
	}
	_ = json.NewEncoder(conn).Encode(reply)
}

func browser() (string, error) {
	if runtime.GOOS == "darwin" {
		return exec.LookPath("/usr/bin/open")
	}
	return exec.LookPath("xdg-open")
}

func openBrowser(path, url string) error {
	cmd := exec.Command(path, url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("default browser: %w", err)
		}
	case <-time.After(time.Second):
	}
	return nil
}
