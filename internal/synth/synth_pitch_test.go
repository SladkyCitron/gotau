package synth_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
	"github.com/SladkyCitron/gotau/voicebank/otoini"
	"github.com/stretchr/testify/assert"
	"gitlab.com/gomidi/midi/v2"
)

func TestSamplePitchBendUsesNeighboringNotes(t *testing.T) {
	prev := sequence.Note{Position: 0, Duration: 480, Note: midi.Note(60)}
	note := sequence.Note{
		Position: 480,
		Duration: 480,
		Note:     midi.Note(62),
		PitchBend: umath.Curve{
			{X: -20, Y: 0, Interp: umath.CurveInterpolationLinear},
			{X: 20, Y: 100},
		},
	}
	next := sequence.Note{Position: 960, Duration: 480, Note: midi.Note(64)}

	got := synth.SamplePitchBend([]sequence.Note{prev, note, next}, 1, 480, 120, 30, 600, 10)

	assert.Equal(t, []float64{-200, 0, 25, 50, 75, 100, 100}, got[:7])
	assert.Equal(t, 200.0, got[53])
}

func TestAdjustPreutterOverlapForAdjacentNotes(t *testing.T) {
	synthesizer := synth.New(1, nil, nil, nil)
	synthesizer.SetResolution(480)
	synthesizer.SetTempo(120)
	prev := sequence.Note{Position: 0, Duration: 240, Note: midi.Note(60)}
	note := sequence.Note{Position: 240, Duration: 240, Note: midi.Note(62), Velocity: 100}

	preutter, overlap := synthesizer.AdjustPreutterOverlap(
		otoini.Entry{Preutterance: 160, Overlap: 20},
		note,
		&prev,
		100,
	)

	assert.InDelta(t, 125.0/140*160, preutter, 1e-12)
	assert.InDelta(t, 125.0/140*20, overlap, 1e-12)
}

func TestResamplerVelocityMatchesOpenUtauClassicConversion(t *testing.T) {
	assert.Equal(t, 29, synth.ResamplerVelocity(30))
	assert.Equal(t, 95, synth.ResamplerVelocity(95))
	assert.Equal(t, 100, synth.ResamplerVelocity(100))
}

func TestCalculateResamplerTimingMatchesOpenUtauVelocityQuantization(t *testing.T) {
	for _, tt := range []struct {
		name         string
		preutter     float64
		wantSkipOver float64
	}{
		{name: "long preutter", preutter: 117, wantSkipOver: 1.3220225},
		{name: "medium preutter", preutter: 120, wantSkipOver: 1.3559205},
		{name: "short preutter", preutter: 8, wantSkipOver: 0.0903947},
	} {
		t.Run(tt.name, func(t *testing.T) {
			note := sequence.Note{Duration: 480, Velocity: 30}
			oto := otoini.Entry{Preutterance: tt.preutter}
			preutterMs := synth.New(1, nil, nil, nil).GetPreutter(oto, note)
			timing := synth.CalculateResamplerTiming(
				oto,
				note,
				500,
				preutterMs,
				nil,
				0,
				0,
			)

			assert.InDelta(t, tt.wantSkipOver, timing.SkipOver, 1e-6)
		})
	}
}
