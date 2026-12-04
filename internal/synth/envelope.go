package synth

import (
	"math"
	"slices"

	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
)

// WavtoolEnvelope calculates the envelope passed to a concatenator.
func WavtoolEnvelope(envelope umath.Envelope, note sequence.Note, durationMs, preutterMs, overlapMs float64, prev, next *sequence.Note, nextPreutterMs, nextOverlapMs float64) umath.Envelope {
	if len(envelope) > 0 {
		return slices.Clone(envelope)
	}

	volume := note.Intensity * 100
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
		{X: envelopeEnd - envelopeRelease, Y: volume / 100},
		{X: 0, Y: 0},
		{X: envelopeSustain - envelopeFadeIn, Y: volume / 100},
	}
}
