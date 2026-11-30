// Package bluez reports AirPods connection changes from BlueZ's D-Bus
// signals. It subscribes once and sleeps until BlueZ emits something.
package bluez

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/kevin/tuxpods/internal/aap"
)

const (
	service   = "org.bluez"
	deviceIfc = "org.bluez.Device1"
	propsIfc  = "org.freedesktop.DBus.Properties"
	omIfc     = "org.freedesktop.DBus.ObjectManager"
)

// Device is the BlueZ view of one Bluetooth device.
type Device struct {
	Path      dbus.ObjectPath
	Address   string
	Name      string
	Connected bool
	aapUUID   bool
}

// Watcher follows BlueZ for connection changes of matching devices.
type Watcher struct {
	conn    *dbus.Conn
	devices map[dbus.ObjectPath]*Device
	address string
}

// New creates a watcher. A non-empty address restricts it to one device;
// otherwise every device that offers the AAP service UUID qualifies.
func New(address string) (*Watcher, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to system bus: %w", err)
	}

	return &Watcher{conn: conn, devices: map[dbus.ObjectPath]*Device{}, address: address}, nil
}

// Close releases the D-Bus connection.
func (w *Watcher) Close() error { return w.conn.Close() }

// Run sends the current state of each matching device, then every change.
func (w *Watcher) Run(ctx context.Context, out chan<- Device) error {
	sigs := make(chan *dbus.Signal, 16)

	w.conn.Signal(sigs)
	defer w.conn.RemoveSignal(sigs)

	if err := w.subscribe(); err != nil {
		return err
	}

	if err := w.loadExisting(ctx, out); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case s := <-sigs:
			if s == nil {
				return nil
			}

			w.handle(ctx, s, out)
		}
	}
}

func (w *Watcher) subscribe() error {
	rules := []string{
		"type='signal',sender='" + service + "',interface='" + propsIfc + "',member='PropertiesChanged',arg0='" + deviceIfc + "'",
		"type='signal',sender='" + service + "',interface='" + omIfc + "',member='InterfacesAdded'",
	}

	for _, rule := range rules {
		if err := w.conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, rule).Err; err != nil {
			return fmt.Errorf("subscribe to bluez signals: %w", err)
		}
	}

	return nil
}

func (w *Watcher) loadExisting(ctx context.Context, out chan<- Device) error {
	var managed map[dbus.ObjectPath]map[string]map[string]dbus.Variant

	if err := w.conn.Object(service, "/").Call(omIfc+".GetManagedObjects", 0).Store(&managed); err != nil {
		return fmt.Errorf("list bluez devices: %w", err)
	}

	for path, ifcs := range managed {
		if props, ok := ifcs[deviceIfc]; ok {
			w.apply(ctx, path, props, out)
		}
	}

	return nil
}

func (w *Watcher) handle(ctx context.Context, s *dbus.Signal, out chan<- Device) {
	if len(s.Body) < 2 {
		return
	}

	switch s.Name {
	case propsIfc + ".PropertiesChanged":
		iface, _ := s.Body[0].(string)
		props, _ := s.Body[1].(map[string]dbus.Variant)

		if iface == deviceIfc && props != nil {
			w.apply(ctx, s.Path, props, out)
		}
	case omIfc + ".InterfacesAdded":
		path, _ := s.Body[0].(dbus.ObjectPath)
		ifcs, _ := s.Body[1].(map[string]map[string]dbus.Variant)

		if props, ok := ifcs[deviceIfc]; ok {
			w.apply(ctx, path, props, out)
		}
	}
}

func (w *Watcher) apply(ctx context.Context, path dbus.ObjectPath, props map[string]dbus.Variant, out chan<- Device) {
	d := w.devices[path]
	if d == nil {
		d = &Device{Path: path}
		w.devices[path] = d
	}

	prevConnected := d.Connected

	for k, v := range props {
		switch k {
		case "Address":
			d.Address, _ = v.Value().(string)
		case "Name":
			d.Name, _ = v.Value().(string)
		case "Connected":
			d.Connected, _ = v.Value().(bool)
		case "UUIDs":
			uuids, _ := v.Value().([]string)
			d.aapUUID = slices.ContainsFunc(uuids, func(u string) bool { return strings.EqualFold(u, aap.UUID) })
		}
	}

	if !w.matches(d) {
		return
	}

	if _, connectedChanged := props["Connected"]; !connectedChanged && prevConnected == d.Connected {
		return
	}

	select {
	case out <- *d:
	case <-ctx.Done():
	}
}

func (w *Watcher) matches(d *Device) bool {
	if w.address != "" {
		return strings.EqualFold(d.Address, w.address)
	}

	return d.aapUUID
}
