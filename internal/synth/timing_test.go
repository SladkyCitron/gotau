package synth_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/voicebank/otoini"
	"github.com/stretchr/testify/assert"
	"gitlab.com/gomidi/midi/v2"
)

func TestCalculateResamplerTiming(t *testing.T) {
	mo := otoini.Entry{
		Offset:       18,
		Consonant:    80,
		Cutoff:       49,
		Preutterance: 30,
		Overlap:      14,
	}
	a := otoini.Entry{
		Offset:       24,
		Consonant:    56,
		Cutoff:       73,
		Preutterance: 5,
		Overlap:      20,
	}

	nextA := sequence.Note{Position: 240, Duration: 240, Velocity: 100}
	moTiming := synth.CalculateResamplerTiming(mo, sequence.Note{Position: 0, Duration: 240, Velocity: 100}, 170.45454545454547, 30, &nextA, 5, 20)
	assert.Equal(t, 18.0, moTiming.Offset)
	assert.Equal(t, 250.0, moTiming.Length)
	assert.Equal(t, 80.0, moTiming.Consonant)
	assert.Equal(t, 49.0, moTiming.Cutoff)
	assert.Equal(t, 45.0, moTiming.LengthCorrection)

	moWithStartPoint := synth.CalculateResamplerTiming(mo, sequence.Note{Position: 0, Duration: 240, Velocity: 100, StartPoint: 20}, 170.45454545454547, 30, &nextA, 5, 20)
	assert.Equal(t, 300.0, moWithStartPoint.Length)

	startPointOverride := 0.0
	moWithStartPointOverride := synth.CalculateResamplerTiming(mo, sequence.Note{
		Position:           0,
		Duration:           240,
		Velocity:           100,
		StartPoint:         20,
		StartPointOverride: &startPointOverride,
	}, 170.45454545454547, 30, &nextA, 5, 20)
	assert.Equal(t, moTiming.Length, moWithStartPointOverride.Length)

	nextMo := sequence.Note{Position: 480, Duration: 240, Velocity: 100}
	aTiming := synth.CalculateResamplerTiming(a, sequence.Note{Position: 240, Duration: 240, Velocity: 100}, 170.45454545454547, 5, &nextMo, 30, 14)
	assert.Equal(t, 24.0, aTiming.Offset)
	assert.Equal(t, 200.0, aTiming.Length)
	assert.Equal(t, 56.0, aTiming.Consonant)
	assert.Equal(t, 73.0, aTiming.Cutoff)
	assert.Equal(t, -11.0, aTiming.LengthCorrection)
}

func TestCalculateResamplerTimingOnlyCorrectsAdjacentNotes(t *testing.T) {
	oto := otoini.Entry{Preutterance: 100}
	note := sequence.Note{Position: 0, Duration: 240, Velocity: 100}
	adjacent := sequence.Note{Position: 240, Duration: 240, Velocity: 100}
	gapped := sequence.Note{Position: 480, Duration: 240, Velocity: 100}

	adjacentTiming := synth.CalculateResamplerTiming(oto, note, 250, 100, &adjacent, 140, 20)
	gappedTiming := synth.CalculateResamplerTiming(oto, note, 250, 100, &gapped, 140, 20)

	assert.Equal(t, -20.0, adjacentTiming.LengthCorrection)
	assert.Equal(t, 100.0, gappedTiming.LengthCorrection)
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
