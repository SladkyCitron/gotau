package synth

import (
	"math"

	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/umath"
)

// SamplePitchBend samples a note's pitch bend in the context of neighboring notes.
func SamplePitchBend(notes []sequence.Note, noteIndex, tpqn int, bpm float64, tempoChanges []sequence.TempoChange, leadingMs, lengthMs, intervalMs float64) []float64 {
	note := notes[noteIndex]
	sched := scheduler{tpqn: tpqn, bpm: bpm, tempoChanges: tempoChanges}
	count := max(0, int(math.Ceil(lengthMs/intervalMs)))
	pitchBend := make([]float64, count)
	for i := range pitchBend {
		localMs := float64(i)*intervalMs - leadingMs
		baseNoteIndex := 0
		for j := range notes {
			notePositionMs := sched.secondsBetweenTicks(note.Position, notes[j].Position) * 1000
			if notePositionMs > localMs {
				break
			}
			baseNoteIndex = j
		}
		baseNote := notes[baseNoteIndex]
		pitch := float64(int(baseNote.Note)-int(note.Note)) * 100

		for j := range notes {
			curveNote := notes[j]
			curveLocalMs := localMs - sched.secondsBetweenTicks(note.Position, curveNote.Position)*1000
			curveDurationMs := sched.secondsBetweenTicks(curveNote.Position, curveNote.Position+curveNote.Duration) * 1000
			if curveLocalMs >= curveDurationMs || !curveActiveAt(curveNote.PitchBend, curveLocalMs) {
				continue
			}

			curveBaseNote := curveNote
			if j > 0 {
				previous := notes[j-1]
				previousEndMs := sched.secondsBetweenTicks(note.Position, previous.Position+previous.Duration) * 1000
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
