package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

// Use the actual app state writer/loader and toolkit. Only the source boundary
// substitutes for a warm Matrix cache or a room list that arrives after login.
type startupRooms struct {
	inboxReadSource
	ready bool
}

func (s *startupRooms) Rooms() []model.Room {
	if !s.ready {
		return nil
	}
	return s.Source.Rooms()
}

func (s *startupRooms) Room(id string) (model.Room, bool) {
	if !s.ready {
		return model.Room{}, false
	}
	return s.Source.Room(id)
}

func (s *startupRooms) Communities() []model.Community {
	if !s.ready {
		return nil
	}
	return s.Source.Communities()
}

func TestColdLaunchStartsAtChats(t *testing.T) {
	for _, screen := range []struct {
		name  string
		width int
	}{
		{"desktop", 1150}, {"phone", 390},
	} {
		for _, warm := range []bool{true, false} {
			cache := "delayed"
			if warm {
				cache = "cached"
			}
			t.Run(screen.name+"/"+cache, func(t *testing.T) {
				const room, draft = "!dm-alex", "Keep this exact draft."
				path := filepath.Join(t.TempDir(), "ui.json")
				// Legacy on-disk state keeps a hidden sidebar, an open community
				// chat and a draft. Its view must not be applied to a new session.
				writeState(path, []byte(`{"Nav":1,"Sidebar":false,"Panel":3,"Room":"!dm-alex","Community":"!design","Pushed":true,"Tab":1,"Filter":2,"PhoneTab":1,"LastRooms":["!dm-alex"],"Drafts":{"!dm-alex":"Keep this exact draft."},"Prefs":{"JumpLast":true,"HideReceipts":true}}`))

				src := &startupRooms{inboxReadSource: inboxReadSource{Source: mock.New(time.Now())}, ready: warm}
				src.MarkUnread(room)
				unread, _ := src.Source.Room(room)
				a := New(src, nil)
				a.SetStatePath(path)
				if a.nav != kit.NavTabs || !a.prefs.jumpLast || a.prefs.receipts || !slices.Equal(a.lastRooms, []string{room}) {
					t.Fatal("loading the account lost preferences or Quick Switcher recents")
				}
				tt := ui.NewTester(a.View, screen.width, 800)
				settle(tt)
				assertLanding := func() {
					t.Helper()
					if a.room != "" || a.community != "" || a.pushed || tt.HasText("Send") || len(src.reads) != 0 {
						t.Fatalf("startup selected %q in %q (pushed %t), reads %v", a.room, a.community, a.pushed, src.reads)
					}
					if a.tab != 0 || a.phoneTab != 0 || !slices.Contains(tt.Texts(), "Chats") ||
						screen.width > 400 && !tt.HasText("Select a chat") {
						t.Fatalf("not on the Chats landing: %v", tt.Texts())
					}
				}
				assertLanding()
				if !warm {
					src.ready = true
					src.MarkUnread(room) // the mock emits Source.OnChange, as a joined room arriving does
					settle(tt)
					assertLanding()
				}
				if !tt.HasText("Alex Rivera") || !slices.Contains(tt.Texts(), "Chats") {
					t.Fatalf("chat list missing: %v", tt.Texts())
				}
				snap(t, "cold-chats-"+screen.name+"-"+cache, tt)

				if screen.width > 400 {
					clickReadIntent(t, tt, "Open unread inbox")
				} else {
					clickReadIntent(t, tt, "Inbox")
				}
				if !tt.HasText("Unread chats and rooms") || len(src.reads) != 0 {
					t.Fatalf("checking Inbox was not passive: reads %v", src.reads)
				}
				if got, _ := src.Room(room); got.Unread != unread.Unread || got.Mentions != unread.Mentions {
					t.Fatalf("badge changed without choosing a room: %+v -> %+v", unread, got)
				}
				if screen.width > 400 {
					clickReadIntent(t, tt, "Close unread inbox")
				} else {
					clickReadIntent(t, tt, "Chats")
				}
				clickReadIntent(t, tt, "Alex Rivera")
				if a.room != room || !tt.HasText("Send") || a.draft(room).DraftText() != draft || !slices.Equal(src.reads, []string{room}) {
					t.Fatalf("explicit selection did not open the saved draft and read the room: room=%q draft=%q reads=%v", a.room, a.draft(room).DraftText(), src.reads)
				}
			})
		}
	}
}

func clickReadIntent(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

func TestBackAndForwardKeepUnread(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera")
	clickReadIntent(t, tt, "Mira")
	for _, id := range []string{"!dm-alex", "!dm-mira"} {
		src.MarkUnread(id)
	}
	src.reads = nil
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "!dm-alex" || !tt.HasText("Message Alex Rivera") || len(src.reads) != 0 {
		t.Fatalf("Back: room=%q reads=%v", a.room, src.reads)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "" || !tt.HasText("Select a chat") || len(src.reads) != 0 {
		t.Fatalf("Back to startup list: room=%q reads=%v", a.room, src.reads)
	}
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.room != "!dm-alex" || !tt.HasText("Message Alex Rivera") || len(src.reads) != 0 {
		t.Fatalf("Forward from startup list: room=%q reads=%v", a.room, src.reads)
	}
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.room != "!dm-mira" || !tt.HasText("Message Mira") || len(src.reads) != 0 {
		t.Fatalf("Forward: room=%q reads=%v", a.room, src.reads)
	}
	// Use the real context menu on an unread chat, not a handler shortcut.
	item, ok := tt.Find("Mira")
	if !ok {
		t.Fatal("Mira's row is missing")
	}
	tt.RightClickAt(item.X+item.W/2, item.Y+item.H/2)
	if err := tt.ChooseMenuItem("Mark as read"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r, _ := src.Room(a.room); r.Unread != 0 || !slices.Equal(src.reads, []string{a.room}) {
		t.Fatalf("Mark as read: unread=%d reads=%v", r.Unread, src.reads)
	}
}

func TestJumpLastOnSpaceSwitchKeepsUnread(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav, a.prefs.jumpLast = kit.NavRail, true
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera")
	clickReadIntent(t, tt, "Design Collective")
	clickReadIntent(t, tt, "design-crit")
	src.MarkUnread("!dm-alex")
	src.MarkUnread("!crit")
	src.reads = nil
	clickReadIntent(t, tt, "Chats")
	if a.room != "!dm-alex" || !tt.HasText("Message Alex Rivera") || len(src.reads) != 0 {
		t.Fatalf("switch to Chats: room=%q reads=%v", a.room, src.reads)
	}
	clickReadIntent(t, tt, "Design Collective")
	if a.room != "!crit" || !tt.HasText("Message #design-crit") || len(src.reads) != 0 {
		t.Fatalf("switch to community: room=%q reads=%v", a.room, src.reads)
	}
}

func TestFocusedTimelineDoesNotAcknowledgeUnpresentedRows(t *testing.T) {
	for _, width := range []int{1200, 390} {
		a := New(mock.New(time.Now()), nil)
		room, events := longTimeline(a, 60)
		src := &readSource{timeline: timeline{a.src, events}}
		a.src = src
		a.open(room.ID)
		tt := ui.NewTester(a.View, width, 800)
		settle(tt)
		opened := src.marks
		a.windowFocusChanged(false)
		tt.SetFocused(false)
		src.unread = 2
		src.tl = append(src.tl, model.Event{ID: "$while-away", Room: room.ID, Sender: room.Partner,
			Kind: model.EventText, Body: "Arrived while the window was away", Time: time.Now()})
		settle(tt)
		if src.marks != opened || src.unread != 2 {
			t.Fatalf("width %d: background sync acknowledged unread: %d marks, %d unread", width, src.marks-opened, src.unread)
		}
		a.windowFocusChanged(true)
		tt.SetFocused(true)
		settle(tt)
		if !tt.HasText("Arrived while the window was away") || a.room != room.ID || src.marks != opened || src.unread != 2 {
			t.Fatalf("width %d: resume did not preserve room and unread: room=%q unread=%d marks=%d (opened %d)", width, a.room, src.unread, src.marks, opened)
		}
	}
}

type searchReadIntentSource struct {
	*messageUnreadSource
	hit model.SearchHit
}

func (s searchReadIntentSource) Search(_ context.Context, _ model.SearchQuery, done func([]model.SearchHit, bool, string)) {
	done([]model.SearchHit{s.hit}, true, "")
}

func TestSearchHitKeepsNewerMessagesUnread(t *testing.T) {
	base := mock.New(time.Now())
	a := New(base, nil)
	room, events := longTimeline(a, 90)
	src := &messageUnreadSource{pagedSource: &pagedSource{Source: base, all: events, held: 30}}
	base.MarkUnread(room.ID)
	old := events[25]
	a.src = searchReadIntentSource{src, model.SearchHit{Room: room.ID, Event: old.ID, Sender: old.Sender, Body: old.Body, Time: old.Time}}
	a.openSearch("number 25")
	a.srch.waiting, a.srch.dueAt = a.srch.Text, time.Time{}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	who, _ := src.Person(old.Sender)
	clickReadIntent(t, tt, "Go to the message from "+who.Name)
	if len(src.reads) != 0 || a.view != viewSearch || !tt.HasText("Finding message…") || src.asks != 1 {
		t.Fatalf("search result failed to seek without reading: room=%q reads=%v", a.room, src.reads)
	}
	for range 2 {
		if a.noticeVisit == nil {
			break
		}
		src.land()
		a.srcGen++ // Matrix publishes each completed history page via OnChange.
		settle(tt)
	}
	if a.room != room.ID || !tt.HasText(old.Body) || !tt.HasText(events[24].Body) || tt.HasText(events[89].Body) || len(src.reads) != 0 {
		t.Fatalf("search target or surrounding history missing, or read advanced: %v", src.reads)
	}
	clickReadIntent(t, tt, "Jump to latest")
	if !tt.HasText(events[89].Body) || !slices.Equal(src.reads, []string{room.ID}) {
		t.Fatalf("explicit Jump to latest did not present the tail and mark it read: %v", src.reads)
	}
}

func TestNotificationClickVisitsItsMessageWithoutReadingLatest(t *testing.T) {
	base := mock.New(time.Now())
	room, events := longTimeline(New(base, nil), 90)
	var banner mygo.NotificationOptions
	show := showNotification
	showNotification = func(opts mygo.NotificationOptions) { banner = opts }
	t.Cleanup(func() { showNotification = show })
	old := events[25]
	New(base, nil).desktopNotice(model.Notice{Room: room.ID, Event: old.ID, Title: room.Name, Body: old.Body}, true, false)

	// A banner can outlive the App that produced it. Follow exactly the ID
	// received from MyGo on a freshly opened account.
	src := &inboxReadSource{Source: base}
	base.MarkUnread(room.ID)
	a := New(timelineReadIntentSource{src, events}, nil)
	tt := ui.NewTester(a.View, 390, 800)
	settle(tt)
	a.OpenFromNotification(banner.ID)
	settle(tt)
	if a.room != room.ID || !tt.HasText(old.Body) || !tt.HasText(events[24].Body) || tt.HasText(events[89].Body) || len(src.reads) != 0 {
		t.Fatalf("click lost notification target or read the tail: room=%q reads=%v", a.room, src.reads)
	}
}

type timelineReadIntentSource struct {
	*inboxReadSource
	events []model.Event
}

func (s timelineReadIntentSource) Timeline(string) []model.Event { return s.events }

type newerOnLatestSource struct {
	*readSource
	app *App
}

func (s newerOnLatestSource) Timeline(id string) []model.Event {
	if s.app.unreadLatest.room == id && s.tl[len(s.tl)-1].ID != "$racing-tail" {
		s.tl = append(s.tl, model.Event{ID: "$racing-tail", Room: id, Sender: "@alex:example.com",
			Kind: model.EventText, Body: "A newer message during the jump", Time: time.Now()})
		s.unread = 2
	}
	return s.tl
}

func TestJumpToLatestDoesNotReadASyncThatRacesTheScroll(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	room, events := longTimeline(a, 80)
	src := &readSource{timeline: timeline{a.src, events}}
	a.src = newerOnLatestSource{src, a}
	a.openRoom(room.ID, openRoomPassively)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	opened := src.marks
	a.listState(room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if !tt.HasText("A newer message during the jump") || src.marks != opened || src.unread != 2 {
		t.Fatalf("jump lost the end or acknowledged the racing sync: marks %d -> %d, unread=%d", opened, src.marks, src.unread)
	}
}

func TestPhoneMarkAsReadAfterPassiveResume(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	tt := ui.NewTester(a.View, 390, 800)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera")
	src.reads = nil
	src.MarkUnread(a.room)
	settle(tt)
	clickReadIntent(t, tt, "More")
	if len(src.reads) != 0 {
		t.Fatalf("opening the action sheet acknowledged unread: %v", src.reads)
	}
	snap(t, "phone-mark-as-read", tt)
	clickReadIntent(t, tt, "Mark as read")
	if r, _ := src.Room(a.room); r.Unread != 0 || !slices.Equal(src.reads, []string{a.room}) {
		t.Fatalf("Mark as read: unread=%d reads=%v", r.Unread, src.reads)
	}
}
