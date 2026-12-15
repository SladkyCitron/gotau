package synth

import (
	"math"

	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/voicebank/otoini"
)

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

	previousDuration := s.sched.secondsBetweenTicks(prev.Position, prev.Position+prev.Duration) * 1000
	gap := s.sched.secondsBetweenTicks(prev.Position+prev.Duration, note.Position) * 1000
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
