package matrix

import (
	"context"
	"testing"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/format"
)

func TestEtherpadModeratorSendsTheExactURLAsAnOrdinaryMessage(t *testing.T) {
	const destination = "https://pads.example.org/p/notes?mode=readonly#L5)."
	const body = "Etherpad: " + destination
	msg := contentOf(body)
	if msg.MsgType != event.MsgText || msg.Body != body || msg.Format != event.FormatHTML {
		t.Fatal("declaration was not encoded as an ordinary Matrix message with intact fallback")
	}
	var href string
	var walk func(*format.Node)
	walk = func(n *format.Node) {
		if n.Kind == format.Link {
			href = n.Href
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(format.ParseHTML(msg.FormattedBody))
	if href != destination {
		t.Fatal("formatted declaration changed the shared destination")
	}
}

func TestEtherpadIgnoresNonCanonicalPinAndPowerSync(t *testing.T) {
	for _, key := range []*string{nil, new(string)} {
		if key != nil {
			*key = "other"
		}
		s, _ := testSynced()
		r := s.roomOf("!a")
		s.onPinned(context.Background(), &event.Event{RoomID: "!a", StateKey: key,
			Content: event.Content{Parsed: &event.PinnedEventsEventContent{Pinned: []id.EventID{"$not-canonical"}}}})
		s.onPowerLevels(context.Background(), &event.Event{RoomID: "!a", StateKey: key,
			Content: event.Content{Parsed: levels(50, nil, nil)}})
		if got, _ := s.Room("!a"); len(s.Pinned("!a")) != 0 || got.ReadOnly || r.pinsAsked || r.powerAsked {
			t.Error("noncanonical pin or power state changed the room")
		}
	}
}
