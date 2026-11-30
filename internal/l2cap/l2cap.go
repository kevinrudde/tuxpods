// Package l2cap dials Bluetooth BR/EDR L2CAP sequenced-packet channels
// without cgo. The socket is non-blocking and driven by the Go netpoller, so
// an idle connection costs no thread and no wakeups.
package l2cap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Addr is a Bluetooth device address in display order (AA:BB:CC:DD:EE:FF).
type Addr [6]byte

func (a Addr) String() string { return net.HardwareAddr(a[:]).String() }

// ParseAddr accepts colon or underscore separated hex pairs.
func ParseAddr(s string) (Addr, error) {
	var a Addr

	hw, err := net.ParseMAC(strings.ReplaceAll(s, "_", ":"))
	if err != nil || len(hw) != len(a) {
		return a, fmt.Errorf("invalid bluetooth address %q", s)
	}

	copy(a[:], hw)

	return a, nil
}

// Conn is a connected L2CAP channel. Each Read returns one whole packet.
type Conn struct{ f *os.File }

// Dial connects to psm on addr. Cancelling ctx aborts a pending connect.
func Dial(ctx context.Context, addr Addr, psm uint16) (*Conn, error) {
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_SEQPACKET|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, unix.BTPROTO_L2CAP)
	if err != nil {
		return nil, fmt.Errorf("open l2cap socket: %w", err)
	}

	f := os.NewFile(uintptr(fd), "l2cap")

	// x/sys reverses the address into the kernel's little-endian layout.
	sa := &unix.SockaddrL2{PSM: psm, Addr: addr, AddrType: unix.BDADDR_BREDR}
	if err := unix.Connect(fd, sa); err != nil && !errors.Is(err, unix.EINPROGRESS) {
		_ = f.Close()

		return nil, fmt.Errorf("connect to %s psm %#x: %w", addr, psm, err)
	}

	if err := awaitConnected(ctx, f); err != nil {
		_ = f.Close()

		return nil, fmt.Errorf("connect to %s psm %#x: %w", addr, psm, err)
	}

	return &Conn{f: f}, nil
}

func awaitConnected(ctx context.Context, f *os.File) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}

	stop := context.AfterFunc(ctx, func() { _ = f.Close() })
	defer stop()

	var connErr error

	waitErr := rc.Write(func(fd uintptr) bool {
		soErr, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_ERROR)

		switch {
		case err != nil:
			connErr = err
		case soErr != 0:
			connErr = unix.Errno(soErr)
		default:
			// BlueZ reports POLLOUT only once the channel is connected.
			fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}} //nolint:gosec // fd fits int32

			if n, err := unix.Poll(fds, 0); err == nil && n == 0 {
				return false
			}
		}

		return true
	})

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if waitErr != nil {
		return waitErr
	}

	return connErr
}

func (c *Conn) Read(p []byte) (int, error)  { return c.f.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return c.f.Write(p) }

// Close closes the channel and unblocks pending Reads.
func (c *Conn) Close() error { return c.f.Close() }

// SetReadDeadline bounds the next Reads; a zero time clears the deadline.
func (c *Conn) SetReadDeadline(t time.Time) error { return c.f.SetReadDeadline(t) }
