package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

const (
	muxHello          = 0x00000001
	muxNewStdio       = 0x10000008
	muxDenied         = 0x80000002
	muxFailure        = 0x80000003
	muxSessionOpened  = 0x80000006
	muxVersion        = 4
	muxProbeRequestID = 1
	muxMaxPacket      = 64 << 10
)

func probeForward(ctx context.Context, socket, host, port string) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer raw.Close()
	conn := raw.(*net.UnixConn)
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	if err := writeMuxPacket(conn, muxWords(muxHello, muxVersion)); err != nil {
		return err
	}
	hello, err := readMuxPacket(conn)
	if err != nil {
		return err
	}
	if len(hello) < 8 || binary.BigEndian.Uint32(hello) != muxHello || binary.BigEndian.Uint32(hello[4:]) != muxVersion {
		return errors.New("unsupported OpenSSH multiplexing protocol")
	}

	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return errors.New("invalid SSH forwarding port")
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()

	packet := muxWords(muxNewStdio, muxProbeRequestID, 0, uint32(len(host)))
	packet = append(packet, host...)
	packet = binary.BigEndian.AppendUint32(packet, uint32(n))
	if err := writeMuxPacket(conn, packet); err != nil {
		return err
	}
	for i := 0; i < 2; i++ {
		if _, _, err := conn.WriteMsgUnix([]byte{0}, syscall.UnixRights(int(devnull.Fd())), nil); err != nil {
			return err
		}
	}
	return readProbeReply(conn)
}

func muxWords(values ...uint32) []byte {
	buf := make([]byte, 0, 4*len(values))
	for _, v := range values {
		buf = binary.BigEndian.AppendUint32(buf, v)
	}
	return buf
}

func readMuxPacket(r io.Reader) ([]byte, error) {
	var length [4]byte
	if _, err := io.ReadFull(r, length[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(length[:])
	if n < 4 || n > muxMaxPacket {
		return nil, fmt.Errorf("invalid OpenSSH response length: %d", n)
	}
	packet := make([]byte, n)
	_, err := io.ReadFull(r, packet)
	return packet, err
}

func writeMuxPacket(w io.Writer, packet []byte) error {
	_, err := w.Write(append(muxWords(uint32(len(packet))), packet...))
	return err
}

func readProbeReply(r io.Reader) error {
	reply, err := readMuxPacket(r)
	if err != nil {
		return err
	}
	if len(reply) < 12 || binary.BigEndian.Uint32(reply[4:]) != muxProbeRequestID {
		return errors.New("invalid OpenSSH forwarding reply")
	}
	switch binary.BigEndian.Uint32(reply) {
	case muxSessionOpened:
		if len(reply) == 12 {
			return nil
		}
	case muxDenied, muxFailure:
		if binary.BigEndian.Uint32(reply[8:]) == uint32(len(reply)-12) && len(reply) > 12 {
			return fmt.Errorf("SSH channel refused: %s", reply[12:])
		}
	}
	return errors.New("invalid OpenSSH forwarding reply")
}
