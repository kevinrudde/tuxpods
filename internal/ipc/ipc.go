// Package ipc exposes the daemon over a Unix socket. A client sends one JSON
// request; status, noise and set get one JSON reply, watch gets a stream.
package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/kevin/tuxpods/internal/aap"
	"github.com/kevin/tuxpods/internal/daemon"
)

const (
	socketName     = "tuxpods.sock"
	requestTimeout = 5 * time.Second
)

// ErrNotRunning means no daemon listens on the socket.
var ErrNotRunning = errors.New("tuxpods daemon is not running")

// Request is one client command.
type Request struct {
	Cmd     string `json:"cmd"`
	Name    string `json:"name,omitempty"`
	Value   string `json:"value,omitempty"`
	Enabled bool   `json:"enabled,omitempty"`
}

// Response answers a Request. A watch stream sends many.
type Response struct {
	Error string        `json:"error,omitempty"`
	State *daemon.State `json:"state,omitempty"`
}

// Backend is what the server needs from the daemon.
type Backend interface {
	Snapshot() daemon.State
	Subscribe() (states <-chan daemon.State, unsubscribe func())
	Send(pkt []byte) error
}

// SocketPath is the per-user socket location. It requires XDG_RUNTIME_DIR,
// which systemd creates with mode 0700.
func SocketPath() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}

	return filepath.Join(dir, socketName), nil
}

// Serve answers clients on path until ctx ends.
func Serve(ctx context.Context, path string, b Backend) error {
	_ = os.Remove(path)

	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", path, err)
	}
	defer func() { _ = os.Remove(path) }()

	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()

		return fmt.Errorf("restrict socket permissions: %w", err)
	}

	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()

	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("accept client: %w", err)
		}

		go serveConn(ctx, c, b)
	}
}

func serveConn(ctx context.Context, c net.Conn, b Backend) {
	defer func() { _ = c.Close() }()

	_ = c.SetReadDeadline(time.Now().Add(requestTimeout))

	var req Request
	if err := json.NewDecoder(bufio.NewReader(c)).Decode(&req); err != nil {
		return
	}

	_ = c.SetReadDeadline(time.Time{})

	enc := json.NewEncoder(c)

	switch req.Cmd {
	case "status":
		s := b.Snapshot()
		_ = enc.Encode(Response{State: &s})
	case "watch":
		watch(ctx, c, enc, b)
	case "noise":
		pkt, err := noisePacket(req.Value)
		_ = enc.Encode(command(b, pkt, err))
	case "set":
		pkt, err := settingPacket(req.Name, req.Enabled)
		_ = enc.Encode(command(b, pkt, err))
	default:
		_ = enc.Encode(Response{Error: "unknown command " + req.Cmd})
	}
}

func watch(ctx context.Context, c net.Conn, enc *json.Encoder, b Backend) {
	states, unsubscribe := b.Subscribe()
	defer unsubscribe()

	// The client sends nothing more, so a read only returns when it hangs up.
	gone := make(chan struct{})

	go func() {
		_, _ = c.Read(make([]byte, 1))

		close(gone)
	}()

	for {
		select {
		case s := <-states:
			if enc.Encode(Response{State: &s}) != nil {
				return
			}
		case <-gone:
			return
		case <-ctx.Done():
			return
		}
	}
}

func noisePacket(value string) ([]byte, error) {
	mode, ok := aap.ParseNoiseMode(value)
	if !ok {
		return nil, fmt.Errorf("unknown noise mode %q", value)
	}

	return aap.SetNoiseMode(mode), nil
}

func settingPacket(name string, enabled bool) ([]byte, error) {
	setting, ok := aap.ParseSetting(name)
	if !ok {
		return nil, fmt.Errorf("unknown setting %q", name)
	}

	return aap.SetBool(setting, enabled), nil
}

func command(b Backend, pkt []byte, err error) Response {
	if err == nil {
		err = b.Send(pkt)
	}

	if err != nil {
		return Response{Error: err.Error()}
	}

	return Response{}
}

// Call sends req to the daemon at path and returns a decoder for the replies.
// The caller must close the connection.
func Call(ctx context.Context, path string, req Request) (*json.Decoder, net.Conn, error) {
	c, err := (&net.Dialer{Timeout: requestTimeout}).DialContext(ctx, "unix", path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, net.ErrClosed) {
			return nil, nil, ErrNotRunning
		}

		return nil, nil, fmt.Errorf("connect to daemon: %w", err)
	}

	if err := json.NewEncoder(c).Encode(req); err != nil {
		_ = c.Close()

		return nil, nil, fmt.Errorf("send request: %w", err)
	}

	return json.NewDecoder(c), c, nil
}
