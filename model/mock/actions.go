package mock

import (
	"slices"
	"strings"

	"slopement/model"
)

var _ model.Actions = (*Source)(nil)

func (s *Source) Edit(room, event, markdown string) {
	r, ok := s.rooms[room]
	if !ok || strings.TrimSpace(markdown) == "" {
		return
	}
	timeline := s.timeline[room]
	for i := range timeline {
		e := &timeline[i]
		if e.ID != event || e.Sender != s.me.ID || e.Pending || e.Failed {
			continue
		}
		e.Body, e.Formatted, e.Edited = markdown, "", true
		if i == len(timeline)-1 {
			r.Preview = "You: " + firstLine(markdown)
		}
		s.emit()
		return
	}
}

func (s *Source) Redact(room, event, _ string) {
	timeline := s.timeline[room]
	for i, e := range timeline {
		if e.ID != event || e.Sender != s.me.ID {
			continue
		}
		s.timeline[room] = slices.Delete(timeline, i, i+1)
		s.unpin(room, event)
		s.emit()
		return
	}
}

func (s *Source) Pin(room, event string, on bool) {
	if on {
		if s.IsPinned(room, event) || !slices.ContainsFunc(s.timeline[room], func(e model.Event) bool { return e.ID == event }) {
			return
		}
		if s.pins == nil {
			s.pins = make(map[string][]string)
		}
		s.pins[room] = append(s.pins[room], event)
	} else {
		s.unpin(room, event)
	}
	s.emit()
}

func (s *Source) unpin(room, event string) {
	if i := slices.Index(s.pins[room], event); i >= 0 {
		s.pins[room] = slices.Delete(s.pins[room], i, i+1)
	}
}

func (s *Source) IsPinned(room, event string) bool { return slices.Contains(s.pins[room], event) }
func (s *Source) Pinned(room string) []string      { return slices.Clone(s.pins[room]) }
