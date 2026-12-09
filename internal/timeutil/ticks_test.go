package timeutil_test

import (
	"testing"
	"time"

	"github.com/SladkyCitron/gotau/internal/timeutil"
	"github.com/stretchr/testify/assert"
)

func TestTicksToSeconds(t *testing.T) {
	tests := []struct {
		name     string
		ticks    int
		tpqn     int
		bpm      float64
		expected float64
	}{
		{
			name:     "one beat",
			ticks:    480,
			tpqn:     480,
			bpm:      120,
			expected: 0.5,
		},
		{
			name:     "fraction of a beat",
			ticks:    120,
			tpqn:     480,
			bpm:      120,
			expected: 0.125,
		},
		{
			name:     "fractional tempo",
			ticks:    960,
			tpqn:     480,
			bpm:      90,
			expected: 4.0 / 3.0,
		},
		{
			name:     "negative ticks",
			ticks:    -480,
			tpqn:     480,
			bpm:      120,
			expected: -0.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := timeutil.TicksToSeconds(tt.ticks, tt.tpqn, tt.bpm)
			assert.InDelta(t, tt.expected, got, 1e-12)
		})
	}
}

func TestTicksToDuration(t *testing.T) {
	tests := []struct {
		name     string
		ticks    int
		tpqn     int
		bpm      float64
		expected time.Duration
	}{
		{
			name:     "fraction of a second",
			ticks:    120,
			tpqn:     480,
			bpm:      120,
			expected: 125 * time.Millisecond,
		},
		{
			name:     "fractional nanosecond truncates",
			ticks:    1,
			tpqn:     3,
			bpm:      60,
			expected: 333333333 * time.Nanosecond,
		},
		{
			name:     "negative ticks",
			ticks:    -480,
			tpqn:     480,
			bpm:      120,
			expected: -500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := timeutil.TicksToDuration(tt.ticks, tt.tpqn, tt.bpm)
			assert.Equal(t, tt.expected, got)
		})
	}
}
