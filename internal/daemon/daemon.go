// Package daemon ties BlueZ connection events to one AAP session per pair of
// AirPods and reacts to the packets they send.
package daemon

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kevin/tuxpods/internal/aap"
	"github.com/kevin/tuxpods/internal/bluez"
	"github.com/kevin/tuxpods/internal/l2cap"
)

const (
	maxDialAttempts  = 6
	initialBackoff   = time.Second
	handshakeTimeout = 10 * time.Second
	maxPacketSize    = 1024
)

// ErrNotConnected is returned by Send while no AirPods session is active.
var ErrNotConnected = errors.New("airpods not connected")

// Config controls the daemon.
type Config struct {
	// Address restricts the daemon to one device. Empty matches any AirPods.
	Address          string
	PauseWhen        PauseWhen
	DuckConversation bool
	Log              *slog.Logger
}

// Daemon owns the lifecycle of AAP sessions and the shared device state.
type Daemon struct {
	cfg    Config
	player Player
	log    *slog.Logger

	mu    sync.Mutex
	state State
	conn  *l2cap.Conn
	subs  map[chan State]struct{}
}

// New validates cfg and returns a daemon that controls player.
func New(cfg Config, player Player) (*Daemon, error) {
	if _, err := ParsePauseWhen(string(cfg.PauseWhen)); err != nil {
		return nil, err
	}

	log := cfg.Log
	if log == nil {
		log = slog.Default()
	}

	return &Daemon{cfg: cfg, player: player, log: log, subs: map[chan State]struct{}{}}, nil
}

// Run follows BlueZ until ctx ends. It returns nil on a clean shutdown.
func (d *Daemon) Run(ctx context.Context) error {
	watcher, err := bluez.New(d.cfg.Address)
	if err != nil {
		return err
	}
	defer func() { _ = watcher.Close() }()

	devices := make(chan bluez.Device)
	watchErr := make(chan error, 1)

	go func() { watchErr <- watcher.Run(ctx, devices) }()

	var current *activeSession

	defer func() { current.stop() }()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-watchErr:
			if err == nil || errors.Is(err, context.Canceled) {
				return nil
			}

			return fmt.Errorf("watch bluez: %w", err)
		case dev := <-devices:
			current.stop()

			current = nil

			if !dev.Connected {
				d.reset()

				continue
			}

			current = d.startSession(ctx, dev)
		}
	}
}

type activeSession struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// stop cancels the session and waits for it. It is safe on a nil receiver.
func (s *activeSession) stop() {
	if s == nil {
		return
	}

	s.cancel()
	<-s.done
}

func (d *Daemon) startSession(ctx context.Context, dev bluez.Device) *activeSession {
	ctx, cancel := context.WithCancel(ctx)
	s := &activeSession{cancel: cancel, done: make(chan struct{})}

	go func() {
		defer close(s.done)

		d.session(ctx, dev)
	}()

	return s
}

func (d *Daemon) session(ctx context.Context, dev bluez.Device) {
	log := d.log.With("device", dev.Address)

	addr, err := l2cap.ParseAddr(dev.Address)
	if err != nil {
		log.Error("skip device", "err", err)

		return
	}

	defer d.reset()

	backoff := initialBackoff

	for attempt := 1; attempt <= maxDialAttempts; attempt++ {
		conn, err := l2cap.Dial(ctx, addr, aap.PSM)
		if err == nil {
			log.Info("aap connected")
			d.attach(conn, dev)

			err = d.readLoop(ctx, conn)

			d.detach(conn)

			if ctx.Err() != nil {
				return
			}

			log.Info("aap session ended", "err", err)

			backoff = initialBackoff
		} else {
			log.Debug("dial failed", "attempt", attempt, "err", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}

		backoff *= 2
	}

	log.Warn("giving up until the device reconnects")
}

func (d *Daemon) readLoop(ctx context.Context, conn *l2cap.Conn) error {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if _, err := conn.Write(aap.Handshake); err != nil {
		return fmt.Errorf("send handshake: %w", err)
	}

	if err := conn.SetReadDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return fmt.Errorf("set handshake deadline: %w", err)
	}

	ears := &earPolicy{player: d.player, when: d.cfg.PauseWhen}

	var duck volumeDucker

	buf := make([]byte, maxPacketSize)

	for {
		n, err := conn.Read(buf)
		if err != nil {
			return fmt.Errorf("read packet: %w", err)
		}

		ev, ok := aap.Parse(buf[:n])
		if !ok {
			d.log.Debug("unhandled packet", "hex", hex.EncodeToString(buf[:n]))

			continue
		}

		if err := d.react(ctx, conn, ev, ears, &duck); err != nil {
			return err
		}
	}
}

func (d *Daemon) react(ctx context.Context, conn *l2cap.Conn, ev aap.Event, ears *earPolicy, duck *volumeDucker) error {
	switch e := ev.(type) {
	case aap.HandshakeAck:
		return write(conn, aap.SetSpecificFeatures)
	case aap.FeaturesAck:
		if err := conn.SetReadDeadline(time.Time{}); err != nil {
			return fmt.Errorf("clear handshake deadline: %w", err)
		}

		return write(conn, aap.RequestNotification)
	case aap.EarDetection:
		ears.update(e)
	case aap.Speaking:
		if d.cfg.DuckConversation {
			duck.set(ctx, e.Active)
		}
	}

	d.mu.Lock()
	d.state.apply(ev)
	d.publishLocked()
	d.mu.Unlock()

	return nil
}

func write(conn *l2cap.Conn, pkt []byte) error {
	if _, err := conn.Write(pkt); err != nil {
		return fmt.Errorf("write packet: %w", err)
	}

	return nil
}

func (d *Daemon) attach(conn *l2cap.Conn, dev bluez.Device) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.conn = conn
	d.state = State{Connected: true, Name: dev.Name, Address: dev.Address}
	d.publishLocked()
}

func (d *Daemon) detach(conn *l2cap.Conn) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conn == conn {
		d.conn = nil
	}

	_ = conn.Close()
}

func (d *Daemon) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.state = State{}
	d.publishLocked()
}

// Send writes a command packet to the connected AirPods.
func (d *Daemon) Send(pkt []byte) error {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()

	if conn == nil {
		return ErrNotConnected
	}

	return write(conn, pkt)
}

// Snapshot returns a copy of the current state.
func (d *Daemon) Snapshot() State {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.state.clone()
}

// Subscribe returns a channel that holds the latest state, starting with the
// current one. Call the returned function to unsubscribe.
func (d *Daemon) Subscribe() (states <-chan State, unsubscribe func()) {
	ch := make(chan State, 1)

	d.mu.Lock()

	d.subs[ch] = struct{}{}
	ch <- d.state.clone()
	d.mu.Unlock()

	return ch, func() {
		d.mu.Lock()
		delete(d.subs, ch)
		d.mu.Unlock()
	}
}

// publishLocked replaces any unread value so slow subscribers see the latest
// state and never block the read loop.
func (d *Daemon) publishLocked() {
	s := d.state.clone()

	for ch := range d.subs {
		select {
		case <-ch:
		default:
		}

		ch <- s
	}
}
