// Package aap implements the Apple Accessory Protocol spoken by AirPods over
// an L2CAP channel. Packet layouts follow the LibrePods reverse engineering.
package aap

import "bytes"

const unknownName = "unknown"

const (
	// PSM is the L2CAP port AirPods serve AAP on.
	PSM uint16 = 0x1001
	// UUID is the SDP service UUID BlueZ lists for AAP-capable devices.
	UUID = "74ec2172-0bad-4d01-8f77-997b2be0722a"
)

// Packets the host sends while opening a session, in order.
var (
	// Handshake starts the session.
	Handshake           = []byte{0x00, 0x00, 0x04, 0x00, 0x01, 0x00, 0x02, 0x00, 0, 0, 0, 0, 0, 0, 0, 0}
	SetSpecificFeatures = []byte{0x04, 0x00, 0x04, 0x00, 0x4d, 0x00, 0xd7, 0x00, 0, 0, 0, 0, 0, 0}
	RequestNotification = []byte{0x04, 0x00, 0x04, 0x00, 0x0f, 0x00, 0xff, 0xff, 0xff, 0xff, 0xff}

	handshakeAck = []byte{0x01, 0x00, 0x04, 0x00}
	featuresAck  = []byte{0x04, 0x00, 0x04, 0x00, 0x2b, 0x00}
	earHeader    = []byte{0x04, 0x00, 0x04, 0x00, 0x06, 0x00}
	batteryHdr   = []byte{0x04, 0x00, 0x04, 0x00, 0x04, 0x00}
	controlHdr   = []byte{0x04, 0x00, 0x04, 0x00, 0x09, 0x00}
	awarenessHdr = []byte{0x04, 0x00, 0x04, 0x00, 0x4b, 0x00, 0x02, 0x00, 0x01}
)

// NoiseMode is the AirPods listening mode.
type NoiseMode byte

// Noise modes as they appear on the wire.
const (
	NoiseOff          NoiseMode = 1
	NoiseCancellation NoiseMode = 2
	Transparency      NoiseMode = 3
	Adaptive          NoiseMode = 4
)

func (m NoiseMode) String() string {
	switch m {
	case NoiseOff:
		return "off"
	case NoiseCancellation:
		return "anc"
	case Transparency:
		return "transparency"
	case Adaptive:
		return "adaptive"
	}

	return unknownName
}

// ParseNoiseMode maps a mode name such as "anc" to its NoiseMode.
func ParseNoiseMode(s string) (NoiseMode, bool) {
	for m := NoiseOff; m <= Adaptive; m++ {
		if m.String() == s {
			return m, true
		}
	}

	return 0, false
}

// Setting identifies a boolean control command.
type Setting byte

// Boolean settings the AirPods report and accept.
const (
	OneBudANC             Setting = 0x1b
	VolumeSwipe           Setting = 0x25
	AdaptiveVolume        Setting = 0x26
	ConversationAwareness Setting = 0x28
)

var settingNames = map[Setting]string{
	OneBudANC:             "one-bud-anc",
	VolumeSwipe:           "volume-swipe",
	AdaptiveVolume:        "adaptive-volume",
	ConversationAwareness: "conversation-awareness",
}

func (s Setting) String() string { return settingNames[s] }

// ParseSetting maps a setting name to its Setting.
func ParseSetting(name string) (Setting, bool) {
	for s, n := range settingNames {
		if n == name {
			return s, true
		}
	}

	return 0, false
}

func control(id byte, data ...byte) []byte {
	pkt := append([]byte{}, controlHdr...)
	pkt = append(pkt, id)
	d := make([]byte, 4)
	copy(d, data)

	return append(pkt, d...)
}

// SetNoiseMode builds the packet that selects a listening mode.
func SetNoiseMode(m NoiseMode) []byte { return control(0x0d, byte(m)) }

// SetBool builds the packet that turns a setting on or off.
func SetBool(s Setting, enabled bool) []byte {
	v := byte(2)
	if enabled {
		v = 1
	}

	return control(byte(s), v)
}

// EarState says where a pod is.
type EarState byte

// Ear states as they appear on the wire.
const (
	InEar    EarState = 0
	OutOfEar EarState = 1
	InCase   EarState = 2
	Unknown  EarState = 0xff
)

func (e EarState) String() string {
	switch e {
	case InEar:
		return "in-ear"
	case OutOfEar:
		return "out"
	case InCase:
		return "case"
	case Unknown:
		return unknownName
	}

	return unknownName
}

// Component is one battery cell reported by the AirPods.
type Component byte

// Battery components as they appear on the wire.
const (
	Headset Component = 0x01
	Right   Component = 0x02
	Left    Component = 0x04
	Case    Component = 0x08
)

func (c Component) String() string {
	switch c {
	case Headset:
		return "headset"
	case Right:
		return "right"
	case Left:
		return "left"
	case Case:
		return "case"
	}

	return unknownName
}

// BatteryStatus is the charge state of a component.
type BatteryStatus byte

// Battery states as they appear on the wire.
const (
	Charging     BatteryStatus = 1
	Discharging  BatteryStatus = 2
	Disconnected BatteryStatus = 4
)

// BatteryCell is the charge of one component.
type BatteryCell struct {
	Component Component
	Level     int
	Status    BatteryStatus
}

// Event is one decoded packet from the AirPods.
type Event interface{ isEvent() }

// HandshakeAck confirms the handshake.
type HandshakeAck struct{}

// FeaturesAck confirms the feature request and means notifications may follow.
type FeaturesAck struct{}

// EarDetection reports pod placement. Primary is the pod that holds the
// connection to the host.
type EarDetection struct{ Primary, Secondary EarState }

// Battery reports the charge of every component the AirPods know about.
type Battery struct{ Cells []BatteryCell }

// NoiseControl reports the active listening mode.
type NoiseControl struct{ Mode NoiseMode }

// SettingChanged reports the state of a boolean setting.
type SettingChanged struct {
	Setting Setting
	Enabled bool
}

// Speaking reports the conversation-awareness voice detector.
type Speaking struct{ Active bool }

func (HandshakeAck) isEvent()   {}
func (FeaturesAck) isEvent()    {}
func (EarDetection) isEvent()   {}
func (Battery) isEvent()        {}
func (NoiseControl) isEvent()   {}
func (SettingChanged) isEvent() {}
func (Speaking) isEvent()       {}

// Parse decodes one AAP packet. It reports false for packets it does not map.
func Parse(p []byte) (Event, bool) {
	switch {
	case bytes.HasPrefix(p, handshakeAck):
		return HandshakeAck{}, true
	case bytes.HasPrefix(p, featuresAck):
		return FeaturesAck{}, true
	case len(p) == 8 && bytes.HasPrefix(p, earHeader):
		return EarDetection{earState(p[6]), earState(p[7])}, true
	case bytes.HasPrefix(p, batteryHdr):
		return parseBattery(p)
	case len(p) == 10 && bytes.HasPrefix(p, awarenessHdr):
		return Speaking{Active: p[9] == 0x01}, p[9] != 0x08 && p[9] != 0x09
	case len(p) >= 8 && bytes.HasPrefix(p, controlHdr):
		return parseControl(p)
	}

	return nil, false
}

func earState(b byte) EarState {
	if b > byte(InCase) {
		return Unknown
	}

	return EarState(b)
}

func parseBattery(p []byte) (Event, bool) {
	if len(p) < 7 {
		return nil, false
	}

	n := int(p[6])
	if n > 3 || len(p) != 7+5*n {
		return nil, false
	}

	cells := make([]BatteryCell, 0, n)
	for i := range n {
		e := p[7+5*i:]
		if e[1] != 0x01 || e[4] != 0x01 {
			return nil, false
		}

		cells = append(cells, BatteryCell{Component(e[0]), int(e[2]), BatteryStatus(e[3])})
	}

	return Battery{cells}, true
}

func parseControl(p []byte) (Event, bool) {
	id, v := p[6], p[7]
	if id == 0x0d {
		if v < byte(NoiseOff) || v > byte(Adaptive) {
			return nil, false
		}

		return NoiseControl{NoiseMode(v)}, true
	}

	if _, ok := settingNames[Setting(id)]; ok && (v == 1 || v == 2) {
		return SettingChanged{Setting(id), v == 1}, true
	}

	return nil, false
}
