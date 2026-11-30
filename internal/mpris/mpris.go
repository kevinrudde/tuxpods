// Package mpris pauses and resumes media players on demand. It only touches
// the session bus when asked, never in the background.
package mpris

import (
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	prefix    = "org.mpris.MediaPlayer2."
	objPath   = "/org/mpris/MediaPlayer2"
	playerIfc = "org.mpris.MediaPlayer2.Player"
)

// Controller pauses and resumes MPRIS players over the session bus.
type Controller struct{ conn *dbus.Conn }

// New connects to the session bus.
func New() (*Controller, error) {
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect to session bus: %w", err)
	}

	return &Controller{c}, nil
}

// Close releases the D-Bus connection.
func (c *Controller) Close() error { return c.conn.Close() }

func (c *Controller) players() []string {
	var names []string
	if err := c.conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return nil
	}

	out := names[:0]
	for _, n := range names {
		if strings.HasPrefix(n, prefix) && n != prefix+"playerctld" {
			out = append(out, n)
		}
	}

	return out
}

// PauseAll pauses every playing player and returns the names it paused.
func (c *Controller) PauseAll() []string {
	var paused []string

	for _, name := range c.players() {
		obj := c.conn.Object(name, objPath)

		v, err := obj.GetProperty(playerIfc + ".PlaybackStatus")
		if err != nil || v.Value() != "Playing" {
			continue
		}

		if obj.Call(playerIfc+".Pause", 0).Err == nil {
			paused = append(paused, name)
		}
	}

	return paused
}

// Resume plays the named players that are still paused.
func (c *Controller) Resume(names []string) {
	for _, name := range names {
		obj := c.conn.Object(name, objPath)

		v, err := obj.GetProperty(playerIfc + ".PlaybackStatus")
		if err != nil || v.Value() != "Paused" {
			continue
		}

		obj.Call(playerIfc+".Play", 0)
	}
}
