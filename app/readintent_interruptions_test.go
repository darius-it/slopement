package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestDeferredInboxCancelsLatestRead(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	var pending func()
	var inboxTookInput, dispatchedBeforeInboxBuild bool
	a.afterInput = func(f func()) { pending = f }
	tt := ui.NewTester(func(c *ui.Context) {
		if a.unreadPopup.open && pending != nil {
			// Window.Update can drain after the registered shortcut has run
			// but before its requested redraw builds Inbox's dialog.
			inboxTookInput = true
			dispatchedBeforeInboxBuild = !a.modals.Built()
			f := pending
			pending = nil
			f()
		}
		a.View(c)
	}, 1280, 800)
	settle(tt)
	a.listState(src.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if pending == nil || len(src.reads) != 0 || !tt.HasText(src.events[89].Body) {
		t.Fatalf("fixture did not hold latest receipt with tail visible: queued=%t reads=%v", pending != nil, src.reads)
	}
	keys := a.workflowKey(inboxShortcut)
	tt.Key(keys.mods, keys.key)
	settle(tt)
	if !inboxTookInput || !dispatchedBeforeInboxBuild || !tt.HasText("Unread chats and rooms") {
		t.Fatalf("fixture did not interleave the real Inbox shortcut: took=%t prebuild=%t", inboxTookInput, dispatchedBeforeInboxBuild)
	}
	if len(src.reads) != 0 {
		t.Fatalf("latest read committed under the newly opened Inbox: %v", src.reads)
	}
}

func TestNewRoomDialogCancelsLatestRead(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	a.openInboxRoom(src.room.ID, openRoomPassively)
	var pending func()
	a.afterInput = func(f func()) { pending = f }
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	a.listState(src.room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	clickReadIntent(t, tt, "Jump to latest")
	if pending == nil || len(src.reads) != 0 || !tt.HasText(src.events[89].Body) {
		t.Fatal("fixture did not hold latest receipt with tail visible")
	}
	// MenuBar dispatches an app action through Window.Update; the native
	// event loop can run another posted callback before the next render.
	a.Actions().NewRoom()
	if !a.rd.Sheet.Open || a.modals.Built() {
		t.Fatal("fixture did not open the New Room dialog before its build")
	}
	pending()
	settle(tt)
	if !a.rd.Sheet.Open {
		t.Fatal("New Room dialog did not stay open")
	}
	if len(src.reads) != 0 {
		t.Fatalf("latest read committed beneath the newer native-menu action: %v", src.reads)
	}
}

func TestNewRoomDialogCancelsNotificationVisit(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	var pending func()
	a.runUI = func(f func()) { pending = f }
	target := src.events[25]
	a.OpenFromNotification(issueNotification(src, model.Notice{Room: src.room.ID, Event: target.ID}))
	settle(tt)
	if pending == nil || a.room != "" {
		t.Fatal("fixture did not hold the real banner visit at its UI callback")
	}
	a.Actions().NewRoom()
	if !a.rd.Sheet.Open || a.modals.Built() {
		t.Fatal("fixture did not open the New Room dialog before its build")
	}
	pending()
	settle(tt)
	if !a.rd.Sheet.Open || a.room != "" || len(src.reads) != 0 {
		t.Fatalf("stale banner overtook the newer dialog: room=%q dialog=%t reads=%v", a.room, a.rd.Sheet.Open, src.reads)
	}
}

func TestCompactForwardDoesNotRestoreAfterTabRoundTrip(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	clickReadIntent(t, tt, "Inbox")
	clickReadIntent(t, tt, "Open matrix from Inbox")
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.pushed || a.room != "!matrix" || !tt.HasText("Unread chats and rooms") {
		t.Fatal("fixture did not back up to Inbox")
	}
	clickReadIntent(t, tt, "Chats")
	clickReadIntent(t, tt, "Inbox")
	before := len(src.reads)
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.pushed || a.phoneNav.Path() != pathLists || !tt.HasText("Unread chats and rooms") || len(src.reads) != before {
		t.Fatalf("Forward reopened the room after new tab choices: room=%q route=%q reads=%v", a.room, a.phoneNav.Path(), src.reads)
	}
}

func TestWidePhoneBackFromHistory(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	src := notificationFixture()
	a := New(src, nil)
	tt := ui.NewTester(a.View, 900, 800)
	settle(tt)
	old := src.events[25]
	a.openMessage(src.room.ID, old.ID, old.Time)
	settle(tt)
	if a.narrow || !a.canGoBack() || a.listState(src.room.ID).AtEnd() || !tt.HasText(old.Body) {
		t.Fatal("fixture did not land at a historical message in wide PhoneOS")
	}
	// The Android host attempts Escape first and returns immediately if
	// claimed. The timeline must not claim it just to jump to latest.
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.listState(src.room.ID).AtEnd() || !tt.HasText(old.Body) {
		t.Fatalf("Escape was taken by Jump to latest at a historical position: reads=%v", src.reads)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "" || len(src.reads) != 0 {
		t.Fatalf("Back did not restore unselected Chats: room=%q reads=%v", a.room, src.reads)
	}
}

func TestLatestReadRequiresTimelineViewport(t *testing.T) {
	src := notificationFixture()
	a := New(src, nil)
	room := src.room.ID
	a.openInboxRoom(room, openRoomPassively)
	a.draft(room).Text = "A very long draft to keep the composer occupied."
	var tt *ui.Tester
	var receipts int
	a.src = unreadHandoffSource{timeline: timeline{src, src.events}, onRead: func(string) {
		receipts++
		box, ok := tt.Find(src.events[89].Body)
		if !ok || box.W <= 0 || box.H <= 0 {
			t.Errorf("read while the latest row was clipped: %+v found=%t", box, ok)
		}
	}}
	const height = 220
	tt = ui.NewTester(a.View, 900, height)
	settle(tt)
	a.inCall = room
	a.callSess = &callSession{room: room, status: "Joining…"}
	a.callHeight = 400
	a.find.Open, a.find.Room = true, room
	a.messageUnread = map[string]unreadBookmark{room: {Event: src.events[25].ID, Time: src.events[25].Time}}
	settle(tt)
	// Explicitly select the same chat using its real list row.
	clickReadIntent(t, tt, src.room.Name)
	if receipts != 0 {
		t.Fatalf("explicit selection sent %d receipts with the timeline squeezed out", receipts)
	}
}
