package daemon

import (
	"fmt"

	"github.com/kevin/tuxpods/internal/aap"
)

// PauseWhen selects which ear states pause playback.
type PauseWhen string

// Supported pause policies.
const (
	PauseWhenBothOut   PauseWhen = "both"
	PauseWhenEitherOut PauseWhen = "either"
)

// ParsePauseWhen validates a user supplied policy name.
func ParsePauseWhen(s string) (PauseWhen, error) {
	switch p := PauseWhen(s); p {
	case PauseWhenBothOut, PauseWhenEitherOut:
		return p, nil
	default:
		return "", fmt.Errorf("pause policy must be %q or %q, got %q", PauseWhenBothOut, PauseWhenEitherOut, s)
	}
}

// Player pauses and resumes media players.
type Player interface {
	PauseAll() []string
	Resume(names []string)
}

// earPolicy pauses playback when the pods leave the ears and resumes only the
// players it paused itself. One policy belongs to one AAP session and is only
// used from that session's read loop.
type earPolicy struct {
	player Player
	when   PauseWhen
	paused []string
}

func (p *earPolicy) update(e aap.EarDetection) {
	inEar := 0

	for _, s := range []aap.EarState{e.Primary, e.Secondary} {
		if s == aap.InEar {
			inEar++
		}
	}

	shouldPause := inEar == 0
	if p.when == PauseWhenEitherOut {
		shouldPause = inEar < 2
	}

	switch {
	case shouldPause && p.paused == nil:
		p.paused = p.player.PauseAll()
	case !shouldPause && p.paused != nil:
		p.player.Resume(p.paused)
		p.paused = nil
	}
}
