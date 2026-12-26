package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

type inboxReadSource struct {
	*mock.Source
	reads []string
}

func (s *inboxReadSource) MarkRead(id string) {
	s.reads = append(s.reads, id)
	s.Source.MarkRead(id)
}

func TestUnreadInboxPopupDismissal(t *testing.T) {
	for _, dismiss := range []string{"Escape", "backdrop", "shortcut", "close button", "resize"} {
		t.Run(dismiss, func(t *testing.T) {
			src := &inboxReadSource{Source: mock.New(time.Now())}
			a := New(src, nil)
			a.open("!dm-alex")
			tt := ui.NewTester(a.View, 1100, 780)
			settle(tt)
			place, pushed, tab, stops := a.here(), a.pushed, a.phoneTab, len(a.trail.stops)
			var composer string
			for _, field := range tt.AccessAll() {
				if field.Role == ui.RoleTextField && field.Focused {
					composer = field.Name
					break
				}
			}
			if composer == "" {
				t.Fatal("test did not start with the composer focused")
			}
			src.reads = nil
			tt.Key(ui.Cmd, ui.KeyI)
			settle(tt)
			if _, ok := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); !ok {
				t.Fatal("Inbox shortcut did not open a dialog")
			}
			if a.switcher.Open || a.here() != place || a.pushed != pushed || a.phoneTab != tab {
				t.Fatal("Inbox disturbed the selected room or opened the switcher")
			}
			switch dismiss {
			case "Escape":
				tt.Key(0, ui.KeyEscape)
			case "backdrop":
				tt.ClickAt(20, 20)
			case "shortcut":
				tt.Key(ui.Cmd, ui.KeyI)
			case "close button":
				if err := tt.Click("Close unread inbox"); err != nil {
					t.Fatal(err)
				}
			case "resize":
				tt.SetSize(390, 780)
			}
			settle(tt)
			if tt.HasText("Unread chats and rooms") || a.here() != place || a.pushed != pushed || a.phoneTab != tab || len(a.trail.stops) != stops || len(src.reads) > 0 {
				t.Fatalf("dismissing Inbox changed navigation or marked a room read: %v, reads %v", a.here(), src.reads)
			}
			if dismiss != "resize" {
				field, ok := tt.AccessByRole(ui.RoleTextField, composer)
				if !ok || !field.Focused {
					t.Fatalf("dismissing Inbox did not restore composer focus: %t %+v", ok, field)
				}
			}
		})
	}
}

func TestUnreadInboxPopupKeyboardOpensRoom(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav, a.community = kit.NavTabs, "!design"
	a.open("!crit")
	before := a.here()
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); !ok {
		t.Fatal("Inbox shortcut did not open a dialog")
	}
	tt.Key(0, ui.KeyDown)
	settle(tt)
	firstLine := a.unreadInboxLines()[1]
	if a.unreadInboxLines()[0].title == "" || firstLine.room.ID == "" {
		t.Fatal("fixture did not start with a community header followed by a room")
	}
	first, ok := tt.AccessByRole(ui.RoleListItem, inboxRoomLabel(firstLine.room))
	if !ok || !first.Selected || !first.Focused {
		t.Fatal("Arrow Down did not select the first room past the community heading")
	}
	tt.Key(0, ui.KeyEnd)
	settle(tt)
	var id string
	for _, line := range a.unreadInboxLines() {
		if entry, ok := tt.AccessByRole(ui.RoleListItem, "Open "+line.room.Name+" from Inbox"); ok && entry.Selected {
			id = line.room.ID
			break
		}
	}
	if id == "" {
		t.Fatal("no unread result selected by the keyboard")
	}
	if a.room != before.room || !tt.HasText("Other unread rooms") {
		t.Fatal("moving through a grouped Inbox navigated before Enter or lost a section")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	r, _ := src.Room(id)
	if a.room != id || r.Unread != 0 || r.Mentions != 0 || tt.HasText("Unread chats and rooms") {
		t.Fatalf("Enter did not open and mark %q read: current %q, counts %d/%d", id, a.room, r.Unread, r.Mentions)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.here() != before || tt.HasText("Unread chats and rooms") {
		t.Fatal("Back did not return directly to the previous room")
	}
}

func TestUnreadInboxPopupDoesNotReadOnDismissal(t *testing.T) {
	src := &inboxReadSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	src.reads = nil
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	settle(tt)
	src.MarkUnread(a.room)
	settle(tt)
	if len(src.reads) > 0 {
		t.Fatalf("covered room was marked read: %v", src.reads)
	}
	if a.noticeConversationShown(model.Notice{Room: a.room}) {
		t.Fatal("covered room was treated as shown")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if r, _ := src.Room(a.room); len(src.reads) != 0 || r.Unread == 0 || !tt.HasText("Message Alex Rivera") {
		t.Fatalf("dismissing Inbox did not keep the visible chat unread: unread %d, reads %v", r.Unread, src.reads)
	}
}

func TestUnreadInboxAcrossLayouts(t *testing.T) {
	for _, rig := range []struct {
		name string
		nav  kit.NavLayout
		w    int
	}{
		{"rail", kit.NavRail, 1100},
		{"tabs", kit.NavTabs, 1100},
		{"one-inbox", kit.NavInbox, 1100},
		{"compact", kit.NavRail, 390},
	} {
		t.Run(rig.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			src := mock.New(time.Now())
			src.Mute("!crit", time.Time{})
			a := New(src, nil)
			a.nav, a.pushed = rig.nav, false
			tt := ui.NewTester(a.View, rig.w, 780)
			settle(tt)
			start := a.here()
			clickInbox := func() {
				t.Helper()
				for _, item := range tt.AccessAll() {
					if item.Role == ui.RoleButton && (item.Name == "Open unread inbox" || strings.HasPrefix(item.Name, "Inbox, ")) {
						if rig.w > 390 && item.KeyShortcuts == "" {
							t.Fatal("desktop trigger did not expose the shortcut")
						}
						if err := tt.Click(item.Name); err != nil {
							t.Fatal(err)
						}
						settle(tt)
						return
					}
				}
				t.Fatal("no Inbox entry point")
			}
			clickInbox()
			if _, popup := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); popup != (rig.w > 390) {
				t.Fatal("Inbox is not using the expected desktop/compact presentation")
			}
			if !tt.HasText("Unread chats and rooms") || !tt.HasText("Open matrix from Inbox") || !tt.HasText("Open Family 🏡 from Inbox") {
				t.Fatal("Inbox did not show unread DMs/groups and rooms from other spaces")
			}
			if tt.HasText("Open design-crit from Inbox") || tt.HasText("Open Lisbon trip from Inbox") {
				t.Fatal("a muted or read room appeared in Inbox")
			}
			snap(t, "unread-inbox-"+rig.name, tt)
			if err := tt.Click("Open matrix from Inbox"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.room != "!matrix" || a.view != viewRoom {
				t.Fatal("Inbox did not open the selected room")
			}
			if rig.w == 390 {
				if err := tt.Click("Back"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
			} else {
				tt.Key(0, ui.KeyBack)
				settle(tt)
				if a.here() != start || tt.HasText("Unread chats and rooms") {
					t.Fatal("Back did not skip the popup and return to the previous room")
				}
				clickInbox()
			}
			if !tt.HasText("Unread chats and rooms") || tt.HasText("Open matrix from Inbox") {
				t.Fatal("the read room stayed in Inbox or the Inbox was lost")
			}
		})
	}
}

func TestUnreadInboxCompactTabAndSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(mock.New(time.Now()), nil)
	a.nav, a.pushed = kit.NavRail, false
	tt := ui.NewTester(a.View, 390, 780)
	settle(tt)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	settle(tt)
	if tt.HasText("Unread chats and rooms") {
		t.Fatal("desktop shortcut took over compact navigation")
	}
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleButton && strings.HasPrefix(item.Name, "Inbox, ") {
			if err := tt.Click(item.Name); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	settle(tt)
	if !tt.HasText("Unread chats and rooms") {
		t.Fatal("compact Inbox tab did not open")
	}
	if err := tt.Click("Open matrix from Inbox"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Unread chats and rooms") || tt.HasText("Open matrix from Inbox") {
		t.Fatal("Back did not return to the compact Inbox with updated unread counts")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.view != viewSettings || !tt.HasText("Appearance") {
		t.Fatal("Settings is not accessible from the compact Inbox tab")
	}
}
