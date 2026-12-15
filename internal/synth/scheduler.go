package synth

import (
	"cmp"
	"slices"
	"sync"

	"github.com/SladkyCitron/gotau/internal/timeutil"
	"github.com/SladkyCitron/gotau/sequence"
)

type scheduler struct {
	queue        []sequence.Note
	tpqn         int
	bpm          float64
	tempoChanges []sequence.TempoChange
	tickPos      int
}

func (s *scheduler) enqueue(notes ...sequence.Note) {
	s.queue = append(s.queue, notes...)
	s.ensureQueueSorted()
}

func (s *scheduler) setTempoChanges(changes ...sequence.TempoChange) {
	s.tempoChanges = append(s.tempoChanges[:0], changes...)
	s.ensureQueueSorted()
}

func cmpFn[T sequence.Note | sequence.TempoChange](a, b T) int {
	switch v := any(a).(type) {
	case sequence.Note:
		return cmp.Compare(v.Position, any(b).(sequence.Note).Position)
	case sequence.TempoChange:
		return cmp.Compare(v.Position, any(b).(sequence.TempoChange).Position)
	default:
		panic("unsupported type")
	}
}

func (s *scheduler) ensureQueueSorted() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if !slices.IsSortedFunc(s.queue, cmpFn) {
			slices.SortFunc(s.queue, cmpFn)
		}
	}()
	go func() {
		defer wg.Done()
		if !slices.IsSortedFunc(s.tempoChanges, cmpFn) {
			slices.SortFunc(s.tempoChanges, cmpFn)
		}
	}()
	wg.Wait()
}

func (s *scheduler) pop() (sequence.Note, bool) {
	if len(s.queue) == 0 {
		return sequence.Note{}, false
	}
	note := s.queue[0]
	s.queue = s.queue[1:]
	return note, true
}

func (s *scheduler) peek() (sequence.Note, bool) {
	if len(s.queue) == 0 {
		return sequence.Note{}, false
	}
	return s.queue[0], true
}

func (s *scheduler) tempoAt(tick int) float64 {
	//TODO: this is copied from the sequence package, maybe we can unify it using an abstraction
	tempo := s.bpm
	for _, change := range s.tempoChanges {
		if change.Position > tick {
			break
		}
		tempo = change.Tempo
	}
	return tempo
}

func (s *scheduler) secondsAtTick(tick int) float64 {
	if tick < 0 {
		return -s.secondsBetweenTicks(tick, 0)
	}
	return s.secondsBetweenTicks(0, tick)
}

func (s *scheduler) secondsBetweenTicks(start, end int) float64 {
	if start == end {
		return 0
	}
	if end < start {
		return -s.secondsBetweenTicks(end, start)
	}

	position := start
	tempo := s.tempoAt(start)
	seconds := 0.0
	for _, change := range s.tempoChanges {
		if change.Position <= position {
			continue
		}
		if change.Position >= end {
			break
		}
		seconds += timeutil.TicksToSeconds(change.Position-position, s.tpqn, tempo)
		position = change.Position
		tempo = change.Tempo
	}
	return seconds + timeutil.TicksToSeconds(end-position, s.tpqn, tempo)
}
