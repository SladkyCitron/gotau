package pitch_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/pitch"
	"github.com/stretchr/testify/assert"
)

func TestFormatNote(t *testing.T) {
	assert.Equal(t, "C#4", pitch.FormatNote(61, 's'))
	assert.Equal(t, "Db4", pitch.FormatNote(61, 'f'))
	assert.Equal(t, "C4", pitch.FormatNote(60, 's'))
	assert.Equal(t, "C4", pitch.FormatNote(60, 'f'))
	assert.Equal(t, "B3", pitch.FormatNote(59, 's'))
	assert.Equal(t, "B3", pitch.FormatNote(59, 'f'))
}

func TestAppendNote(t *testing.T) {
	assert.Equal(t, "fooC#4", string(pitch.AppendNote([]byte("foo"), 61, 'x')))
}

func TestParseNote(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "natural", text: "C4", want: 60},
		{name: "case insensitive", text: "c4", want: 60},
		{name: "sharp", text: "C#4", want: 61},
		{name: "flat", text: "Db4", want: 61},
		{name: "D natural", text: "D4", want: 62},
		{name: "D sharp", text: "D#4", want: 63},
		{name: "E flat", text: "Eb4", want: 63},
		{name: "E natural", text: "E4", want: 64},
		{name: "F natural", text: "F4", want: 65},
		{name: "F sharp", text: "F#4", want: 66},
		{name: "G flat", text: "Gb4", want: 66},
		{name: "G natural", text: "G4", want: 67},
		{name: "G sharp", text: "G#4", want: 68},
		{name: "A flat", text: "Ab4", want: 68},
		{name: "A natural", text: "A4", want: 69},
		{name: "A sharp", text: "A#4", want: 70},
		{name: "B flat", text: "Bb4", want: 70},
		{name: "B natural", text: "B4", want: 71},
		{name: "German B natural", text: "H4", want: 71},
		{name: "German B flat", text: "Hb4", want: 70},
		{name: "lowest MIDI note", text: "C-1", want: 0},
		{name: "highest MIDI note", text: "G9", want: 127},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pitch.ParseNote(tt.text)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, int(got))
		})
	}
}

func TestParseNoteInvalid(t *testing.T) {
	tests := []struct {
		name    string
		note    string
		wantErr string
	}{
		{name: "empty", note: "", wantErr: "invalid note format"},
		{name: "invalid base", note: "XX", wantErr: "invalid note format"},
		{name: "base only", note: "C", wantErr: "invalid note format"},
		{name: "missing octave", note: "C#", wantErr: "invalid note format"},
		{name: "double accidental", note: "C##5", wantErr: "invalid note format"},
		{name: "trailing data", note: "C5extra", wantErr: "invalid note format"},
		{name: "internal whitespace", note: "C 5", wantErr: "invalid note format"},
		{name: "unsupported base", note: "I5", wantErr: "invalid note format"},
		{name: "unsupported flat", note: "Cb5", wantErr: "invalid base"},
		{name: "unsupported sharp", note: "H#5", wantErr: "invalid base"},
		{name: "negative below range", note: "C-2", wantErr: "note out of MIDI range"},
		{name: "above range", note: "C11", wantErr: "note out of MIDI range"},
		{name: "octave overflow", note: "C999999999999999999999999", wantErr: "invalid octave"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pitch.ParseNote(tt.note)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func FuzzParseNote(f *testing.F) {
	for _, seed := range []string{
		"C4",
		"C#4",
		"Db3",
		"H4",
		"Hb4",
		"",
		"C",
		"C##5",
		"C5extra",
		"C 5",
		"I5",
		"Cb5",
		"H#5",
		"C-1",
		"C11",
		"C999999999999999999999999",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, s string) {
		note, err := pitch.ParseNote(s)
		if err != nil {
			return
		}
		if note < 12 {
			return
		}

		var fmt byte = 's'
		if s != "" && (s[1] == 'b' || s[1] == 'B') {
			fmt = 'f'
		}
		formatted := pitch.FormatNote(note, fmt)
		roundTrip, err := pitch.ParseNote(formatted)
		if err != nil {
			t.Fatalf("formatted note %q could not be parsed: %v", formatted, err)
		}
		if roundTrip != note {
			t.Fatalf("note %q formatted as %q and parsed as %d, want %d", s, formatted, roundTrip, note)
		}
	})
}

func TestEncodeResamplerPitchBendString(t *testing.T) {
	tests := []struct {
		name string
		x    []float64
		want string
	}{
		{
			name: "empty",
			x:    []float64{},
			want: "AA",
		},
		{
			name: "single point",
			x:    []float64{1},
			want: "AB",
		},
		{
			name: "run length",
			x:    []float64{0, 0, 0, 0},
			want: "AA#3#",
		},
		{
			name: "run length with 2 values",
			x:    []float64{0, 0, 0, 0, 1, 1, 1, 1},
			want: "AA#3#AB#3#",
		},
		{
			name: "max",
			x:    []float64{2047},
			want: "f/",
		},
		{
			name: "min",
			x:    []float64{-2048},
			want: "gA",
		},
		{
			name: "clamping",
			x:    []float64{-3000, 3000},
			want: "gAf/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, pitch.EncodeResamplerPitchBendString(tt.x))
		})
	}
}

func BenchmarkEncodeResamplerPitchBendString(b *testing.B) {
	data := make([]float64, 1000)
	for i := range data {
		data[i] = float64((i*7919)%4096) - 2048
	}
	b.ResetTimer()
	for b.Loop() {
		_ = pitch.EncodeResamplerPitchBendString(data)
	}
}
