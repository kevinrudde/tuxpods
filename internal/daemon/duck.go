package daemon

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	duckFactor  = 0.2
	duckSink    = "@DEFAULT_AUDIO_SINK@"
	duckTimeout = 2 * time.Second
)

// volumeDucker lowers the default sink while someone speaks to the wearer.
// It is only used from one session's read loop.
type volumeDucker struct{ saved float64 }

func (v *volumeDucker) set(ctx context.Context, speaking bool) {
	ctx, cancel := context.WithTimeout(ctx, duckTimeout)
	defer cancel()

	if !speaking {
		if v.saved != 0 {
			setVolume(ctx, v.saved)
			v.saved = 0
		}

		return
	}

	if v.saved != 0 {
		return
	}

	vol, err := currentVolume(ctx)
	if err != nil || vol <= 0 {
		return
	}

	v.saved = vol
	setVolume(ctx, vol*duckFactor)
}

func currentVolume(ctx context.Context) (float64, error) {
	out, err := exec.CommandContext(ctx, "wpctl", "get-volume", duckSink).Output()
	if err != nil {
		return 0, fmt.Errorf("wpctl get-volume: %w", err)
	}

	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return 0, fmt.Errorf("unexpected wpctl output %q", out)
	}

	vol, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return 0, fmt.Errorf("parse wpctl volume: %w", err)
	}

	return vol, nil
}

func setVolume(ctx context.Context, vol float64) {
	// Best effort: a failed volume change must not end the AAP session.
	_ = exec.CommandContext(ctx, "wpctl", "set-volume", duckSink, fmt.Sprintf("%.3f", vol)).Run() //nolint:gosec // fixed binary, numeric argument
}
