package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestReselectingHistoricalChatVisitsLatestBeforeReading(t *testing.T) {
	for _, width := range []int{1200, 390} {
		base := mock.New(time.Now())
		a := New(base, nil)
		room, events := longTimeline(a, 90)
		base.MarkUnread(room.ID)
		reads := 0
		a.src = unreadHandoffSource{timeline: timeline{base, events}, onRead: func(id string) {
			if id == room.ID {
				if !a.listState(id).AtEnd() {
					t.Error("read was sent from the historical position")
				}
				reads++
			}
		}}
		a.openMessage(room.ID, events[25].ID, events[25].Time)
		tt := ui.NewTester(a.View, width, 800)
		settle(tt)
		if !tt.HasText(events[25].Body) || tt.HasText(events[89].Body) || reads != 0 {
			t.Fatalf("width %d: did not land on old message passively", width)
		}
		if width == 390 {
			clickReadIntent(t, tt, "Back")
		}
		clickReadIntent(t, tt, room.Name)
		if !tt.HasText(events[89].Body) || reads != 1 {
			t.Fatalf("width %d: selection did not visit and read the latest message: reads=%d", width, reads)
		}
	}
}

func TestSelectingChatKeepsUnreadUntilLatestIsLaidOut(t *testing.T) {
	base := mock.New(time.Now())
	a := New(base, nil)
	room, events := longTimeline(a, 60)
	base.MarkUnread(room.ID)
	reads := 0
	a.src = unreadHandoffSource{timeline: timeline{base, events}, onRead: func(id string) {
		reads++
		ls := a.listState(id)
		first, last := ls.Visible()
		if id != room.ID || !ls.AtEnd() || first > last || last != len(a.rows(id))-1 {
			t.Error("chat selection acknowledged before the latest row was laid out")
		}
	}}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	a.open(room.ID)
	settle(tt)
	if reads != 1 || !tt.HasText(events[59].Body) {
		t.Fatalf("selection did not show and acknowledge the tail once: reads=%d", reads)
	}
}

func TestLatestVisitCannotReadThroughAnOverlay(t *testing.T) {
	for _, layer := range []string{"Quick Switcher", "Keyboard shortcuts"} {
		t.Run(layer, func(t *testing.T) {
			base := mock.New(time.Now())
			a := New(base, nil)
			room, events := longTimeline(a, 90)
			src := &inboxReadSource{Source: base}
			a.src = timelineReadIntentSource{src, events}
			a.openRoom(room.ID, openRoomPassively)
			tt := ui.NewTester(a.View, 1200, 800)
			settle(tt)
			a.listState(room.ID).ScrollTo(0, ui.Start)
			settle(tt)
			a.queueLatest(room.ID, a.rows(room.ID))
			if layer == "Quick Switcher" {
				a.Actions().QuickSwitcher()
			} else {
				a.Actions().KeyboardHelp()
			}
			settle(tt)
			if len(src.reads) != 0 {
				t.Fatalf("scroll acknowledged through %s: %v", layer, src.reads)
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if len(src.reads) != 0 {
				t.Fatalf("dismissal replayed canceled acknowledgement: %v", src.reads)
			}
		})
	}
}

func TestReturnToCallDoesNotReadChat(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	const room = "!dm-alex"
	a.openRoom(room, openRoomPassively)
	a.inCall, a.callSess = room, &callSession{room: room, status: "Joining…"}
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	clickReadIntent(t, tt, "Back")
	src.MarkUnread(room)
	clickReadIntent(t, tt, "Return")
	if a.room != room || !a.pushed || len(src.reads) != 0 {
		t.Fatalf("call return: room=%q pushed=%t reads=%v", a.room, a.pushed, src.reads)
	}
}

func TestOpeningJoinedRoomDoesNotAcknowledgeItsHistory(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	const room = "!crit"
	src.MarkUnread(room)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	a.enter(room, false)
	settle(tt)
	if a.room != room || len(src.reads) != 0 {
		t.Fatalf("sync after join acknowledged history: room=%q reads=%v", a.room, src.reads)
	}
}

func TestBackRestoresChatsTabFromCommunityTarget(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavTabs
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	a.openMessage("!crit", "$historical-target", time.Time{})
	settle(tt)
	if a.room != "!crit" || a.tab != 1 {
		t.Fatal("target did not switch to Communities")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "" || a.tab != 0 || !tt.HasText("Alex Rivera") || len(src.reads) != 0 {
		t.Fatalf("Back missed Chats: room=%q tab=%d reads=%v", a.room, a.tab, src.reads)
	}
}

func TestPhoneSystemBackDoesNotOpenThePreviousRoom(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	clickReadIntent(t, tt, "Alex Rivera")
	clickReadIntent(t, tt, "Back")
	clickReadIntent(t, tt, "Mira")
	before := slices.Clone(src.reads)
	// MyGo first offers Escape to the top overlay, then Back to the router.
	for range 2 {
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		tt.Key(0, ui.KeyBack)
		settle(tt)
		if a.pushed || a.phoneNav.Path() != pathLists || a.room != "!dm-mira" || !slices.Equal(src.reads, before) {
			t.Fatalf("Back did not stay on Chats: room=%q path=%q pushed=%t reads=%v", a.room, a.phoneNav.Path(), a.pushed, src.reads)
		}
	}
}

func TestCompactForwardFromInboxRestoresDetailWithoutReading(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	clickReadIntent(t, tt, "Inbox")
	clickReadIntent(t, tt, "Open matrix from Inbox")
	const room = "!matrix"
	if a.room != room || !a.pushed {
		t.Fatal("fixture did not open the room from Inbox")
	}
	src.reads = nil
	src.MarkUnread(room)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.pushed || a.phoneTab != phoneInboxTab || !tt.HasText("Unread chats and rooms") || len(src.reads) != 0 {
		t.Fatalf("Back did not restore Inbox without reading: reads=%v", src.reads)
	}
	tt.Key(0, ui.KeyForward)
	settle(tt)
	back, shown := tt.Find("Back")
	if !a.pushed || a.phoneNav.Path() != pathRoom || a.view != viewRoom || a.room != room || !shown || back.W <= 0 || len(src.reads) != 0 {
		t.Fatalf("Forward did not restore the room without reading: room=%q view=%v path=%q header Back=%+v reads=%v", a.room, a.view, a.phoneNav.Path(), back, src.reads)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	clickReadIntent(t, tt, "Chats")
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.pushed || a.phoneNav.Path() != pathLists || a.phoneTab != 0 || len(src.reads) != 0 {
		t.Fatalf("changing tabs let Forward resurrect an unrelated room: room=%q path=%q tab=%d reads=%v", a.room, a.phoneNav.Path(), a.phoneTab, src.reads)
	}
}

func TestWidePhoneOSBackAndForwardRestoreTheOriginatingTab(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavTabs
	tt := ui.NewTester(a.View, 900, 800)
	settle(tt)
	if a.narrow || a.phoneNav != nil || a.room != "" {
		t.Fatal("fixture must start at the wide Chats list without a router")
	}
	a.openMessage("!crit", "$historical-target", time.Time{})
	settle(tt)
	if a.room != "!crit" || a.tab != 1 {
		t.Fatal("target did not switch to Communities")
	}
	tt.Key(0, ui.KeyEscape)
	if a.room != "!crit" {
		t.Fatal("Escape alone navigated Back")
	}
	for range 2 {
		tt.Key(0, ui.KeyBack)
		settle(tt)
		if a.room != "" || a.tab != 0 || !tt.HasText("Alex Rivera") || len(src.reads) != 0 {
			t.Fatalf("Back missed Chats: room=%q tab=%d reads=%v", a.room, a.tab, src.reads)
		}
	}
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.room != "!crit" || a.tab != 1 || len(src.reads) != 0 {
		t.Fatalf("Forward did not restore Communities passively: room=%q tab=%d reads=%v", a.room, a.tab, src.reads)
	}
}

func TestJumpToLatestInterruptedInTheInputPass(t *testing.T) {
	for _, action := range []string{"switcher", "help", "native Back", "room disappears"} {
		t.Run(action, func(t *testing.T) {
			native := action == "native Back"
			defer kit.SetPhoneOS(kit.SetPhoneOS(native))
			width := 1200
			if native {
				width = 390
			}
			base := mock.New(time.Now())
			room, events := longTimeline(New(base, nil), 90)
			src := &latestIntentSource{startupRooms: &startupRooms{inboxReadSource{Source: base}, true}, events: events}
			a := New(src, nil)
			a.openRoom(room.ID, openRoomPassively)
			ls := a.listState(room.ID)
			var interrupt func()
			tt := ui.NewTester(func(c *ui.Context) {
				a.View(c)
				if interrupt != nil && a.unreadLatest.tail != "" && !ls.AtEnd() {
					f := interrupt
					interrupt = nil
					f() // queue the input while MyGo is still building the scroll
				}
			}, width, 800)
			settle(tt)
			ls.ScrollTo(0, ui.Start)
			settle(tt)
			if ls.AtEnd() {
				t.Fatal("fixture did not scroll away from latest")
			}
			interrupt = func() {
				switch action {
				case "switcher":
					k := a.workflowKey(switcherShortcut)
					tt.Key(k.mods, k.key)
				case "help":
					k := a.workflowKey(workflowHelpShortcut)
					tt.Key(k.mods, k.key)
				case "native Back":
					tt.Key(0, ui.KeyBack)
				case "room disappears":
					src.ready = false
					base.MarkUnread(room.ID) // publish the disappearance through OnChange
				}
			}
			label := "Jump to latest"
			if native {
				for _, text := range tt.Texts() {
					if strings.HasPrefix(text, "Jump to latest message") {
						label = text
						break
					}
				}
			}
			clickReadIntent(t, tt, label)
			if interrupt != nil || action == "switcher" && !a.switcher.Open || action == "help" && !a.keyboardHelp || native && a.pushed ||
				action == "room disappears" && !tt.HasText("Select a chat") {
				t.Fatalf("fixture did not interrupt the jump: %s", action)
			}
			if len(src.receipts) != 0 {
				t.Fatalf("interrupted jump sent a receipt: %v", src.receipts)
			}
			switch action {
			case "switcher", "help":
				tt.Key(0, ui.KeyEscape)
			case "native Back":
				tt.Key(0, ui.KeyForward)
			case "room disappears":
				src.ready = true
				base.MarkUnread(room.ID)
			}
			settle(tt)
			if len(src.receipts) != 0 || a.unreadLatest.room != "" {
				t.Fatalf("restoration replayed the canceled receipt: %v", src.receipts)
			}
		})
	}
}

type latestIntentSource struct {
	*startupRooms
	events   []model.Event
	receipts [][2]string
}

func (s *latestIntentSource) Timeline(string) []model.Event {
	if s.ready {
		return s.events
	}
	return nil
}

func (s *latestIntentSource) MarkReadIfLatest(room, event string) {
	s.receipts = append(s.receipts, [2]string{room, event})
}

func TestExplicitPhoneSelectionReadsOnlyAfterTailEntersViewport(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	const width = 390
	base := mock.New(time.Now())
	a := New(base, nil)
	room, events := longTimeline(a, 90)
	tail := events[len(events)-1].Body
	base.MarkUnread(room.ID)
	var tt *ui.Tester
	reads := 0
	a.src = unreadHandoffSource{timeline: timeline{base, events}, onRead: func(id string) {
		reads++
		box, ok := tt.Find(tail)
		if id != room.ID || !ok || box.X >= width || box.W <= 0 || box.H <= 0 {
			t.Errorf("read before the compact tail entered the viewport: box=%+v found=%t", box, ok)
		}
	}}
	tt = ui.NewTester(a.View, width, 800)
	settle(tt)
	clickReadIntent(t, tt, room.Name)
	if reads != 1 || !tt.HasText(tail) {
		t.Fatalf("explicit selection did not show and acknowledge latest once: reads=%d", reads)
	}
	snap(t, "explicit-latest-compact", tt)
}

func TestQueuedLatestReadLosesToNewerTargetedVisit(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	var queued []func()
	a.runUI = func(f func()) { queued = append(queued, f) }
	a.afterInput = a.runUI
	ls := a.listState(src.room.ID)
	ls.ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if len(queued) != 1 || len(src.reads) != 0 || !tt.HasText(src.events[89].Body) {
		t.Fatalf("expected a visible latest position and one unsent receipt: callbacks=%d reads=%v", len(queued), src.reads)
	}
	old := queued[0]
	target := src.events[25]
	a.OpenFromNotification(issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID}))
	old()
	settle(tt)
	if len(queued) != 2 || len(src.reads) != 0 {
		t.Fatalf("new banner didn't cancel the old receipt: callbacks=%d reads=%v", len(queued), src.reads)
	}
	queued[1]()
	settle(tt)
	if !tt.HasText(target.Body) || len(src.reads) != 0 {
		t.Fatalf("could not visit older message without reading: %v", src.reads)
	}
}

func TestQueuedLatestReadCannotReplayAfterRoomLeavesAndRejoins(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	var queued []func()
	a.afterInput = func(f func()) { queued = append(queued, f) }
	a.listState(src.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if len(queued) != 1 || len(src.reads) != 0 {
		t.Fatalf("expected one unsent receipt: callbacks=%d reads=%v", len(queued), src.reads)
	}
	// Deliver both source changes before a frame or the queued receipt.
	// Only the OnChange observer can see that the room disappeared.
	for _, joined := range []bool{false, true} {
		src.ready = joined
		src.Source.MarkUnread("!dm-alex") // publishes a source change
	}
	queued[0]()
	settle(tt)
	if len(src.reads) != 0 || len(queued) != 1 {
		t.Fatalf("receipt survived the room's disappearance: reads=%v", src.reads)
	}
}
