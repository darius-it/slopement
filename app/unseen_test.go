package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

// unseenSource says one room has new messages nothing notified about.
type unseenSource struct {
	*mock.Source
	room  string
	muted bool
}

func (s unseenSource) mark(r model.Room) model.Room {
	r.Unread, r.Mentions, r.Unseen = 0, 0, r.ID == s.room
	r.Muted = r.Unseen && s.muted
	return r
}

func (s unseenSource) Room(id string) (model.Room, bool) {
	r, ok := s.Source.Room(id)
	return s.mark(r), ok
}

func (s unseenSource) Rooms() []model.Room {
	rooms := s.Source.Rooms()
	for i := range rooms {
		rooms[i] = s.mark(rooms[i])
	}
	return rooms
}

// A chat set to mentions only has no unread count: it still says it has new
// messages, everywhere a count would show.
func TestUnseenChatShowsInEveryLayout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		nav   kit.NavLayout
		width int
	}{{"rail", kit.NavRail, 1200}, {"tabs", kit.NavTabs, 1200}, {"inbox", kit.NavInbox, 1200}, {"phone", kit.NavTabs, 390}} {
		a := New(unseenSource{Source: mock.New(time.Now()), room: "!trip"}, nil)
		a.nav = tc.nav
		tt := ui.NewTester(a.View, tc.width, 800)
		settle(tt)
		snap(t, "unseen-"+tc.name, tt)
		row, ok := tt.AccessByRole(ui.RoleButton, "Lisbon trip")
		if !ok || row.Description != "New messages" {
			t.Errorf("%s: the chat's row says %q", tc.name, row.Description)
		}
		if n := a.inboxCount(); !n.unseen || n.unread != 0 {
			t.Errorf("%s: inbox = %+v", tc.name, n)
		}
	}
}

func TestUnseenRoomsReachTheInboxAndCommunity(t *testing.T) {
	a := New(unseenSource{Source: mock.New(time.Now()), room: "!crit"}, nil)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	if lines := a.unreadInboxLines(); len(lines) == 0 {
		t.Fatal("the unread inbox left the room out")
	}
	r, _ := a.src.Room("!crit")
	cm, _ := a.communityOf(r.Community)
	if unread, mentions := a.communityCounts(cm); !unread || mentions != 0 {
		t.Fatalf("community: unread=%v mentions=%d", unread, mentions)
	}

	muted := New(unseenSource{Source: mock.New(time.Now()), room: "!crit", muted: true}, nil)
	mt := ui.NewTester(muted.View, 1200, 800)
	settle(mt)
	if n := muted.inboxCount(); n.any() || len(muted.unreadInboxLines()) != 0 {
		t.Fatalf("a muted room asks for attention: %+v", n)
	}
}

// Reading along stops at the first thing between the user and the chat.
func TestReadingAlongEnds(t *testing.T) {
	for name, interrupt := range map[string]func(*App, *ui.Tester, string){
		"focus lost and back": func(a *App, tt *ui.Tester, _ string) {
			a.windowFocusChanged(false)
			tt.SetFocused(false)
			settle(tt)
			a.windowFocusChanged(true)
			tt.SetFocused(true)
		},
		"marked unread by hand": func(a *App, _ *ui.Tester, room string) {
			a.roomAction(room, kit.RoomAction{MarkUnread: true})
		},
		"settings and back": func(a *App, tt *ui.Tester, _ string) {
			a.view = viewSettings
			settle(tt)
			a.view = viewRoom
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := testApp()
			room, tl := longTimeline(a, 40)
			rs := &readSource{timeline: timeline{a.src, tl}}
			a.src = rs
			a.open(room.ID)
			tt := ui.NewTester(a.View, 1200, 800)
			settle(tt)
			if a.following.room != room.ID {
				t.Fatal("an opened chat is not followed")
			}
			interrupt(a, tt, room.ID)
			settle(tt)
			marks := rs.marks
			rs.unread = 1
			rs.timeline.tl = append(rs.timeline.tl, model.Event{ID: "$late", Room: room.ID, Sender: room.Partner,
				Kind: model.EventText, Body: "late", Time: time.Now()})
			settle(tt)
			settle(tt)
			if rs.marks != marks || rs.unread != 1 {
				t.Fatalf("read without the user: marks %d -> %d", marks, rs.marks)
			}
		})
	}
}
