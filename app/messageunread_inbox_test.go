package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model/mock"
)

type messageUnreadSource struct {
	*pagedSource
	reads, unreads []string
}

func (s *messageUnreadSource) MarkRead(room string) {
	s.reads = append(s.reads, room)
	s.Source.MarkRead(room)
}

func (s *messageUnreadSource) MarkUnread(room string) {
	s.unreads = append(s.unreads, room)
	s.Source.MarkUnread(room)
}

func TestMessageUnreadInboxRevisitsEvictedMarkerWithoutChangingMessageCounts(t *testing.T) {
	base := mock.New(time.Now())
	a := New(base, nil)
	room, tl := longTimeline(a, 90)
	src := &messageUnreadSource{pagedSource: &pagedSource{Source: base, all: tl, held: len(tl)}}
	a.src = src
	a.open(room.ID)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	a.listState(room.ID).ScrollTo(26, ui.Center)
	settle(tt)
	msg, ok := tt.Find("message number 25")
	if !ok || msg.H <= 0 {
		t.Fatal("target message is not visible")
	}
	before := a.inboxCount()
	src.reads, src.unreads = nil, nil
	tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
	if err := tt.ChooseMenuItem("Mark unread from here"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(src.reads) != 0 || len(src.unreads) != 0 {
		t.Fatalf("message action touched source reads: reads %v, unreads %v", src.reads, src.unreads)
	}
	if got := a.inboxCount(); got.unread != before.unread || got.mentions != before.mentions {
		t.Fatalf("local marker changed numeric message counts: before %+v, after %+v", before, got)
	} else if !got.marked {
		t.Fatal("local Inbox indicator is missing")
	}
	// An explicit visit to the latest messages reads the room, not the bookmark.
	base.MarkUnread(room.ID)
	clickReadIntent(t, tt, "Jump to latest")
	if len(src.reads) != 1 || src.reads[0] != room.ID || !a.hasMessageUnread(room.ID) {
		t.Fatalf("reading the room did not preserve the marker: reads %v, markers %v", src.reads, a.messageUnread)
	}
	a.open("!matrix")
	base.Mute(room.ID, time.Time{})
	src.held = 30 // the marked event is no longer in the loaded timeline
	settle(tt)
	src.reads = nil
	tt.Key(ui.Cmd, ui.KeyI)
	settle(tt)
	if err := tt.Click((unreadInboxLine{room: room, marker: true}).label()); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(src.reads) != 0 {
		t.Fatalf("opening an older marker marked newest read while history was withheld: %v", src.reads)
	}
	if a.room != room.ID || !tt.HasText("Finding message") || src.asks == 0 {
		t.Fatal("opening the marked room from Inbox did not seek its evicted marker")
	}
	for range 2 {
		if a.jumpID == "" {
			break
		}
		src.land()
		settle(tt)
	}
	line, found := tt.Find("Marked unread on this device")
	msg, visible := tt.Find("message number 25")
	if !found || !visible || line.Y >= msg.Y || tt.HasText("Finding message") {
		first, last := a.listState(room.ID).Visible()
		t.Fatalf("did not revisit the exact marker: divider %+v, message %+v, range %d–%d, texts %v", line, msg, first, last, tt.Texts())
	}
	// With no history left, losing the exact event (for example to redaction)
	// must not move the divider to a neighbouring event or clear the marker.
	src.all = append(src.all[:25], src.all[26:]...)
	src.held = len(src.all)
	settle(tt)
	if err := tt.Click("Jump to unread marker"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Couldn't find that message in this room's history") || tt.HasText("Marked unread on this device") || !a.hasMessageUnread(room.ID) {
		t.Fatal("missing message did not leave a clearable marker without a divider")
	}
	if err := tt.Click("Clear unread marker"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.inboxCount().marked || a.hasMessageUnread(room.ID) {
		t.Fatal("the local indicator survived explicit clear")
	}
}
