package aap_test

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kevin/tuxpods/internal/aap"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()

	b, err := hex.DecodeString(s)
	require.NoError(t, err)

	return b
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		hex  string
		want aap.Event
	}{
		{"handshake ack", "01000400", aap.HandshakeAck{}},
		{"features ack", "040004002b00", aap.FeaturesAck{}},
		{"ear in and out", "0400040006000001", aap.EarDetection{Primary: aap.InEar, Secondary: aap.OutOfEar}},
		{"ear both in case", "0400040006000202", aap.EarDetection{Primary: aap.InCase, Secondary: aap.InCase}},
		{"ear unknown state", "0400040006007f00", aap.EarDetection{Primary: aap.Unknown, Secondary: aap.InEar}},
		{"noise cancellation", "04000400090" + "00d02000000", aap.NoiseControl{Mode: aap.NoiseCancellation}},
		{"adaptive noise", "040004000900" + "0d04000000", aap.NoiseControl{Mode: aap.Adaptive}},
		{"conversation awareness on", "0400040009002801000000", aap.SettingChanged{Setting: aap.ConversationAwareness, Enabled: true}},
		{"volume swipe off", "0400040009002502000000", aap.SettingChanged{Setting: aap.VolumeSwipe, Enabled: false}},
		{"voice detected", "040004004b0002000101", aap.Speaking{Active: true}},
		{"voice ended", "040004004b0002000103", aap.Speaking{Active: false}},
		{
			"battery left right case",
			"040004000400" + "03" + "0401" + "5002" + "01" + "0201" + "4b02" + "01" + "0801" + "2a01" + "01",
			aap.Battery{Cells: []aap.BatteryCell{
				{Component: aap.Left, Level: 0x50, Status: aap.Discharging},
				{Component: aap.Right, Level: 0x4b, Status: aap.Discharging},
				{Component: aap.Case, Level: 0x2a, Status: aap.Charging},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := aap.Parse(unhex(t, tt.hex))

			require.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParse_rejects(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, hex string }{
		{"empty", ""},
		{"unknown opcode", "0400040099"},
		{"noise mode out of range", "0400040009000d09000000"},
		{"unmapped control id", "0400040009001800000000"},
		{"voice detector disabled", "040004004b0002000108"},
		{"battery size mismatch", "0400040004000301" + "0401500201"},
		{"battery bad spacer", "040004000400" + "01" + "0409" + "5002" + "01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, ok := aap.Parse(unhex(t, tt.hex))

			assert.False(t, ok)
		})
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		pkt  []byte
		want string
	}{
		{"transparency", aap.SetNoiseMode(aap.Transparency), "0400040009000d03000000"},
		{"conversation awareness off", aap.SetBool(aap.ConversationAwareness, false), "0400040009002802000000"},
		{"one bud anc on", aap.SetBool(aap.OneBudANC, true), "04000400090" + "01b01000000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, hex.EncodeToString(tt.pkt))
		})
	}
}

func TestNames_roundTrip(t *testing.T) {
	t.Parallel()

	for _, mode := range []aap.NoiseMode{aap.NoiseOff, aap.NoiseCancellation, aap.Transparency, aap.Adaptive} {
		got, ok := aap.ParseNoiseMode(mode.String())

		assert.True(t, ok, mode.String())
		assert.Equal(t, mode, got)
	}

	for _, s := range []aap.Setting{aap.OneBudANC, aap.VolumeSwipe, aap.AdaptiveVolume, aap.ConversationAwareness} {
		got, ok := aap.ParseSetting(s.String())

		assert.True(t, ok, s.String())
		assert.Equal(t, s, got)
	}

	_, ok := aap.ParseNoiseMode("loud")
	assert.False(t, ok)
}
