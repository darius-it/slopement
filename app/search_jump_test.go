package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

type searchJumpSource struct {
	*thrSource
	hit    model.SearchHit
	reads  []string
	unread bool
}

func (s *searchJumpSource) Search(_ context.Context, _ model.SearchQuery, reply func([]model.SearchHit, bool, string)) {
	reply([]model.SearchHit{s.hit}, true, "")
}

func (s *searchJumpSource) MarkRead(room string) { s.reads = append(s.reads, room) }

func (s *searchJumpSource) Room(id string) (model.Room, bool) {
	r, ok := s.thrSource.Room(id)
	if s.unread {
		r.Unread = 2
	}
	return r, ok
}

func TestCompactSearchHitBackRestoresActualOrigin(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, back := range []string{"header", "system"} {
		for _, origin := range []string{"room", "list"} {
			t.Run(back+"/"+origin, func(t *testing.T) {
				a, ts, _ := thrApp(t)
				a.open("!dm-alex")
				s := &searchJumpSource{thrSource: ts}
				a.src = s
				target := s.Timeline("!crit")[1]
				s.hit = model.SearchHit{Room: "!crit", Event: target.ID, Sender: target.Sender, Body: target.Body, Time: target.Time}
				tt := ui.NewTester(a.View, 390, 720)
				settle(tt)
				if origin == "list" {
					clickSearchControl(t, tt, "Back")
					if a.pushed || a.room != "!dm-alex" || !tt.HasText("New chat") {
						t.Fatal("fixture must retain a selected room while showing Chats")
					}
				}
				s.reads, s.unread = nil, true
				tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
				settle(tt)
				tt.Type("notes")
				settle(tt)
				person, _ := s.Person(target.Sender)
				label := "Go to the message from " + person.Name
				clickSearchControl(t, tt, label)
				if !a.pushed || a.room != "!crit" || !tt.HasText(target.Body) {
					t.Errorf("result did not open the target room: %q (pushed %v)", a.room, a.pushed)
				}
				goBack := func() {
					t.Helper()
					if back == "system" {
						// Android's host offers Escape before the router Back key.
						view := a.view
						tt.Key(0, ui.KeyEscape)
						if a.view != view {
							t.Fatal("Escape consumed system Back before it reached the router")
						}
						tt.Key(0, ui.KeyBack)
						settle(tt)
					} else {
						clickSearchControl(t, tt, "Back")
					}
				}
				goBack()
				if a.view != viewSearch || a.srch.Text != "notes" || !tt.HasText(label) {
					t.Errorf("first Back did not restore search and its hits: view %d text %q", a.view, a.srch.Text)
				} else {
					goBack()
				}
				if a.view != viewRoom || a.room != "!dm-alex" || a.pushed != (origin == "room") || tt.HasText("New chat") != (origin == "list") {
					t.Errorf("second Back did not restore %s: view %d room %q pushed %v", origin, a.view, a.room, a.pushed)
				}
				if len(s.reads) != 0 {
					t.Errorf("search navigation sent read markers: %v", s.reads)
				}
			})
		}
	}
}

func TestCompactSearchBackRestoresResultScroll(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	a, ts, room := thrApp(t)
	_, tl := longTimeline(a, 40)
	for i := range tl {
		tl[i].Room = room.ID
	}
	ts.tl = tl
	s := &heldSearch{Source: ts}
	a.src = s
	a.openSearch("message")
	tt := ui.NewTester(a.View, 390, 650)
	settle(tt)
	var hits []model.SearchHit
	for _, ev := range tl {
		hits = append(hits, model.SearchHit{Room: ev.Room, Event: ev.ID, Body: ev.Body, Sender: ev.Sender, Time: ev.Time})
	}
	s.replies[0](hits, true, "")
	settle(tt)
	tt.Scroll(290, 320, 0, 850)
	settle(tt)
	label := tl[20].Body
	before, ok := tt.Find(label)
	if !ok || before.H <= 0 || before.Y < 100 || before.Y+before.H > 650 {
		t.Fatalf("fixture is not scrolled to a visible result: %+v", before)
	}
	tt.ClickAt(before.X+before.W/2, before.Y+before.H/2)
	settle(tt)
	if a.view != viewRoom || a.flash != tl[20].ID {
		t.Fatal("the visible result did not open at its message")
	}
	clickSearchControl(t, tt, "Back")
	if after, ok := tt.Find(label); a.view != viewSearch || !ok || after != before {
		t.Fatalf("Back did not restore the same result position: %+v -> %+v", before, after)
	}
}

func TestSearchReplyJumpKeepsThreadDraft(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	a, ts, room := thrApp(t)
	// A reply in a different thread, by the same person.
	other := ts.tl[3]
	other.ID, other.ThreadRoot, other.Body = "$other-reply", ts.tl[3].ID, "needle in the other thread"
	ts.tl = append(ts.tl, other)
	s := &searchJumpSource{thrSource: ts, hit: model.SearchHit{Room: room.ID, Event: other.ID, Sender: other.Sender, Body: other.Body, Time: other.Time}}
	a.src = s
	tt := ui.NewTester(a.View, 1350, 740)
	settle(tt)
	clickSearchControl(t, tt, "Open the thread: 2 replies")
	clickSearchControl(t, tt, "Reply in thread")
	tt.Type("a draft for the original thread")
	if a.thread.draft().String() != "a draft for the original thread" {
		t.Fatal("fixture did not enter the draft")
	}
	s.unread = true
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	tt.Type("needle")
	settle(tt)
	person, _ := s.Person(other.Sender)
	clickSearchControl(t, tt, "Go to the message from "+person.Name)
	if a.thread.Root != other.ThreadRoot || a.thread.draft().String() != "" || !tt.HasText(other.Body) {
		t.Errorf("jump did not show the other reply with its own editor: %q %q", a.thread.Root, a.thread.draft().String())
	}
	if a.flash != other.ID {
		t.Errorf("the exact thread reply wasn't highlighted: %q", a.flash)
	}
	if len(s.reads) != 0 {
		t.Errorf("historical reply jump sent a read marker: %v", s.reads)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.thread.Root != ts.tl[2].ID || a.thread.draft().String() != "a draft for the original thread" || !tt.HasText("first threaded reply") {
		t.Fatalf("original thread/draft not restored: %q %q", a.thread.Root, a.thread.draft().String())
	}
	if len(s.reads) != 0 {
		t.Errorf("Back from search acknowledged messages: %v", s.reads)
	}
	snap(t, "search-back-thread-wide", tt)
	clickSearchControl(t, tt, "Send reply")
	if len(ts.sent) != 1 || ts.sent[0] != [3]string{room.ID, ts.tl[2].ID, "a draft for the original thread"} {
		t.Fatalf("draft sent to the wrong place: %v", ts.sent)
	}
	clickSearchControl(t, tt, "Close the panel")
	clickSearchControl(t, tt, "Open the thread: 2 replies")
	if a.thread.draft().String() != "" {
		t.Fatal("revisiting the original thread brought back a sent draft")
	}
}
