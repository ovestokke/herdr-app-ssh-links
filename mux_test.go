package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProbeForward(t *testing.T) {
	refused := "Session open refused by peer"
	for _, tc := range []struct {
		name  string
		reply []byte
		want  string
	}{
		{"opens", muxWords(muxSessionOpened, muxProbeRequestID, 12), ""},
		{"server refuses", append(muxWords(muxFailure, muxProbeRequestID, uint32(len(refused))), refused...), refused},
		{"wrong request id", muxWords(muxSessionOpened, 99, 12), "invalid OpenSSH forwarding reply"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := os.MkdirTemp("/tmp", "ssh-links-test-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			path := filepath.Join(dir, "mux.sock")
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			deadline := time.Now().Add(3 * time.Second)
			_ = listener.SetDeadline(deadline)
			done := make(chan error, 1)
			go func() {
				conn, err := listener.AcceptUnix()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(deadline)
				done <- replyToProbe(conn, tc.reply)
			}()

			ctx, cancel := context.WithDeadline(context.Background(), deadline)
			defer cancel()
			err = probeForward(ctx, path, "::1", "4173")
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("probeForward() = %v, want %q", err, tc.want)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func replyToProbe(conn *net.UnixConn, reply []byte) error {
	hello := muxWords(muxHello, muxVersion)
	if p, err := readMuxPacket(conn); err != nil || !bytes.Equal(p, hello) {
		return fmt.Errorf("invalid hello: %x, %v", p, err)
	}
	if err := writeMuxPacket(conn, hello); err != nil {
		return err
	}
	want := []byte{0x10, 0, 0, 8, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 3, ':', ':', '1', 0, 0, 0x10, 0x4d}
	if p, err := readMuxPacket(conn); err != nil || !bytes.Equal(p, want) {
		return fmt.Errorf("invalid stdio request: %x, %v", p, err)
	}
	for i := 0; i < 2; i++ {
		var marker [1]byte
		oob := make([]byte, syscall.CmsgSpace(4))
		n, oobn, _, _, err := conn.ReadMsgUnix(marker[:], oob)
		if err != nil || n != 1 || oobn == 0 {
			return fmt.Errorf("failed to receive probe descriptor: %v", err)
		}
		messages, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err != nil || len(messages) != 1 {
			return fmt.Errorf("invalid probe control message: %v", err)
		}
		fds, err := syscall.ParseUnixRights(&messages[0])
		if err != nil || len(fds) != 1 {
			return fmt.Errorf("invalid descriptor list: %v", err)
		}
		_ = syscall.Close(fds[0])
	}
	return writeMuxPacket(conn, reply)
}
