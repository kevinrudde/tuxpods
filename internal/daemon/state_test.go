package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kevin/tuxpods/internal/aap"
)

func TestState_apply(t *testing.T) {
	t.Parallel()

	var s State

	s.apply(aap.Battery{Cells: []aap.BatteryCell{
		{Component: aap.Left, Level: 80, Status: aap.Discharging},
		{Component: aap.Case, Level: 40, Status: aap.Charging},
	}})
	s.apply(aap.Battery{Cells: []aap.BatteryCell{
		{Component: aap.Left, Level: 79, Status: aap.Discharging},
		{Component: aap.Case, Level: 0, Status: aap.Disconnected},
	}})
	s.apply(aap.EarDetection{Primary: aap.InEar, Secondary: aap.InCase})
	s.apply(aap.NoiseControl{Mode: aap.Transparency})
	s.apply(aap.SettingChanged{Setting: aap.ConversationAwareness, Enabled: true})

	assert.Equal(t, map[string]int{"left": 79, "case": 40}, s.Battery, "disconnected cells keep their last level")
	assert.Equal(t, map[string]bool{"left": false, "case": true}, s.Charging)
	assert.Equal(t, map[string]string{"primary": "in-ear", "secondary": "case"}, s.Ears)
	assert.Equal(t, "transparency", s.Noise)
	assert.Equal(t, map[string]bool{"conversation-awareness": true}, s.Settings)
}

func TestState_cloneIsIndependent(t *testing.T) {
	t.Parallel()

	s := State{Battery: map[string]int{"left": 50}}
	c := s.clone()

	c.Battery["left"] = 1

	assert.Equal(t, 50, s.Battery["left"])
}
