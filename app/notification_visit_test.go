package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"slopement/model"
	"slopement/model/mock"
)

type notificationVisitSource struct {
	*inboxReadSource
	room   model.Room
	events []model.Event
	ready  bool
}

func (s *notificationVisitSource) Room(id string) (model.Room, bool) {
	if id == s.room.ID {
		return s.room, s.ready
	}
	return s.Source.Room(id)
}

func (s *notificationVisitSource) Rooms() []model.Room {
	if s.ready {
		return append(s.Source.Rooms(), s.room)
	}
	return s.Source.Rooms()
}

func (s *notificationVisitSource) Timeline(room string) []model.Event {
	if room == s.room.ID {
		if s.ready {
			return s.events
		}
		return nil
	}
	return s.Source.Timeline(room)
}

func issueNotification(s model.Source, n model.Notice) string {
	var banner mygo.NotificationOptions
	show := showNotification
	showNotification = func(opts mygo.NotificationOptions) { banner = opts }
	defer func() { showNotification = show }()
	New(s, nil).desktopNotice(n, true, false)
	return banner.ID
}

func notificationFixture() *notificationVisitSource {
	base := mock.New(time.Now())
	room, events := longTimeline(New(base, nil), 90)
	room.ID, room.Name = "!old/$opaque:example.org", "Opaque notification room"
	for i := range events {
		events[i].Room = room.ID
	}
	events[25].ID = "$old/$event:example.org"
	return &notificationVisitSource{inboxReadSource: &inboxReadSource{Source: base}, room: room, events: events, ready: true}
}

func TestNotificationVisitOpaqueBannerRoundTrip(t *testing.T) {
	src := notificationFixture()
	room, old := src.room, src.events[25]
	id := issueNotification(src, model.Notice{Room: room.ID, Event: old.ID, Title: room.Name, Body: old.Body})
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	a.OpenFromNotification(id)
	settle(tt)
	if a.room != room.ID || !tt.HasText(old.Body) || tt.HasText(src.events[89].Body) || len(src.reads) != 0 {
		t.Fatalf("clicked banner: room=%q old=%t tail=%t reads=%v", a.room, tt.HasText(old.Body), tt.HasText(src.events[89].Body), src.reads)
	}
}

func TestNotificationVisitRejectsLegacyRoomEvenWhenJoined(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.OpenFromNotification(src.room.ID)
	settle(ui.NewTester(a.View, 1280, 800))
	if a.room != "" || len(src.reads) != 0 {
		t.Fatalf("legacy room click: room=%q reads=%v", a.room, src.reads)
	}
}

func TestNotificationVisitBeforeRoomSync(t *testing.T) {
	src := notificationFixture()
	target := src.events[25]
	id := issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID})
	src.ready = false
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	a.OpenFromNotification(id)
	settle(tt)
	if a.room != "" {
		t.Fatal("opened a room before it was joined")
	}
	src.ready = true
	settle(tt)
	if a.room != src.room.ID || !tt.HasText(target.Body) || len(src.reads) != 0 {
		t.Fatalf("room sync dropped the notification: room=%q reply=%t reads=%v", a.room, tt.HasText(target.Body), src.reads)
	}
}

type notificationThreadSource struct{ *notificationVisitSource }

func (s notificationThreadSource) SendInThread(string, string, string) {}

func TestNotificationVisitThreadReply(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		panel panel
	}{
		{"wide", 1280, panelThread},
		{"narrow", 390, panelNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := notificationFixture()
			root := src.events[2].ID
			for i := 3; i < 89; i++ {
				src.events[i].ThreadRoot = root
			}
			target := src.events[25]
			threaded := notificationThreadSource{src}
			id := issueNotification(threaded, model.Notice{Room: src.room.ID, Event: target.ID, ThreadRoot: root})
			a := New(threaded, nil)
			tt := ui.NewTester(a.View, tc.width, 800)
			settle(tt)
			if tc.panel == panelThread {
				a.openRoom(src.room.ID, openRoomPassively)
				a.openThread(src.room.ID, target)
				settle(tt)
				clickReadIntent(t, tt, "Reply in thread")
				tt.Type("Keep this reply draft")
				settle(tt)
				if a.thread.draft().String() != "Keep this reply draft" {
					t.Fatal("fixture did not type in the thread composer")
				}
			}
			var complete func()
			a.runUI = func(f func()) { complete = f }
			a.OpenFromNotification(id)
			settle(tt)
			if complete == nil {
				t.Fatal("banner did not queue a UI completion")
			}
			complete()
			settle(tt)
			box, visible := tt.Find(target.Body)
			if a.room != src.room.ID || a.panel != tc.panel || !visible || box.W <= 0 || box.H <= 0 || box.X >= float32(tc.width) || len(src.reads) != 0 {
				t.Fatalf("thread click: room=%q panel=%v target=%+v reads=%v", a.room, a.panel, box, src.reads)
			}
			if a.flash != target.ID {
				t.Fatalf("jump target = %q, want %q", a.flash, target.ID)
			}
			if tc.panel == panelThread && a.thread.draft().String() != "Keep this reply draft" {
				t.Fatal("visiting a reply reset the open thread's draft")
			}
			snap(t, "notification-thread-"+tc.name, tt)
		})
	}
}

func TestNotificationVisitDoesNotDisplaceExplicitReselect(t *testing.T) {
	src := notificationFixture()
	const alex = "!dm-alex"
	target := src.events[25]
	id := issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID})
	src.ready = false
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera")
	a.OpenFromNotification(id)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera") // same room and view, but a newer explicit choice
	src.ready = true
	settle(tt)
	if a.room != alex || tt.HasText(target.Body) {
		t.Fatalf("old click displaced explicit reselect: room=%q old target=%t", a.room, tt.HasText(target.Body))
	}
}

func TestNotificationVisitSupersededOnRoomSync(t *testing.T) {
	src := notificationFixture()
	old, next := src.events[25], src.events[50]
	first := issueNotification(src, model.Notice{Room: src.room.ID, Event: old.ID})
	second := issueNotification(src, model.Notice{Room: src.room.ID, Event: next.ID})
	src.ready = false
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	a.OpenFromNotification(first)
	a.OpenFromNotification(second)
	src.ready = true
	settle(tt)
	if !tt.HasText(next.Body) || tt.HasText(old.Body) || len(src.reads) != 0 {
		t.Fatalf("click supersession: old=%t new=%t reads=%v", tt.HasText(old.Body), tt.HasText(next.Body), src.reads)
	}
}

func TestNotificationVisitExpiresBeforeRoomSync(t *testing.T) {
	src := notificationFixture()
	id := issueNotification(src, model.Notice{Room: src.room.ID, Event: src.events[25].ID})
	src.ready = false
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	a.OpenFromNotification(id)
	settle(tt)
	a.noticeVisit.deadline = time.Now().Add(-time.Second)
	src.ready = true
	settle(tt)
	if a.room != "" || a.noticeVisit != nil || len(src.reads) != 0 {
		t.Fatalf("expired click opened room=%q reads=%v", a.room, src.reads)
	}
}

func TestNotificationVisitQueuedCompletionLosesToNewerAction(t *testing.T) {
	for _, tc := range []string{"selection", "keyboard help", "new banner", "detached"} {
		t.Run(tc, func(t *testing.T) {
			src := notificationFixture()
			old, next := src.events[25], src.events[50]
			first := issueNotification(src, model.Notice{Room: src.room.ID, Event: old.ID})
			second := issueNotification(src, model.Notice{Room: src.room.ID, Event: next.ID})
			a := New(src, nil)
			var queued []func()
			a.runUI = func(f func()) { queued = append(queued, f) }
			tt := ui.NewTester(a.View, 1280, 800)
			settle(tt)
			a.OpenFromNotification(first)
			settle(tt)
			if a.room != "" || len(queued) != 1 {
				t.Fatalf("target committed during build: room=%q callbacks=%d", a.room, len(queued))
			}
			complete := queued[0]
			switch tc {
			case "selection":
				clickReadIntent(t, tt, "Alex Rivera")
			case "keyboard help":
				k := a.workflowKey(workflowHelpShortcut)
				tt.Key(k.mods, k.key)
				settle(tt)
				if !a.keyboardHelp {
					t.Fatal("fixture did not open Keyboard shortcuts")
				}
			case "new banner":
				a.OpenFromNotification(second)
			case "detached":
				a.Detach()
			}
			complete()
			if a.room == src.room.ID {
				t.Fatal("stale callback displaced a newer action")
			}
			if tc == "keyboard help" {
				tt.Key(0, ui.KeyEscape)
				settle(tt)
				if a.room != "" || tt.HasText(old.Body) {
					t.Fatal("closing Keyboard shortcuts replayed the visit")
				}
			}
			if tc == "new banner" {
				settle(tt)
				if len(queued) != 2 {
					t.Fatalf("new click missing: callbacks=%d", len(queued))
				}
				queued[1]()
				settle(tt)
				if !tt.HasText(next.Body) || tt.HasText(old.Body) || len(src.reads) != 0 {
					t.Fatalf("new click failed: next=%t old=%t reads=%v", tt.HasText(next.Body), tt.HasText(old.Body), src.reads)
				}
			}
		})
	}
}

func TestBannerVisitSupersedesPendingExplicitLatest(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	target := src.events[25]
	id := issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID})
	interleaved := false
	ls := a.listState(src.room.ID)
	tt := ui.NewTester(func(c *ui.Context) {
		a.View(c)
		if !interleaved && a.unreadLatest.tail != "" && !ls.AtEnd() {
			interleaved = true
			a.OpenFromNotification(id)
		}
	}, 1280, 800)
	settle(tt)
	ls.ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if !interleaved || !tt.HasText(target.Body) || len(src.reads) != 0 {
		t.Fatalf("newer banner lost to the pending read: interleaved=%t target=%t reads=%v", interleaved, tt.HasText(target.Body), src.reads)
	}
}
