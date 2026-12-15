package sequence_test

import (
	"testing"
	"time"

	"github.com/SladkyCitron/gotau/sequence"
	"github.com/stretchr/testify/assert"
)

func TestSequence_Len(t *testing.T) {
	seq := sequence.Sequence{
		Metadata: sequence.Metadata{
			Resolution: 480,
			Tempo:      120,
		},
		Notes: []sequence.Note{
			{Position: 0, Duration: 480},
			{Position: 480, Duration: 480},
			{Position: 960, Duration: 960},
		},
	}
	assert.Equal(t, 1920, seq.Len())
}

func TestSequence_LenIncludesGapsAndTrailingRests(t *testing.T) {
	seq := sequence.Sequence{
		Notes:       []sequence.Note{{Position: 240, Duration: 480}},
		EndPosition: 960,
	}
	assert.Equal(t, 960, seq.Len())
}

func TestSequence_TempoAt(t *testing.T) {
	seq := sequence.Sequence{
		Metadata: sequence.Metadata{Tempo: 120},
		TempoChanges: []sequence.TempoChange{
			{Position: 480, Tempo: 140},
			{Position: 960, Tempo: 90},
		},
	}

	tests := []struct {
		name string
		pos  int
		want float64
	}{
		{name: "negative position", pos: -1, want: 120},
		{name: "before first change", pos: 479, want: 120},
		{name: "at first change", pos: 480, want: 140},
		{name: "between changes", pos: 959, want: 140},
		{name: "at second change", pos: 960, want: 90},
		{name: "after final change", pos: 1920, want: 90},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, seq.TempoAt(tt.pos))
		})
	}
}

func TestSequence_TempoAtNoTempoChanges(t *testing.T) {
	seq := sequence.Sequence{
		Metadata: sequence.Metadata{Tempo: 125},
	}

	assert.Equal(t, 125.0, seq.TempoAt(0))
	assert.Equal(t, 125.0, seq.TempoAt(480))
	assert.Equal(t, 125.0, seq.TempoAt(1920))
}

func TestSequence_Duration(t *testing.T) {
	seq := sequence.Sequence{
		Metadata: sequence.Metadata{
			Resolution: 480,
			Tempo:      120,
		},
		Notes: []sequence.Note{
			{Position: 0, Duration: 480},
			{Position: 480, Duration: 480},
			{Position: 960, Duration: 960},
		},
	}
	assert.Equal(t, 2*time.Second, seq.Duration())
}

func TestSequence_DurationWithTempoChanges(t *testing.T) {
	tests := []struct {
		name         string
		tempoChanges []sequence.TempoChange
		want         time.Duration
	}{
		{
			name: "tempo change in the sequence",
			tempoChanges: []sequence.TempoChange{
				{Position: 480, Tempo: 60},
			},
			want: 3500 * time.Millisecond,
		},
		{
			name: "multiple tempo changes",
			tempoChanges: []sequence.TempoChange{
				{Position: 480, Tempo: 60},
				{Position: 960, Tempo: 240},
			},
			want: 2 * time.Second,
		},
		{
			name: "tempo change at zero",
			tempoChanges: []sequence.TempoChange{
				{Position: 0, Tempo: 240},
			},
			want: time.Second,
		},
		{
			name: "tempo change after sequence length",
			tempoChanges: []sequence.TempoChange{
				{Position: 1920, Tempo: 60},
			},
			want: 2 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seq := sequence.Sequence{
				Metadata: sequence.Metadata{
					Resolution: 480,
					Tempo:      120,
				},
				Notes: []sequence.Note{
					{Position: 0, Duration: 480},
					{Position: 480, Duration: 480},
					{Position: 960, Duration: 960},
				},
				TempoChanges: tt.tempoChanges,
			}

			assert.Equal(t, tt.want, seq.Duration())
		})
	}
}
