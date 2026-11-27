package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

type tunnelInfo struct {
	ID      string `json:"id"`
	Machine string `json:"machine"`
	Host    string `json:"host"`
	Port    string `json:"port"`
}

type tunnel struct {
	tunnelInfo
	target string
	cmd    *exec.Cmd
	done   chan struct{}
}

type manager struct {
	operations sync.Mutex
	mu         sync.Mutex
	tunnels    map[string]*tunnel
}

func (m *manager) list() []tunnelInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := make([]tunnelInfo, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		if !t.exited() {
			rows = append(rows, t.tunnelInfo)
		}
	}
	slices.SortFunc(rows, func(a, b tunnelInfo) int {
		return strings.Compare(a.Machine+":"+a.Host+":"+a.Port, b.Machine+":"+b.Host+":"+b.Port)
	})
	return rows
}

func (t *tunnel) exited() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *tunnel) stop() {
	_ = t.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-t.done:
	case <-time.After(time.Second):
		_ = t.cmd.Process.Kill()
		<-t.done
	}
}

func (m *manager) stop(id string) {
	m.operations.Lock()
	defer m.operations.Unlock()
	m.mu.Lock()
	t := m.tunnels[id]
	m.mu.Unlock()
	if t != nil {
		t.stop()
	}
}

func (m *manager) shutdown() {
	m.operations.Lock()
	defer m.operations.Unlock()
	m.mu.Lock()
	var children []*tunnel
	for _, t := range m.tunnels {
		children = append(children, t)
	}
	m.mu.Unlock()
	for _, t := range children {
		t.stop()
	}
}

func (m *manager) open(ctx context.Context, req request) error {
	host, port, ok := endpoint(req.URL)
	if !ok || req.Machine == "" {
		return errors.New("not a remote HTTP(S) loopback link")
	}
	targetHost, options, err := destination(req.Target)
	if err != nil {
		return err
	}
	m.operations.Lock()
	defer m.operations.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	for _, t := range m.tunnels {
		if t.Machine == req.Machine && t.target == req.Target && t.Host == host && t.Port == port && !t.exited() {
			m.mu.Unlock()
			return t.verify(ctx)
		}
	}
	m.mu.Unlock()

	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	id := hex.EncodeToString(token[:])
	socket := sshSocket(id)
	args := []string{"-M", "-N", "-T", "-S", socket,
		"-o", "ControlPersist=no", "-o", "ForkAfterAuthentication=no",
		"-o", "ClearAllForwardings=yes", "-o", "GatewayPorts=no",
		"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "PermitLocalCommand=no", "-o", "ForwardAgent=no",
		"-o", "ConnectTimeout=8", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
	}
	args = append(args, options...)
	cmd := exec.Command("ssh", append(args, "--", targetHost)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = time.Second
	var log shortLog
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start OpenSSH: %w", err)
	}
	t := &tunnel{tunnelInfo{id, req.Machine, host, port}, req.Target, cmd, make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		_ = os.Remove(socket)
		close(t.done)
		m.mu.Lock()
		delete(m.tunnels, id)
		m.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	if err := waitForMaster(ctx, t, socket); err != nil {
		t.stop()
		if detail := strings.TrimSpace(log.String()); detail != "" {
			return fmt.Errorf("SSH could not connect: %s", detail)
		}
		return err
	}
	for _, spec := range forwardSpecs(host, port) {
		if err := control(ctx, socket, "forward", "-L", spec); err != nil {
			t.stop()
			if strings.Contains(log.String()+err.Error(), "Address already in use") {
				return fmt.Errorf("local port %s is already in use; the link was not opened", port)
			}
			return fmt.Errorf("could not bind loopback port %s: %w", port, err)
		}
	}
	if err := t.verify(ctx); err != nil {
		t.stop()
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.exited() {
		return errors.New("SSH closed before the tunnel was ready")
	}
	m.tunnels[id] = t
	return nil
}

func (t *tunnel) verify(ctx context.Context) error {
	if err := probeForward(ctx, sshSocket(t.ID), t.Host, t.Port); err != nil {
		return fmt.Errorf("SSH could not reach %s on %s: %w", net.JoinHostPort(t.Host, t.Port), t.Machine, err)
	}
	return nil
}

func sshSocket(id string) string { return "ssh-" + id + ".sock" }

func control(ctx context.Context, socket, action string, options ...string) error {
	args := append([]string{"-F", "/dev/null", "-S", socket, "-O", action}, options...)
	cmd := exec.CommandContext(ctx, "ssh", append(args, "--", "localhost")...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) != 0 {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return err
}

func waitForMaster(ctx context.Context, t *tunnel, socket string) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-t.done:
			return errors.New("SSH closed before the tunnel was ready")
		case <-ctx.Done():
			return errors.New("timed out connecting over SSH")
		case <-ticker.C:
			if _, err := os.Stat(socket); err == nil && control(ctx, socket, "check") == nil {
				return nil
			}
		}
	}
}

type shortLog struct{ buf bytes.Buffer }

func (l *shortLog) Write(p []byte) (int, error) {
	if room := 4096 - l.buf.Len(); room > 0 {
		_, _ = l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (l *shortLog) String() string { return l.buf.String() }
