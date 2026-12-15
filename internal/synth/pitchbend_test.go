package synth_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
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

	got := synth.SamplePitchBend([]sequence.Note{prev, note, next}, 1, 480, 120, nil, 30, 600, 10)

	assert.Equal(t, []float64{-200, 0, 25, 50, 75, 100, 100}, got[:7])
	assert.Equal(t, 200.0, got[53])
}

func TestSamplePitchBendUsesTempoChanges(t *testing.T) {
	notes := []sequence.Note{
		{Position: 0, Duration: 480, Note: midi.Note(60)},
		{Position: 480, Duration: 480, Note: midi.Note(62)},
		{Position: 960, Duration: 480, Note: midi.Note(64)},
	}

	got := synth.SamplePitchBend(
		notes,
		1,
		480,
		120,
		[]sequence.TempoChange{{Position: 480, Tempo: 60}},
		0,
		1250,
		250,
	)

	assert.Equal(t, []float64{0, 0, 0, 0, 200}, got)
}
