package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/model/mock"
)

type unreadHandoffSource struct {
	timeline
	onRead func(string)
}

func (s unreadHandoffSource) MarkRead(id string) {
	if s.onRead != nil {
		s.onRead(id)
	}
	s.Source.MarkRead(id)
}

func TestMessageUnreadLandedMarkerHandsOffToVisibleLatest(t *testing.T) {
	for _, input := range []string{"mouse", "enter", "mouse-after-people"} {
		t.Run(input, func(t *testing.T) {
			base := mock.New(time.Now())
			a := New(base, nil)
			room, events := longTimeline(a, 90)
			reads := 0
			early := false
			ls := a.listState(room.ID)
			a.src = &unreadHandoffSource{timeline: timeline{base, events}, onRead: func(id string) {
				if id != room.ID {
					return
				}
				reads++
				first, last := ls.Visible()
				early = early || !ls.AtEnd() || first > last || last != len(a.rows(room.ID))-1
			}}
			a.open("!matrix")
			a.messageUnread = map[string]unreadBookmark{room.ID: {Event: events[25].ID, Time: events[25].Time}}
			base.MarkUnread(room.ID)
			tt := ui.NewTester(a.View, 1200, 800)
			activate := func(label string) {
				t.Helper()
				tt.Key(ui.Cmd, ui.KeyI)
				settle(tt)
				if input != "enter" {
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					return
				}
				for range 12 {
					tt.Key(0, ui.KeyDown)
					if n, ok := tt.AccessByRole(ui.RoleListItem, label); ok && n.Selected {
						tt.Key(0, ui.KeyEnter)
						return
					}
				}
				t.Fatalf("could not select %q", label)
			}
			activate("Jump to unread marker in " + room.Name)
			settle(tt)
			if a.jumpID != "" || ls.AtEnd() || !tt.HasText("Marked unread on this device") || tt.HasText(events[89].Body) || reads != 0 {
				t.Fatal("fixture did not land at the old marker away from latest without reading")
			}
			if input == "mouse-after-people" {
				if err := tt.Click("People"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if a.view != viewPeople || a.unreadReviewRoom != "" || reads != 0 {
					t.Fatal("leaving the marker did not end the visit without reading")
				}
			}
			activate(inboxRoomLabel(room))
			settle(tt)
			last, ok := tt.Find(events[89].Body)
			if early || !ok || last.H <= 0 || reads != 1 || a.jumpID != "" || !a.hasMessageUnread(room.ID) {
				t.Fatalf("live route did not show and read latest without replay: latest %+v, early read %v, reads %d, seek %q", last, early, reads, a.jumpID)
			}
			settle(tt)
			if !ls.AtEnd() || reads != 1 || tt.HasText("Marked unread on this device") {
				t.Fatal("old seek replayed or sent duplicate read")
			}
		})
	}
}
