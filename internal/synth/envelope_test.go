package synth_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
	"github.com/stretchr/testify/assert"
)

func TestConcatEnvelopePreservesAuthoredCurve(t *testing.T) {
	envelope := umath.Envelope{
		{X: 2, Y: 0.1},
		{X: 9, Y: 0.8},
		{X: 42, Y: 0.65},
		{X: 77, Y: 0.4},
		{X: 98, Y: 0.2},
	}

	next := sequence.Note{Position: 240, Duration: 240}
	got := synth.ConcatEnvelope(envelope, sequence.Note{Position: 0, Duration: 240, Intensity: 0.5}, 136.363636, 30, 14, nil, &next, 5, 20)

	assert.Equal(t, envelope, got)
	assert.NotSame(t, &envelope[0], &got[0])
}

func TestConcatEnvelopeUsesDefaultCurveWhenMissing(t *testing.T) {
	assert.Equal(t, umath.Envelope{
		{X: 0, Y: 0},
		{X: 5, Y: 1},
		{X: 35, Y: 1},
		{X: 0, Y: 0},
		{X: 25, Y: 1},
	}, synth.ConcatEnvelope(nil, sequence.Note{Position: 0, Duration: 240, Intensity: 1}, 136.363636, 30, 14, nil, nil, 0, 0))
}
