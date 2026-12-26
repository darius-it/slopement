package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/model/mock"
)

func TestMessageUnreadMarkerAndLiveInboxRoutes(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		base := mock.New(time.Now())
		a := New(base, nil)
		room, tl := longTimeline(a, 90)
		src := &messageUnreadSource{pagedSource: &pagedSource{Source: base, all: tl, held: 30}}
		a.src = src
		a.open("!matrix")
		a.messageUnread = map[string]unreadBookmark{room.ID: {Event: tl[25].ID, Time: tl[25].Time}}
		base.MarkUnread(room.ID)
		tt := ui.NewTester(a.View, 1200, 800)
		settle(tt)
		tt.Key(ui.Cmd, ui.KeyI)
		settle(tt)
		live, _ := base.Room(room.ID)
		src.reads = nil
		if !tt.HasText(live.Preview) {
			t.Fatalf("Inbox lost live preview %q", live.Preview)
		}
		label := "Jump to unread marker in " + live.Name
		if keyboard {
			for range 12 {
				tt.Key(0, ui.KeyDown)
				if n, ok := tt.AccessByRole(ui.RoleListItem, label); ok && n.Selected {
					break
				}
			}
			if n, ok := tt.AccessByRole(ui.RoleListItem, label); !ok || !n.Selected {
				t.Fatal("marker not selectable with keyboard")
			}
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if len(src.reads) != 0 || a.jumpID != tl[25].ID {
			t.Fatalf("marker activated ordinary reading: %v, seek %q", src.reads, a.jumpID)
		}
		tt.Key(ui.Cmd, ui.KeyI)
		settle(tt)
		if keyboard {
			for range 12 {
				tt.Key(0, ui.KeyDown)
				if n, ok := tt.AccessByRole(ui.RoleListItem, inboxRoomLabel(live)); ok && n.Selected {
					break
				}
			}
			if n, ok := tt.AccessByRole(ui.RoleListItem, inboxRoomLabel(live)); !ok || !n.Selected {
				t.Fatal("live unread not selectable with keyboard")
			}
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click(inboxRoomLabel(live)); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if len(src.reads) != 1 || src.reads[0] != room.ID || a.jumpID != "" || !a.hasMessageUnread(room.ID) {
			t.Fatalf("ordinary route did not remain independent (keyboard %t): reads %v, seek %q", keyboard, src.reads, a.jumpID)
		}
	}
}

func TestMessageUnreadSeekCancelsWhenPeopleOpens(t *testing.T) {
	base := mock.New(time.Now())
	a := New(base, nil)
	room, tl := longTimeline(a, 90)
	src := &pagedSource{Source: base, all: tl, held: 30}
	a.src = src
	a.open(room.ID)
	a.messageUnread = map[string]unreadBookmark{room.ID: {Event: tl[25].ID, Time: tl[25].Time}}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	if err := tt.Click("Jump to unread marker"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.jumpID == "" || src.asks != 1 {
		t.Fatal("seek was not held in history")
	}
	if err := tt.Click("People"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.view != viewPeople || a.jumpID != "" {
		t.Fatalf("leaving timeline retained seek %q", a.jumpID)
	}
	src.land()
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.jumpID != "" || a.flash == tl[25].ID || !a.hasMessageUnread(room.ID) {
		t.Fatal("returning replayed the seek or lost the bookmark")
	}
}

func settleUnreadSave(a *App, tt *ui.Tester) {
	if w := a.unreadWrite; w != nil {
		<-w.done
	}
	settle(tt)
}

func TestMessageUnreadFailedWriteIsNotPresentedAsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _, room := actApp(t)
	dir := t.TempDir()
	a.SetStatePath(filepath.Join(dir, "ui.json"))
	blocker := filepath.Join(dir, "unread-markers.json")
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	msg, ok := tt.Find("message number 28")
	if !ok {
		t.Fatal("target not visible")
	}
	tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
	if err := tt.ChooseMenuItem("Mark unread from here"); err != nil {
		t.Fatal(err)
	}
	settleUnreadSave(a, tt)
	if a.hasMessageUnread(room.ID) || tt.HasText("Marked unread on this device") {
		t.Fatal("a failed or unacknowledged write was shown as saved")
	}
	if !tt.HasText("Couldn't save the unread marker change. Try again.") {
		t.Fatal("failure was silent")
	}
}

func TestMessageUnreadClearWaitsForAcknowledgementAndCanRetry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _, room := actApp(t)
	path := filepath.Join(t.TempDir(), "ui.json")
	before := map[string]unreadBookmark{room.ID: {Event: "$28"}, "!another": {Event: "$keep"}}
	if err := writeUnreadStore(filepath.Join(filepath.Dir(path), "unread-markers.json"), before); err != nil {
		t.Fatal(err)
	}
	a.SetStatePath(path)
	tt := ui.NewTester(a.View, 1200, 800)
	entered, release := make(chan struct{}), make(chan struct{})
	a.writeUnreadStoreForTest = func(_ string, _ map[string]unreadBookmark) error {
		close(entered)
		<-release
		return errors.New("write refused")
	}
	if err := tt.Click("Clear unread marker"); err != nil {
		t.Fatal(err)
	}
	<-entered
	stillMarked := a.hasMessageUnread(room.ID) && tt.HasText("Marked unread on this device")
	close(release)
	if !stillMarked {
		t.Fatal("unacknowledged clear was presented as saved")
	}
	settleUnreadSave(a, tt)
	if !a.hasMessageUnread(room.ID) || !tt.HasText("Couldn't save the unread marker change. Try again.") {
		t.Fatal("failed clear hid the last saved marker or had no error")
	}
	reopened, _, _ := actApp(t)
	reopened.SetStatePath(path)
	if !reopened.hasMessageUnread(room.ID) {
		t.Fatal("failed clear lost the on-disk marker")
	}
	a.writeUnreadStoreForTest = nil
	if err := tt.Click("Clear unread marker"); err != nil {
		t.Fatal(err)
	}
	settleUnreadSave(a, tt)
	reopened, _, _ = actApp(t)
	reopened.SetStatePath(path)
	if a.hasMessageUnread(room.ID) || reopened.hasMessageUnread(room.ID) || !reopened.hasMessageUnread("!another") {
		t.Fatal("retry did not clear exactly the intended room")
	}
}
