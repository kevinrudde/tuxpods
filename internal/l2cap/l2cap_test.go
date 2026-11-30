package l2cap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kevin/tuxpods/internal/l2cap"
)

func TestParseAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    l2cap.Addr
		wantErr bool
	}{
		{"colons", "74:15:F5:21:E1:26", l2cap.Addr{0x74, 0x15, 0xf5, 0x21, 0xe1, 0x26}, false},
		{"underscores", "74_15_f5_21_e1_26", l2cap.Addr{0x74, 0x15, 0xf5, 0x21, 0xe1, 0x26}, false},
		{"too short", "74:15:F5", l2cap.Addr{}, true},
		{"not hex", "zz:15:F5:21:E1:26", l2cap.Addr{}, true},
		{"empty", "", l2cap.Addr{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := l2cap.ParseAddr(tt.in)

			if tt.wantErr {
				assert.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, "74:15:f5:21:e1:26", got.String())
		})
	}
}
