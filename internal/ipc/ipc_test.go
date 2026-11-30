package ipc_test

import (
	"context"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kevin/tuxpods/internal/daemon"
	"github.com/kevin/tuxpods/internal/ipc"
)

const cmdNoise = "noise"

type fakeBackend struct {
	state daemon.State
	sent  chan []byte
	err   error
}

func (f *fakeBackend) Snapshot() daemon.State { return f.state }

func (f *fakeBackend) Subscribe() (<-chan daemon.State, func()) {
	ch := make(chan daemon.State, 1)
	ch <- f.state

	return ch, func() {}
}

func (f *fakeBackend) Send(pkt []byte) error {
	if f.err != nil {
		return f.err
	}

	f.sent <- pkt

	return nil
}

func serve(t *testing.T, b ipc.Backend) string {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "tuxpods.sock")
	done := make(chan error, 1)

	go func() { done <- ipc.Serve(ctx, path, b) }()

	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	require.Eventually(t, func() bool {
		_, conn, err := ipc.Call(ctx, path, ipc.Request{Cmd: "status"})
		if err == nil {
			_ = conn.Close()
		}

		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	return path
}

func roundTrip(t *testing.T, path string, req ipc.Request) ipc.Response {
	t.Helper()

	dec, conn, err := ipc.Call(t.Context(), path, req)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	var resp ipc.Response
	require.NoError(t, dec.Decode(&resp))

	return resp
}

func TestServe_status(t *testing.T) {
	t.Parallel()

	path := serve(t, &fakeBackend{state: daemon.State{Connected: true, Name: "Pods"}})

	resp := roundTrip(t, path, ipc.Request{Cmd: "status"})

	require.NotNil(t, resp.State)
	assert.Equal(t, "Pods", resp.State.Name)
	assert.Empty(t, resp.Error)
}

func TestServe_commands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		req     ipc.Request
		wantHex string
		wantErr string
	}{
		{"noise", ipc.Request{Cmd: cmdNoise, Value: "anc"}, "0400040009000d02000000", ""},
		{"setting on", ipc.Request{Cmd: "set", Name: "conversation-awareness", Enabled: true}, "0400040009002801000000", ""},
		{"setting off", ipc.Request{Cmd: "set", Name: "volume-swipe"}, "0400040009002502000000", ""},
		{"bad noise mode", ipc.Request{Cmd: cmdNoise, Value: "loud"}, "", `unknown noise mode "loud"`},
		{"bad setting", ipc.Request{Cmd: "set", Name: "magic"}, "", `unknown setting "magic"`},
		{"bad command", ipc.Request{Cmd: "reboot"}, "", "unknown command reboot"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := &fakeBackend{sent: make(chan []byte, 1)}
			path := serve(t, backend)

			resp := roundTrip(t, path, tt.req)

			assert.Equal(t, tt.wantErr, resp.Error)

			if tt.wantHex == "" {
				assert.Empty(t, backend.sent)

				return
			}

			assert.Equal(t, tt.wantHex, hexString(<-backend.sent))
		})
	}
}

func TestServe_reportsBackendError(t *testing.T) {
	t.Parallel()

	path := serve(t, &fakeBackend{err: daemon.ErrNotConnected})

	resp := roundTrip(t, path, ipc.Request{Cmd: cmdNoise, Value: "off"})

	assert.Equal(t, daemon.ErrNotConnected.Error(), resp.Error)
}

func TestCall_daemonNotRunning(t *testing.T) {
	t.Parallel()

	_, _, err := ipc.Call(t.Context(), filepath.Join(t.TempDir(), "missing.sock"), ipc.Request{Cmd: "status"})

	assert.ErrorIs(t, err, ipc.ErrNotRunning)
}

func hexString(b []byte) string { return hex.EncodeToString(b) }
