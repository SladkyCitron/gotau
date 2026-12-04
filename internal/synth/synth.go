package synth

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SladkyCitron/gotau/cache"
	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/internal/timeutil"
	"github.com/SladkyCitron/gotau/phonemizer"
	"github.com/SladkyCitron/gotau/resampler"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
	"github.com/SladkyCitron/gotau/voicebank"
	"github.com/SladkyCitron/gotau/voicebank/otoini"
	"github.com/SladkyCitron/gotau/voicebank/prefixmap"
	"github.com/SladkyCitron/resona/afmt"
	"github.com/SladkyCitron/resona/aio"
	"github.com/SladkyCitron/resona/codec"
	_ "github.com/SladkyCitron/resona/codec/au"
	_ "github.com/SladkyCitron/resona/codec/qoa"
	"github.com/SladkyCitron/resona/codec/wav"
	"github.com/SladkyCitron/resona/freq"
)

// Synth is the main singing voice synthsizer that renders notes into audio samples.
type Synth struct {
	vb               *voicebank.Voicebank
	ph               phonemizer.Phonemizer
	res              resampler.Resampler
	cat              concat.Concatenator
	resCache         cache.Cache
	defaultFlags     sequence.Flags
	defaultFlagsText string
	sched            *scheduler
	sr               int
	renderBuf        []float32
	readPos          int
	safeReadEnd      int
	prevNote         *sequence.Note
	renderedNotes    []sequence.Note
	prevPreutterMs   float64
}

// New creates a new [Synth] with the given sample rate, voicebank, resampler, and concatenator.
func New(sr int, vb *voicebank.Voicebank, res resampler.Resampler, cat concat.Concatenator) *Synth {
	s := &Synth{
		vb:        vb,
		ph:        &phonemizer.Default{},
		res:       res,
		cat:       cat,
		resCache:  &cache.NopCache{},
		sched:     &scheduler{},
		sr:        sr,
		renderBuf: make([]float32, 0, sr), // 1 second buffer by default
	}
	return s
}

// Buffer controls memory allocation by the Synth.
// It sets the internal buffer to use when rendering notes.
// The contents of the buffer are ignored.
func (s *Synth) Buffer(buf []float32) {
	s.renderBuf = buf[0:cap(buf)]
}

// SetPhonemizer sets the phonemizer.
func (s *Synth) SetPhonemizer(ph phonemizer.Phonemizer) {
	s.ph = ph
}

// SetResamplerCache sets the cache for storing resampled notes.
func (s *Synth) SetResamplerCache(c cache.Cache) {
	s.resCache = c
}

// SetDefaultResamplerFlags sets the resampler flags used when a note has none.
func (s *Synth) SetDefaultResamplerFlags(flags string) error {
	parsed, err := sequence.ParseFlags(flags)
	if err != nil {
		return fmt.Errorf("gotau Synth: invalid default resampler flags: %w", err)
	}
	s.defaultFlags = parsed
	s.defaultFlagsText = flags
	return nil
}

// SetResolution sets the timing resolution in ticks per quarter note (TPQN).
//
// Higher values increase timing precision but may result in more scheduling
// overhead.
func (s *Synth) SetResolution(resolution int) {
	s.sched.tpqn = resolution
}

// SetTempo sets the playback tempo in beats per minute (BPM).
func (s *Synth) SetTempo(tempo float64) {
	s.sched.bpm = tempo
}

// Enqueue adds notes to the synthesis queue.
//
// Notes are scheduled according to their tick position and will be rendered
// in order during subsequent ReadSamples calls.
func (s *Synth) Enqueue(notes ...sequence.Note) {
	s.sched.enqueue(notes...)
}

// EnqueueSequence adds all notes from the given sequence to the synthesis
// queue and updates the synthesizer's timing parameters.
//
// The sequence's resolution and tempo override the current scheduler settings.
func (s *Synth) EnqueueSequence(seq sequence.Sequence) {
	s.SetResolution(seq.Metadata.Resolution)
	s.SetTempo(seq.Metadata.Tempo)
	s.Enqueue(seq.Notes...)
}

func (s *Synth) ReadSamples(p []float32) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	// Keep one note of lookahead so the next concatenation can apply overlap
	// before samples from the previous note are exposed.
	for s.readPos+len(p) > s.safeReadEnd && len(s.sched.queue) > 0 {
		note, _ := s.sched.pop()
		var prev *sequence.Note
		if s.prevNote != nil {
			prev = s.prevNote
		}
		var next *sequence.Note
		if peek, ok := s.sched.peek(); ok {
			next = &peek
		}

		if err := s.renderNotes(note, prev, next); err != nil {
			return 0, fmt.Errorf("gotau Synth: failed to render note %q: %w", note.Lyric, err)
		}
		if prev != nil {
			frame := int(math.Round(s.sched.ticksToSeconds(prev.Position+prev.Duration) * float64(s.sr)))
			s.padRenderBufToFrame(frame)
			if frame > s.safeReadEnd {
				s.safeReadEnd = frame
			}
		}
		s.renderedNotes = append(s.renderedNotes, note)
		s.prevNote = &note
	}
	if len(s.sched.queue) == 0 {
		s.padRenderBufToTick(s.sched.tickPos)
		s.safeReadEnd = len(s.renderBuf)
	}

	n := 0
	for n < len(p) {
		if s.readPos >= s.safeReadEnd {
			if n == 0 {
				return 0, io.EOF
			}
			return n, nil
		}

		copied := copy(p[n:], s.renderBuf[s.readPos:s.safeReadEnd])
		s.readPos += copied
		n += copied
	}
	return n, nil
}

func (s *Synth) renderNotes(note sequence.Note, prev *sequence.Note, next *sequence.Note) error {
	s.debugLog("note", note)

	notes := []sequence.Note{note}

	phNotes := make([]phonemizer.Note, len(notes))
	for i := range notes {
		phNotes[i] = phonemizer.Note{
			Position: notes[i].Position,
			Duration: notes[i].Duration,
			Lyric:    notes[i].Lyric,
			Note:     notes[i].Note,
		}
	}

	var phPrev *phonemizer.Note
	if prev != nil {
		phPrev = &phonemizer.Note{
			Position: prev.Position,
			Duration: prev.Duration,
			Lyric:    prev.Lyric,
			Note:     prev.Note,
		}
	}

	var phNext *phonemizer.Note
	if next != nil {
		phNext = &phonemizer.Note{
			Position: next.Position,
			Duration: next.Duration,
			Lyric:    next.Lyric,
			Note:     next.Note,
		}
	}

	pitchNotes := make([]sequence.Note, 0, len(s.renderedNotes)+1+len(s.sched.queue))
	pitchNotes = append(pitchNotes, s.renderedNotes...)
	pitchNoteIndex := len(pitchNotes)
	pitchNotes = append(pitchNotes, note)
	pitchNotes = append(pitchNotes, s.sched.queue...)

	// get preutterance and overlap of next note
	var nextPreutter float64
	var nextOverlap float64
	var nextOtoEntry otoini.Entry
	var hasNextOto bool
	if next != nil {
		nextPhonemes := slices.Collect(s.ph.Phonemize([]phonemizer.Note{*phNext}, &phNotes[0], nil))
		if len(nextPhonemes) > 0 {
			var nextPrefix prefixmap.Prefix
			if s.vb.PrefixMap != nil {
				if entry, ok := s.vb.PrefixMap[phNext.Note]; ok {
					nextPrefix = entry
				}
			}
			if entry, ok := s.resolvePhoneme(nextPhonemes[0], nextPrefix); ok {
				nextOtoEntry = entry
				hasNextOto = true
				nextPreutter = s.GetPreutter(nextOtoEntry, *next)
				nextOverlap = s.getOverlap(nextOtoEntry, *next)
			}
		}
	}

	for ph := range s.ph.Phonemize(phNotes, phPrev, phNext) {
		targetNote := phNotes[ph.Index]

		var prefix prefixmap.Prefix
		if s.vb.PrefixMap != nil {
			if entry, ok := s.vb.PrefixMap[targetNote.Note]; ok {
				prefix = entry
			}
		}
		otoEntry, ok := s.resolvePhoneme(ph, prefix)

		if !ok {
			s.debugLog("fallback silence", note)
			s.padRenderBufToTick(note.Position + note.Duration)
			s.sched.tickPos = note.Position + note.Duration
			s.prevPreutterMs = 0
			return nil
		}

		currentPreutter, currentOverlap := s.AdjustPreutterOverlap(otoEntry, note, prev, s.prevPreutterMs)
		if next != nil && hasNextOto {
			nextPreutter, nextOverlap = s.AdjustPreutterOverlap(nextOtoEntry, *next, &note, currentPreutter)
		}
		if err := s.renderSingleNote(notes[ph.Index], otoEntry, currentPreutter, currentOverlap, nextPreutter, nextOverlap, prev, next, pitchNotes, pitchNoteIndex); err != nil {
			return fmt.Errorf("failed to render phoneme %q: %w", otoEntry.Alias, err)
		}
		s.prevPreutterMs = currentPreutter
	}
	s.sched.tickPos = note.Position + note.Duration
	return nil
}

func (s *Synth) renderSingleNote(note sequence.Note, otoEntry otoini.Entry, preutterMs, overlapMs, nextPreutterMs, nextOverlap float64, prev, next *sequence.Note, pitchNotes []sequence.Note, pitchNoteIndex int) error {
	preutterSec := preutterMs / 1000

	startSec := s.sched.ticksToSeconds(note.Position) - preutterSec
	s.padRenderBufToFrame(int(math.Round(startSec * float64(s.sr))))

	durationMs := s.sched.ticksToSeconds(note.Duration) * 1000
	timing := CalculateResamplerTiming(otoEntry, note, durationMs, preutterMs, next, nextPreutterMs, nextOverlap)
	pitchLeadingMs := timing.Leading

	// Generate the pitch bend curve from the resampler output start.
	const pitchIntervalTicks = 5
	pitchIntervalMs := s.sched.ticksToSeconds(pitchIntervalTicks) * 1000
	pitchBend := SamplePitchBend(pitchNotes, pitchNoteIndex, s.sched.tpqn, s.sched.bpm, pitchLeadingMs, timing.Length, pitchIntervalMs)

	flags, flagsText := s.ResamplerFlags(note)
	resampleCfg := resampler.ResampleConfig{
		Pitch:       note.Note,
		Velocity:    float64(ResamplerVelocity(note.Velocity)),
		Flags:       flags,
		FlagsString: flagsText,
		Offset:      timing.Offset,
		Length:      timing.Length,
		Consonant:   timing.Consonant,
		Cutoff:      timing.Cutoff,
		Intensity:   note.Intensity,
		Modulation:  note.Modulation,
		Tempo:       s.sched.bpm,
		PitchBend:   pitchBend,
		AudioFormat: afmt.Format{SampleRate: freq.Frequency(s.sr) * freq.Hertz, NumChannels: 1},
	}

	fileinfo, err := fs.Stat(s.vb.FS(), otoEntry.FilePath())
	if err != nil {
		return fmt.Errorf("failed to stat voicebank audio file: %w", err)
	}

	var resampled aio.SampleReader
	var doCache bool
	key := s.getKeyFunc(resampleCfg, otoEntry.FilePath(), fileinfo)
	ctx := context.Background()
	if rc, err := s.resCache.Open(ctx, key); err == nil {
		resampled, err = wav.NewDecoder(rc)
		if err != nil {
			return err
		}
	} else {
		f, err := s.vb.FS().Open(otoEntry.FilePath())
		if err != nil {
			return err
		}
		defer f.Close()

		deco, _, err := codec.Decode(f)
		if err != nil {
			return err
		}
		if sr := int(deco.Format().SampleRate.Hertz()); sr != s.sr {
			return fmt.Errorf("voicebank (%d Hz) and synth (%d Hz) sample rates do not match", sr, s.sr)
		}

		if analyzer, ok := s.res.(resampler.Analyzer); ok {
			// check if there's the analysis sidecar file available
			ext := filepath.Ext(otoEntry.FilePath())
			name := otoEntry.FilePath()[:len(otoEntry.FilePath())-len(ext)]
			analysisPath := name + strings.ReplaceAll(ext, ".", "_") + analyzer.AnalysisExt()
			analysisFile, err := s.vb.FS().Open(analysisPath)
			if err == nil {
				resampled, err = analyzer.ResampleWithAnalysis(deco, analysisFile, resampleCfg)
				if err != nil {
					return fmt.Errorf("failed to resample: %w", err)
				}
				if err := analysisFile.Close(); err != nil {
					return fmt.Errorf("failed to close analysis sidecar file: %w", err)
				}
			} else {
				// nope
				resampled, err = s.res.Resample(deco, resampleCfg)
				if err != nil {
					return fmt.Errorf("failed to resample: %w", err)
				}
			}
		} else {
			resampled, err = s.res.Resample(deco, resampleCfg)
			if err != nil {
				return fmt.Errorf("failed to resample: %w", err)
			}
		}

		doCache = true
	}

	noteBuf, err := aio.ReadAll(resampled)
	if err != nil {
		return fmt.Errorf("failed to read resampled audio: %w", err)
	}

	var doCacheDone chan error
	if doCache {
		doCacheDone = make(chan error, 1)
		// cache the resampled audio
		go func() {
			var cacheErr error
			defer func() {
				doCacheDone <- cacheErr
			}()

			f, err := s.resCache.Create(ctx, key)
			if err != nil {
				_ = f.Abort()
				cacheErr = fmt.Errorf("failed to create cache entry: %w", err)
				return
			}

			enc, err := wav.NewEncoder(
				f,
				resampleCfg.AudioFormat,
				afmt.SampleFormat{BitDepth: 32, Encoding: afmt.SampleEncodingFloat, Endian: binary.LittleEndian},
				wav.FormatFloat,
			)
			if err != nil {
				_ = f.Abort()
				cacheErr = fmt.Errorf("failed to create wav encoder for caching: %w", err)
				return
			}

			if _, err := enc.WriteSamples(noteBuf); err != nil {
				_ = f.Abort()
				cacheErr = fmt.Errorf("failed to cache resampled audio: %w", err)
				return
			}

			if err := enc.Close(); err != nil {
				_ = f.Abort()
				cacheErr = fmt.Errorf("failed to close wav encoder for caching: %w", err)
				return
			}

			if err := f.Close(); err != nil {
				_ = f.Abort()
				cacheErr = fmt.Errorf("failed to close cache entry: %w", err)
				return
			}
		}()
	}

	concatCfg := concat.ConcatenateConfig{
		Offset:      timing.SkipOver + effectiveStartPoint(note),
		Duration:    note.Duration,
		Tempo:       s.sched.bpm,
		Resolution:  s.sched.tpqn,
		LengthDelta: timing.LengthCorrection,
		Overlap:     overlapMs,
		Envelope:    WavtoolEnvelope(note.Envelope, note, durationMs, preutterMs, overlapMs, prev, next, nextPreutterMs, nextOverlap),
		AudioFormat: afmt.Format{SampleRate: freq.Frequency(s.sr) * freq.Hertz, NumChannels: 1},
	}
	s.renderBuf, err = s.cat.Concatenate(s.renderBuf, noteBuf, concatCfg)
	if err != nil {
		return fmt.Errorf("failed to concatenate: %w", err)
	}

	// wait for caching to finish and check error
	if doCache {
		if err := <-doCacheDone; err != nil {
			// log error instead???
			// it's non-critical (kinda) since it only affects caching
			return err
		}
	}

	return nil
}

func (s *Synth) padRenderBufToTick(tick int) {
	frame := int(math.Round(s.sched.ticksToSeconds(tick) * float64(s.sr)))
	s.padRenderBufToFrame(frame)
}

func (s *Synth) padRenderBufToFrame(frame int) {
	if frame > len(s.renderBuf) {
		s.renderBuf = append(s.renderBuf, make([]float32, frame-len(s.renderBuf))...)
	}
}

// ResamplerFlags returns the flags and serialized flags string that would be
// used for a note.
func (s *Synth) ResamplerFlags(note sequence.Note) (sequence.Flags, string) {
	if note.FlagsText != "" {
		return note.Flags, note.FlagsText
	}
	if len(note.Flags) > 0 {
		return note.Flags, note.Flags.String()
	}
	return s.defaultFlags, s.defaultFlagsText
}

// WavtoolEnvelope calculates the envelope passed to a concatenator.
func WavtoolEnvelope(envelope umath.Envelope, note sequence.Note, durationMs, preutterMs, overlapMs float64, prev, next *sequence.Note, nextPreutterMs, nextOverlapMs float64) umath.Envelope {
	volume := note.Intensity * 100
	decayVolume := volume
	if len(envelope) > 2 {
		decayVolume *= float64(int(envelope[2].Y*100)) / 100
	}

	fadeIn := 5.0
	if prev != nil && prev.Position+prev.Duration == note.Position && overlapMs > 0 {
		fadeIn = overlapMs
	}
	envelopeStart := -preutterMs
	envelopeFadeIn := math.Max(envelopeStart+5, envelopeStart+fadeIn)
	envelopeSustain := math.Max(0, envelopeFadeIn)

	tailIntrude := 0.0
	tailOverlap := 0.0
	nextAdjacent := next != nil && next.Position == note.Position+note.Duration
	if nextAdjacent {
		tailIntrude = math.Max(nextPreutterMs, nextPreutterMs-nextOverlapMs)
		tailOverlap = math.Max(nextOverlapMs, 0)
	}
	envelopeEnd := durationMs - tailIntrude + tailOverlap
	fadeOut := 35.0
	if nextAdjacent && nextOverlapMs > 0 {
		fadeOut = tailOverlap
	}
	envelopeRelease := math.Max(envelopeSustain, envelopeEnd-fadeOut)

	return umath.Envelope{
		{X: 0, Y: 0},
		{X: envelopeFadeIn - envelopeStart, Y: volume / 100},
		{X: envelopeEnd - envelopeRelease, Y: decayVolume / 100},
		{X: 0, Y: 0},
		{X: envelopeSustain - envelopeFadeIn, Y: volume / 100},
	}
}

// SamplePitchBend samples a note's pitch bend in the context of neighboring notes.
func SamplePitchBend(notes []sequence.Note, noteIndex, tpqn int, bpm, leadingMs, lengthMs, intervalMs float64) []float64 {
	note := notes[noteIndex]
	count := max(0, int(math.Ceil(lengthMs/intervalMs)))
	pitchBend := make([]float64, count)
	for i := range pitchBend {
		localMs := float64(i)*intervalMs - leadingMs
		baseNoteIndex := 0
		for j := range notes {
			notePositionMs := timeutil.TicksToSeconds(notes[j].Position-note.Position, tpqn, bpm) * 1000
			if notePositionMs > localMs {
				break
			}
			baseNoteIndex = j
		}
		baseNote := notes[baseNoteIndex]
		pitch := float64(int(baseNote.Note)-int(note.Note)) * 100

		for j := range notes {
			curveNote := notes[j]
			curveLocalMs := localMs - timeutil.TicksToSeconds(curveNote.Position-note.Position, tpqn, bpm)*1000
			curveDurationMs := timeutil.TicksToSeconds(curveNote.Duration, tpqn, bpm) * 1000
			if curveLocalMs >= curveDurationMs || !curveActiveAt(curveNote.PitchBend, curveLocalMs) {
				continue
			}

			curveBaseNote := curveNote
			if j > 0 {
				previous := notes[j-1]
				previousEndMs := timeutil.TicksToSeconds(previous.Position+previous.Duration-note.Position, tpqn, bpm) * 1000
				if localMs < previousEndMs {
					curveBaseNote = previous
				}
			}
			pitch += float64(int(curveNote.Note)-int(curveBaseNote.Note))*100 + curveValue(curveNote.PitchBend, curveLocalMs)
		}
		pitchBend[i] = pitch
	}
	return pitchBend
}

func curveValue(curve umath.Curve, x float64) float64 {
	if len(curve) == 0 {
		return 0
	}
	return curve.AtClamped(x)
}

func curveActiveAt(curve umath.Curve, x float64) bool {
	if len(curve) == 0 {
		return false
	}
	return x >= math.Min(0, curve[0].X)
}

func (s *Synth) resolvePhoneme(ph phonemizer.Phoneme, prefix prefixmap.Prefix) (e otoini.Entry, ok bool) {
	if ph.Error != nil {
		// log error??
		return otoini.Entry{}, false
	}

	for _, alias := range ph.Candidates {
		if e, ok = s.vb.Oto.Get(prefix.Prefix + alias + prefix.Suffix); ok {
			return e, true
		}
	}
	return otoini.Entry{}, false
}

// GetPreutter returns the effective preutterance for a note.
func (s *Synth) GetPreutter(otoEntry otoini.Entry, note sequence.Note) float64 {
	if note.PreutteranceOverride != nil {
		return *note.PreutteranceOverride
	}
	if note.Preutterance != nil {
		return *note.Preutterance
	}
	return otoEntry.Preutterance * consonantStretch(note.Velocity)
}

func (s *Synth) getOverlap(otoEntry otoini.Entry, note sequence.Note) float64 {
	if note.VoiceOverlapOverride != nil {
		return *note.VoiceOverlapOverride
	}
	if note.VoiceOverlap != nil {
		return *note.VoiceOverlap
	}
	return otoEntry.Overlap * consonantStretch(note.Velocity)
}

// AdjustPreutterOverlap returns the effective preutterance and overlap for a note.
func (s *Synth) AdjustPreutterOverlap(otoEntry otoini.Entry, note sequence.Note, prev *sequence.Note, prevPreutterMs float64) (preutterMs, overlapMs float64) {
	preutterMs = s.GetPreutter(otoEntry, note)
	overlapMs = s.getOverlap(otoEntry, note)
	if prev == nil {
		return math.Max(0, preutterMs), overlapMs
	}

	previousDuration := s.sched.ticksToSeconds(prev.Duration) * 1000
	gap := s.sched.ticksToSeconds(note.Position-prev.Position-prev.Duration) * 1000
	maxPreutter := preutterMs
	if gap <= 0 {
		if overlapMs > 0 && preutterMs-overlapMs > previousDuration*0.5 {
			maxPreutter = previousDuration * 0.5 / (preutterMs - overlapMs) * preutterMs
		}
		maxPreutter = math.Min(maxPreutter, previousDuration)
		if prevPreutterMs < 5 {
			maxPreutter = math.Min(maxPreutter, previousDuration+prevPreutterMs-5)
		}
	} else if gap < preutterMs {
		maxPreutter = gap
	}
	if preutterMs > maxPreutter {
		ratio := maxPreutter / preutterMs
		preutterMs = maxPreutter
		overlapMs *= ratio
	}
	if overlapMs < 0 {
		overlapMs = math.Max(overlapMs, math.Min(0, 35-previousDuration+preutterMs))
	}
	if previousDuration-preutterMs < 5 {
		overlapMs = math.Max(overlapMs, 5-(previousDuration-preutterMs))
	}
	return math.Max(0, preutterMs), overlapMs
}

// ResamplerTiming contains the timing parameters for the resampler.
//
// It's used internally by [Synth] to determine how to render the note with the
// correct timing and pitch, but it's also exported for testing purposes.
type ResamplerTiming struct {
	Offset           float64
	Length           float64
	Consonant        float64
	Cutoff           float64
	Leading          float64
	SkipOver         float64
	LengthCorrection float64
}

// CalculateResamplerTiming calculates the timing parameters for the resampler
// based on the given note and its oto entry.
//
// It's used internally by [Synth] to determine how to render the note with the
// correct timing and pitch, but it's also exported for testing purposes.
func CalculateResamplerTiming(
	otoEntry otoini.Entry,
	note sequence.Note,
	durationMs float64,
	preutterMs float64,
	next *sequence.Note,
	nextPreutterMs float64,
	nextOverlapMs float64,
) ResamplerTiming {
	stretchRatio := math.Pow(2, 1-float64(ResamplerVelocity(note.Velocity))/100)
	pulledMs := math.Round((preutterMs/stretchRatio-otoEntry.Preutterance)*1000) / 1000
	pulledMs = math.Max(0, math.Min(pulledMs, math.Max(0, otoEntry.Offset)))

	offset := otoEntry.Offset - pulledMs
	leading := (otoEntry.Preutterance + pulledMs) * stretchRatio
	skipOver := leading - preutterMs
	consonant := otoEntry.Consonant + pulledMs
	cutoff := otoEntry.Cutoff
	if cutoff < 0 {
		cutoff -= pulledMs
	}

	durCorrection := preutterMs
	if next != nil && next.Position == note.Position+note.Duration {
		tailIntrude := math.Max(nextPreutterMs, nextPreutterMs-nextOverlapMs)
		tailOverlap := math.Max(nextOverlapMs, 0)
		durCorrection = preutterMs - tailIntrude + tailOverlap
	}

	startPoint := effectiveStartPoint(note)
	length := durationMs + durCorrection + skipOver + startPoint
	length = math.Max(length, consonant)
	length = math.Ceil(length/50+0.5) * 50
	length = math.Max(0, length)

	return ResamplerTiming{
		Offset:           offset,
		Length:           length,
		Consonant:        consonant,
		Cutoff:           cutoff,
		Leading:          leading,
		SkipOver:         skipOver,
		LengthCorrection: durCorrection,
	}
}

func effectiveStartPoint(note sequence.Note) float64 {
	if note.StartPointOverride != nil {
		return *note.StartPointOverride
	}
	return note.StartPoint
}

// ResamplerVelocity converts UTAU velocity to the integer resampler value.
func ResamplerVelocity(velocity float64) int {
	// OpenUtau converts VEL percent to a float32 fraction before truncating it
	// back to the integer value passed to classic resamplers.
	return int(float32(velocity) * 0.01 * 100)
}

func consonantStretch(velocity float64) float64 {
	// OpenUtau evaluates the VEL expression with float32 before calling Pow.
	exponent := float32(1) - float32(velocity)/100
	return math.Pow(2, float64(exponent))
}

func (s *Synth) debugLog(msg string, note sequence.Note) {
	log.Printf("at %v -> %s: %v", s.sched.tickPos, msg, note)
}
