package gotau

import (
	"github.com/SladkyCitron/gotau/cache"
	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/internal/synth"
	"github.com/SladkyCitron/gotau/phonemizer"
	"github.com/SladkyCitron/gotau/resampler"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/voicebank"
)

// Synth renders notes into audio samples.
type Synth struct {
	inner *synth.Synth
}

// NewSynth creates a new [Synth] with the given sample rate, voicebank, resampler, and concatenator.
func NewSynth(sr int, vb *voicebank.Voicebank, res resampler.Resampler, cat concat.Concatenator) *Synth {
	return &Synth{inner: synth.New(sr, vb, res, cat)}
}

// Buffer controls memory allocation by the Synth.
// It sets the internal buffer to use when rendering notes.
// The contents of the buffer are ignored.
func (s *Synth) Buffer(buf []float32) {
	s.inner.Buffer(buf)
}

// SetPhonemizer sets the phonemizer.
func (s *Synth) SetPhonemizer(ph phonemizer.Phonemizer) {
	s.inner.SetPhonemizer(ph)
}

// SetResamplerCache sets the cache for storing resampled notes.
func (s *Synth) SetResamplerCache(c cache.Cache) {
	s.inner.SetResamplerCache(c)
}

// SetDefaultResamplerFlags sets the resampler flags used when a note has none.
func (s *Synth) SetDefaultResamplerFlags(flags string) error {
	return s.inner.SetDefaultResamplerFlags(flags)
}

// SetResolution sets the timing resolution in ticks per quarter note (TPQN).
func (s *Synth) SetResolution(resolution int) {
	s.inner.SetResolution(resolution)
}

// SetTempo sets the playback tempo in beats per minute (BPM).
func (s *Synth) SetTempo(tempo float64) {
	s.inner.SetTempo(tempo)
}

// SetTempoChanges sets the tempo changes for the synthesizer.
//
// Tempo changes are applied at the specified tick positions and affect the
// timing of subsequent notes.
func (s *Synth) SetTempoChanges(changes ...sequence.TempoChange) {
	s.inner.SetTempoChanges(changes...)
}

// Enqueue adds notes to the synthesis queue.
func (s *Synth) Enqueue(notes ...sequence.Note) {
	s.inner.Enqueue(notes...)
}

// EnqueueSequence adds all notes from the given sequence to the synthesis
// queue and updates the synthesizer's timing parameters.
func (s *Synth) EnqueueSequence(seq sequence.Sequence) {
	s.inner.EnqueueSequence(seq)
}

// ReadSamples reads rendered audio samples into p.
func (s *Synth) ReadSamples(p []float32) (int, error) {
	return s.inner.ReadSamples(p)
}
