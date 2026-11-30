package daemon

import (
	"maps"

	"github.com/kevin/tuxpods/internal/aap"
)

// State is the JSON document shared with clients. Its zero value means no
// AirPods are connected.
type State struct {
	Connected bool              `json:"connected"`
	Name      string            `json:"name,omitempty"`
	Address   string            `json:"address,omitempty"`
	Battery   map[string]int    `json:"battery,omitempty"`
	Charging  map[string]bool   `json:"charging,omitempty"`
	Ears      map[string]string `json:"ears,omitempty"`
	Noise     string            `json:"noise,omitempty"`
	Settings  map[string]bool   `json:"settings,omitempty"`
}

func (s *State) apply(ev aap.Event) {
	switch e := ev.(type) {
	case aap.Battery:
		if s.Battery == nil {
			s.Battery, s.Charging = map[string]int{}, map[string]bool{}
		}

		for _, c := range e.Cells {
			if c.Status == aap.Disconnected {
				continue
			}

			s.Battery[c.Component.String()] = c.Level
			s.Charging[c.Component.String()] = c.Status == aap.Charging
		}
	case aap.EarDetection:
		s.Ears = map[string]string{"primary": e.Primary.String(), "secondary": e.Secondary.String()}
	case aap.NoiseControl:
		s.Noise = e.Mode.String()
	case aap.SettingChanged:
		if s.Settings == nil {
			s.Settings = map[string]bool{}
		}

		s.Settings[e.Setting.String()] = e.Enabled
	}
}

func (s State) clone() State {
	c := s
	c.Battery = cloneMap(s.Battery)
	c.Charging = cloneMap(s.Charging)
	c.Ears = cloneMap(s.Ears)
	c.Settings = cloneMap(s.Settings)

	return c
}

func cloneMap[V any](m map[string]V) map[string]V {
	if m == nil {
		return nil
	}

	c := make(map[string]V, len(m))
	maps.Copy(c, m)

	return c
}
