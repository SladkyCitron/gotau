package synth_test

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/fstest"

	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/resampler"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/voicebank"
	"github.com/SladkyCitron/resona/aio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gitlab.com/gomidi/midi/v2"
)

func TestReadSamplesIncludesTailChangesFromLaterConcatenations(t *testing.T) {
	vb := readTestVoicebank(t, "sample.wav=a,0,100,0,0,50\n")

	s := synth.New(44100, vb, &readTestResampler{}, &readTestConcatenator{})
	s.SetResolution(480)
	s.SetTempo(120)
	s.Enqueue(
		sequence.Note{Position: 0, Duration: 240, Lyric: "a", Note: midi.Note(60), Velocity: 100},
		sequence.Note{Position: 240, Duration: 240, Lyric: "a", Note: midi.Note(62), Velocity: 100},
	)

	out := readAllSamples(t, s)
	if assert.NotEmpty(t, out) {
		assert.Equal(t, float32(9), out[0])
	}
}

func TestReadSamplesRendersQueueIncrementally(t *testing.T) {
	vb := readTestVoicebank(t, "sample.wav=a,0,100,0,0,50\n")
	res := &readTestResampler{}
	cat := &readTestRecordingConcatenator{}
	s := synth.New(44100, vb, res, cat)
	s.SetResolution(480)
	s.SetTempo(120)

	notes := make([]sequence.Note, 100)
	for i := range notes {
		notes[i] = sequence.Note{
			Position: i * 240,
			Duration: 240,
			Lyric:    "a",
			Note:     midi.Note(60),
			Velocity: 100,
		}
	}
	s.Enqueue(notes...)

	n, err := s.ReadSamples(make([]float32, 1))

	assert.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, 2, res.calls)
	assert.Len(t, cat.tailLengths, 2)
}

func TestMissingPhonemePreservesScheduledGapBeforeNextNote(t *testing.T) {
	vb := readTestVoicebank(t, "sample.wav=present,0,100,0,100,0\n")
	cat := &readTestRecordingConcatenator{}
	s := synth.New(44100, vb, &readTestResampler{}, cat)
	s.SetResolution(480)
	s.SetTempo(120)
	s.Enqueue(
		sequence.Note{Position: 0, Duration: 240, Lyric: "missing", Note: midi.Note(60), Velocity: 100},
		sequence.Note{Position: 960, Duration: 240, Lyric: "present", Note: midi.Note(60), Velocity: 100},
	)

	out := readAllSamples(t, s)

	if assert.Len(t, cat.tailLengths, 1) {
		assert.Equal(t, int(0.9*44100), cat.tailLengths[0])
	}
	assert.Equal(t, int(1.25*44100), len(out))
}

func TestReadSamplesAlignsNotesToAbsoluteTimelineAfterShortConcatOutput(t *testing.T) {
	vb := readTestVoicebank(t, "sample.wav=a,0,100,0,0,0\n")
	cat := &readTestRecordingConcatenator{}
	s := synth.New(44100, vb, &readTestResampler{}, cat)
	s.SetResolution(480)
	s.SetTempo(120)
	s.Enqueue(
		sequence.Note{Position: 0, Duration: 240, Lyric: "a", Note: midi.Note(60), Velocity: 100},
		sequence.Note{Position: 240, Duration: 240, Lyric: "a", Note: midi.Note(62), Velocity: 100},
	)

	out := readAllSamples(t, s)

	assert.Equal(t, []int{0, int(0.25 * 44100)}, cat.tailLengths)
	assert.Equal(t, int(0.5*44100), len(out))
}

func TestReadSamplesPassesEffectiveStartPointToConcatenator(t *testing.T) {
	vb := readTestVoicebank(t, "sample.wav=a,0,100,0,0,0\n")
	cat := &readTestRecordingConcatenator{}
	startPointOverride := 13.0
	s := synth.New(44100, vb, &readTestResampler{}, cat)
	s.SetResolution(480)
	s.SetTempo(120)
	s.Enqueue(
		sequence.Note{
			Position:   0,
			Duration:   240,
			Lyric:      "a",
			Note:       midi.Note(60),
			Velocity:   100,
			StartPoint: 20,
		},
		sequence.Note{
			Position:           240,
			Duration:           240,
			Lyric:              "a",
			Note:               midi.Note(60),
			Velocity:           100,
			StartPoint:         20,
			StartPointOverride: &startPointOverride,
		},
	)

	readAllSamples(t, s)

	assert.Equal(t, []float64{20, 13}, cat.offsets)
}

func TestReadSamplesDoesNotAppendTrailingSequenceRest(t *testing.T) {
	s := synth.New(44100, readTestVoicebank(t, ""), &readTestResampler{}, &concat.Append{})
	s.EnqueueSequence(sequence.Sequence{
		Metadata:    sequence.Metadata{Resolution: 480, Tempo: 120},
		Notes:       []sequence.Note{{Position: 0, Duration: 240, Lyric: "missing", Note: midi.Note(60), Velocity: 100}},
		EndPosition: 480,
	})

	out := readAllSamples(t, s)
	assert.Equal(t, int(0.25*44100), len(out))
	if assert.NotEmpty(t, out) {
		assert.Zero(t, out[len(out)-1])
	}
}

func TestReadSamplesAppliesTempoChangesToNotesAndTimeline(t *testing.T) {
	res := &readTestResampler{}
	cat := &readTestRecordingConcatenator{}
	s := synth.New(44100, readTestVoicebank(t, "sample.wav=a,0,100,0,0,0\n"), res, cat)
	s.EnqueueSequence(sequence.Sequence{
		Metadata: sequence.Metadata{Resolution: 480, Tempo: 120},
		Notes: []sequence.Note{
			{Position: 0, Duration: 480, Lyric: "a", Note: midi.Note(60), Velocity: 100},
			{Position: 480, Duration: 480, Lyric: "a", Note: midi.Note(62), Velocity: 100},
		},
		TempoChanges: []sequence.TempoChange{{Position: 240, Tempo: 60}},
	})

	out := readAllSamples(t, s)

	assert.Equal(t, int(1.75*44100), len(out))
	if assert.Len(t, cat.configs, 2) {
		assert.Equal(t, 120.0, cat.configs[0].Tempo)
		assert.InDelta(t, 250.0, cat.configs[0].LengthDelta, 1e-9)
		assert.Equal(t, 60.0, cat.configs[1].Tempo)
		assert.InDelta(t, 0.0, cat.configs[1].LengthDelta, 1e-9)
	}
	if assert.Len(t, res.configs, 2) {
		assert.Equal(t, 120.0, res.configs[0].Tempo)
		assert.Equal(t, 60.0, res.configs[1].Tempo)
	}
}

func TestSynthDefaultFlagsAreUsedOnlyWhenNoteFlagsAreAbsent(t *testing.T) {
	s := synth.New(44100, readTestVoicebank(t, ""), &readTestResampler{}, &concat.Append{})
	assert.NoError(t, s.SetDefaultResamplerFlagsText("g0B0H0P86"))

	flags, text := s.ResamplerFlags(sequence.Note{})
	assert.Equal(t, "g0B0H0P86", text)
	assert.Equal(t, sequence.Flags{"g": 0, "B": 0, "H": 0, "P": 86}, flags)

	flags, text = s.ResamplerFlags(sequence.Note{FlagsText: "g10B20", Flags: sequence.Flags{"g": 10, "B": 20}})
	assert.Equal(t, "g10B20", text)
	assert.Equal(t, sequence.Flags{"g": 10, "B": 20}, flags)
}

func readAllSamples(t *testing.T, s *synth.Synth) []float32 {
	t.Helper()

	var out []float32
	buf := make([]float32, 44100)
	for {
		n, err := s.ReadSamples(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return out
		}
		if !assert.NoError(t, err) {
			return out
		}
	}
}

func readTestVoicebank(t *testing.T, oto string) *voicebank.Voicebank {
	t.Helper()

	sample := make([]byte, 46)
	copy(sample, "RIFF")
	binary.LittleEndian.PutUint32(sample[4:], uint32(len(sample)-8))
	copy(sample[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(sample[16:], 16)
	binary.LittleEndian.PutUint16(sample[20:], 1)
	binary.LittleEndian.PutUint16(sample[22:], 1)
	binary.LittleEndian.PutUint32(sample[24:], 44100)
	binary.LittleEndian.PutUint32(sample[28:], 88200)
	binary.LittleEndian.PutUint16(sample[32:], 2)
	binary.LittleEndian.PutUint16(sample[34:], 16)
	copy(sample[36:], "data")
	binary.LittleEndian.PutUint32(sample[40:], 2)

	vb, err := voicebank.Open(fstest.MapFS{
		"oto.ini":    &fstest.MapFile{Data: []byte(oto)},
		"sample.wav": &fstest.MapFile{Data: sample},
	})
	require.NoError(t, err)
	return vb
}

type readTestResampler struct {
	calls   int
	configs []resampler.ResampleConfig
}

func (r *readTestResampler) ID() string { return "read-test" }

func (r *readTestResampler) Resample(_ aio.SampleReader, cfg resampler.ResampleConfig) (aio.SampleReader, error) {
	r.calls++
	r.configs = append(r.configs, cfg)
	return &readTestSampleReader{samples: []float32{1, 2, 3}}, nil
}

type readTestSampleReader struct {
	samples []float32
}

func (r *readTestSampleReader) ReadSamples(p []float32) (int, error) {
	if len(r.samples) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.samples)
	r.samples = r.samples[n:]
	return n, nil
}

type readTestConcatenator struct {
	calls int
}

func (c *readTestConcatenator) Concatenate(tail, note []float32, _ concat.ConcatenateConfig) ([]float32, error) {
	c.calls++
	if c.calls > 1 && len(tail) > 0 {
		tail[0] = 9
	}
	return append(tail, note...), nil
}

type readTestRecordingConcatenator struct {
	tailLengths []int
	offsets     []float64
	configs     []concat.ConcatenateConfig
}

func (c *readTestRecordingConcatenator) Concatenate(tail, note []float32, cfg concat.ConcatenateConfig) ([]float32, error) {
	c.tailLengths = append(c.tailLengths, len(tail))
	c.offsets = append(c.offsets, cfg.Offset)
	c.configs = append(c.configs, cfg)
	return append(tail, note...), nil
}
