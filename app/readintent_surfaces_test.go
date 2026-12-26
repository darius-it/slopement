package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"slopement/kit"
	"slopement/model"
	"slopement/platform"
)

func queueReadIntentMenu(t *testing.T, a *App, menu, label string, post func(func())) {
	t.Helper()
	for _, group := range platform.MenuBar(a.Actions(), post).Items() {
		if group.Label == menu {
			for _, item := range group.Submenu {
				if item.Label == label && item.Click != nil {
					item.Click(item, nil)
					return
				}
			}
		}
	}
	t.Fatalf("missing %s > %s", menu, label)
}

func TestRoomMenuCoverArbitratesQueuedLatestRead(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	for _, tc := range []struct {
		menu, title, snapshot string
		width                 int
		covers                bool
	}{
		{"Leave Room…", "Leave Opaque notification room?", "read70-leave", 1280, true},
		{"Room Settings…", "Room info", "read70-room-settings", 760, true},
		{"Room Settings…", "Room info", "", 1280, false},
	} {
		name := tc.menu
		if !tc.covers {
			name += " docked"
		}
		t.Run(name, func(t *testing.T) {
			src := notificationFixture()
			a := New(src, nil)
			room, tail := src.room.ID, src.events[89].Body
			a.openInboxRoom(room, openRoomPassively)
			var posted []func()
			post := func(f func()) { posted = append(posted, f) }
			a.afterInput = post
			var menuQueued bool
			tt := ui.NewTester(func(c *ui.Context) {
				a.View(c)
				if !menuQueued && a.unreadLatest.tail != "" && !a.listState(room).AtEnd() {
					menuQueued = true
					queueReadIntentMenu(t, a, "Room", tc.menu, post)
				}
			}, tc.width, 800)
			settle(tt)
			a.listState(room).ScrollTo(0, ui.Start)
			settle(tt)
			clickReadIntent(t, tt, "Jump to latest")
			if !menuQueued || len(posted) != 2 || len(src.reads) != 0 || !tt.HasText(tail) {
				t.Fatalf("fixture did not queue the menu then the visible latest: callbacks=%d reads=%v", len(posted), src.reads)
			}
			posted[0]()
			if a.modals.Built() || (tc.menu == "Leave Room…" && !a.leave.Open) || (tc.menu != "Leave Room…" && a.panel != panelInfo) {
				t.Fatal("menu action did not request the surface before the receipt")
			}
			posted[1]()
			settle(tt)
			if !tt.HasText(tc.title) || a.modals.Built() != tc.covers {
				t.Fatalf("wanted %q with covering surface=%t, got built=%t", tc.title, tc.covers, a.modals.Built())
			}
			if !tc.covers {
				if !slices.Equal(src.reads, []string{room}) {
					t.Fatalf("a docked panel blocked a valid latest read: %v", src.reads)
				}
				return
			}
			snap(t, tc.snapshot, tt)
			before := len(src.reads)
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if a.modals.Built() || a.room != room {
				t.Fatal("Escape did not dismiss only the covering surface")
			}
			if before != 0 || len(src.reads) != 0 {
				t.Fatalf("the newer covering action leaked a latest read: before dismissal=%d reads=%v", before, src.reads)
			}
			a.listState(room).ScrollTo(0, ui.Start)
			settle(tt)
			clickReadIntent(t, tt, "Jump to latest")
			if len(posted) != 3 || !tt.HasText(tail) {
				t.Fatal("fresh explicit latest did not queue with the tail visible")
			}
			posted[2]()
			if !slices.Equal(src.reads, []string{room}) {
				t.Fatalf("fresh explicit latest did not acknowledge once: %v", src.reads)
			}
		})
	}
}

func TestLeaveRoomMenuArbitratesQueuedBannerVisit(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	src := notificationFixture()
	a := New(src, nil)
	const origin = "!dm-alex"
	a.openInboxRoom(origin, openRoomPassively)
	var posted []func()
	post := func(f func()) { posted = append(posted, f) }
	a.runUI = post
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	target := src.events[25]
	banner := issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID})
	a.OpenFromNotification(banner)
	queueReadIntentMenu(t, a, "Room", "Leave Room…", post)
	settle(tt)
	if len(posted) != 2 || a.leave.Open || a.room != origin {
		t.Fatal("fixture did not queue the menu before the banner completion")
	}
	posted[0]()
	if !a.leave.Open || a.leaving != origin || a.modals.Built() {
		t.Fatal("Leave did not open its confirmation before the next build")
	}
	posted[1]()
	settle(tt)
	if !tt.HasText("Leave Alex Rivera?") || a.room != origin {
		t.Fatalf("the stale banner displaced %s under its confirmation: %q", origin, a.room)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.leave.Open || a.room != origin || len(src.reads) != 0 {
		t.Fatal("dismissing Leave replayed the old banner or acknowledged the room")
	}
	a.OpenFromNotification(banner)
	settle(tt)
	if len(posted) != 3 {
		t.Fatal("fresh banner click did not queue a visit")
	}
	posted[2]()
	settle(tt)
	if a.room != src.room.ID || !tt.HasText(target.Body) || len(src.reads) != 0 {
		t.Fatalf("fresh banner did not open its exact target passively: room=%q reads=%v", a.room, src.reads)
	}
}

func TestDeferredPinsCoverArbitratesQueuedLatestRead(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	var pending func()
	var dispatchedBeforeMount bool
	a.afterInput = func(f func()) { pending = f }
	tt := ui.NewTester(func(c *ui.Context) {
		if a.panel == panelPins && pending != nil {
			dispatchedBeforeMount = !a.modals.Built()
			f := pending
			pending = nil
			f()
		}
		a.View(c)
	}, 760, 780)
	settle(tt)
	a.listState(src.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if a.narrow || pending == nil || len(src.reads) != 0 || !tt.HasText(src.events[89].Body) {
		t.Fatal("fixture did not hold the latest receipt with the tail visible")
	}
	k := a.workflowKey(pinsShortcut)
	tt.Key(k.mods, k.key)
	settle(tt)
	if _, found := tt.AccessByRole(ui.RoleDialog, ""); !found || !dispatchedBeforeMount || !tt.HasText("Pinned messages") {
		t.Fatal("fixture did not interleave the real Pins shortcut before the dialog build")
	}
	snap(t, "read70-pins", tt)
	if len(src.reads) != 0 {
		t.Fatalf("queued latest receipt committed under the newer Pins dialog: %v", src.reads)
	}
}

func TestSidebarRedockArbitratesQueuedLatestRead(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	src := notificationFixture()
	a := New(src, nil)
	a.nav, a.sidebar = kit.NavRail, false
	a.openInboxRoom(src.room.ID, openRoomPassively)
	a.panel = panelInfo
	var pending func()
	a.afterInput = func(f func()) { pending = f }
	tt := ui.NewTester(a.View, 900, 800)
	settle(tt)
	a.listState(src.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if a.modals.Built() || !tt.HasText("Room info") || !tt.HasText(src.events[89].Body) || pending == nil || len(src.reads) != 0 {
		t.Fatal("fixture did not queue the receipt with a docked panel and the tail visible")
	}
	var menu func()
	queueReadIntentMenu(t, a, "View", "Toggle Sidebar", func(f func()) { menu = f })
	menu()
	if !a.sidebar || a.modals.Built() {
		t.Fatal("native sidebar action did not take effect before the new build")
	}
	pending()
	settle(tt)
	if !a.modals.Built() || !tt.HasText("Room info") {
		t.Fatal("the sidebar did not turn the docked panel into a dialog")
	}
	if len(src.reads) != 0 {
		t.Fatalf("queued latest receipt committed after the panel became a dialog: %v", src.reads)
	}
}

func TestRailSpaceChoiceArbitratesQueuedLatestRead(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(false))
	src := notificationFixture()
	a := New(src, nil)
	a.nav = kit.NavRail
	room := src.room.ID
	a.openRoom(room, openRoomPassively)
	var pending func()
	var interleaved bool
	a.afterInput = func(f func()) { pending = f }
	tt := ui.NewTester(func(c *ui.Context) {
		a.View(c)
		if a.community == "!design" && a.scope != a.community && pending != nil {
			interleaved = a.room == room
			f := pending
			pending = nil
			f()
		}
	}, 1280, 800)
	settle(tt)
	a.listState(room).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if pending == nil || !tt.HasText(src.events[89].Body) || len(src.reads) != 0 {
		t.Fatal("fixture did not queue a receipt with the tail visible")
	}
	clickReadIntent(t, tt, "Design Collective")
	if !interleaved || a.room != "" || !tt.HasText("Select a room in Design Collective") {
		t.Fatal("fixture did not dispatch after a real rail choice but before scope reconciliation")
	}
	if len(src.reads) != 0 {
		t.Fatalf("queued latest receipt survived the passive space switch: %v", src.reads)
	}
}
