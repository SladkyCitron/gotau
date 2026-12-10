package ease_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEasingBoundaries(t *testing.T) {
	tests := []struct {
		name string
		fn   func(float64, float64, float64, float64) float64
	}{
		{"Linear", Linear},
		{"SineIn", SineIn},
		{"SineOut", SineOut},
		{"SineInOut", SineInOut},
		{"SineOutIn", SineOutIn},
	}

	b, c, d := 10.0, 100.0, 2.0

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, b, tt.fn(0, b, c, d), 1e-9)
			assert.InDelta(t, b+c, tt.fn(d, b, c, d), 1e-9)
		})
	}
}

func TestEasingMidpoints(t *testing.T) {
	tests := []struct {
		name string
		fn   func(float64, float64, float64, float64) float64
		want float64
	}{
		{"Linear", Linear, 60},
		{"SineIn", SineIn, 10 + 100*(1-math.Sqrt2/2)},
		{"SineOut", SineOut, 10 + 100*math.Sqrt2/2},
		{"SineInOut", SineInOut, 60},
		{"SineOutIn", SineOutIn, 60},
	}

	b, c, d := 10.0, 100.0, 2.0

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.fn(d/2, b, c, d)
			assert.InDelta(t, tt.want, got, 1e-9)
		})
	}
}

func TestSineOutInTransition(t *testing.T) {
	b, c, d := 10.0, 100.0, 2.0

	before := SineOutIn(d/2-1e-6, b, c, d)
	at := SineOutIn(d/2, b, c, d)
	after := SineOutIn(d/2+1e-6, b, c, d)

	assert.InDelta(t, 60, at, 1e-9)
	assert.InDelta(t, at, before, 1e-3)
	assert.InDelta(t, at, after, 1e-3)
}
