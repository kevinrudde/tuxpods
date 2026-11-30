package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kevin/tuxpods/internal/aap"
)

const player1 = "spotifast"

type fakePlayer struct {
	playing []string
	paused  []string
	resumed []string
}

func (f *fakePlayer) PauseAll() []string {
	f.paused = append(f.paused, f.playing...)

	return f.playing
}

func (f *fakePlayer) Resume(names []string) { f.resumed = append(f.resumed, names...) }

func ears(primary, secondary aap.EarState) aap.EarDetection {
	return aap.EarDetection{Primary: primary, Secondary: secondary}
}

func TestEarPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		when        PauseWhen
		playing     []string
		events      []aap.EarDetection
		wantPaused  []string
		wantResumed []string
	}{
		{
			name:        "both out pauses and one back resumes",
			when:        PauseWhenBothOut,
			playing:     []string{player1},
			events:      []aap.EarDetection{ears(aap.OutOfEar, aap.OutOfEar), ears(aap.InEar, aap.OutOfEar)},
			wantPaused:  []string{player1},
			wantResumed: []string{player1},
		},
		{
			name:    "one out keeps playing under the both policy",
			when:    PauseWhenBothOut,
			playing: []string{player1},
			events:  []aap.EarDetection{ears(aap.InEar, aap.OutOfEar)},
		},
		{
			name:        "one out pauses under the either policy",
			when:        PauseWhenEitherOut,
			playing:     []string{player1},
			events:      []aap.EarDetection{ears(aap.InEar, aap.InCase), ears(aap.InEar, aap.InEar)},
			wantPaused:  []string{player1},
			wantResumed: []string{player1},
		},
		{
			name:       "does not resume what it did not pause",
			when:       PauseWhenBothOut,
			playing:    nil,
			events:     []aap.EarDetection{ears(aap.OutOfEar, aap.OutOfEar), ears(aap.InEar, aap.InEar)},
			wantPaused: nil,
		},
		{
			name:       "repeated out events pause once",
			when:       PauseWhenBothOut,
			playing:    []string{player1},
			events:     []aap.EarDetection{ears(aap.OutOfEar, aap.OutOfEar), ears(aap.InCase, aap.InCase)},
			wantPaused: []string{player1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			player := &fakePlayer{playing: tt.playing}
			policy := &earPolicy{player: player, when: tt.when}

			for _, e := range tt.events {
				policy.update(e)
			}

			assert.Equal(t, tt.wantPaused, player.paused)
			assert.Equal(t, tt.wantResumed, player.resumed)
		})
	}
}

func TestParsePauseWhen(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"both", "either"} {
		got, err := ParsePauseWhen(ok)

		require.NoError(t, err)
		assert.Equal(t, PauseWhen(ok), got)
	}

	_, err := ParsePauseWhen("neither")
	assert.Error(t, err)
}
