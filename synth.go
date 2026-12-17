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

type SynthConfig struct {
	// SampleRate is the sample rate in Hz.
	SampleRate int

	// Voicebank is the voicebank used for synthesis.
	Voicebank *voicebank.Voicebank

	// Resampler is the resampler used for resampling notes.
	Resampler resampler.Resampler

	// Concatenator is the concatenator used for concatenating rendered notes.
	Concatenator concat.Concatenator

	// Phonemizer is the phonemizer used for phonemizing lyrics.
	//
	// If nil, no phonemization is performed.
	Phonemizer phonemizer.Phonemizer

	// ResamplerCache is the cache used for caching resampled notes.
	//
	// If nil, no caching is performed.
	ResamplerCache cache.Cache

	// DefaultResamplerFlags is the default resampler flags used when a note has none.
	//
	// If empty, ? is used as the default resampler flags.
	DefaultResamplerFlags sequence.Flags
}

// Synth renders notes into audio samples.
type Synth struct {
	inner *synth.Synth
}

// NewSynth creates a new [Synth] with the given configuration.
func NewSynth(cfg SynthConfig) *Synth {
	if cfg.SampleRate <= 0 {
		panic("sample rate must be positive")
	}
	if cfg.Voicebank == nil {
		panic("voicebank must not be nil")
	}
	if cfg.Resampler == nil {
		panic("resampler must not be nil")
	}
	if cfg.Concatenator == nil {
		panic("concatenator must not be nil")
	}

	s := &Synth{
		inner: synth.New(
			cfg.SampleRate,
			cfg.Voicebank,
			cfg.Resampler,
			cfg.Concatenator,
		),
	}

	if cfg.Phonemizer != nil {
		s.SetPhonemizer(cfg.Phonemizer)
	}
	if cfg.ResamplerCache != nil {
		s.SetResamplerCache(cfg.ResamplerCache)
	}

	return s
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
func (s *Synth) SetDefaultResamplerFlags(flags sequence.Flags) {
	s.inner.SetDefaultResamplerFlags(flags)
}

// SetDefaultResamplerFlagsText sets the resampler flags from their string representation.
func (s *Synth) SetDefaultResamplerFlagsText(flags string) error {
	return s.inner.SetDefaultResamplerFlagsText(flags)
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
