package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
)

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
			clickInbox := func() {
				t.Helper()
				for _, item := range tt.AccessAll() {
					if item.Role == ui.RoleButton && (item.Name == "Open unread inbox" || strings.HasPrefix(item.Name, "Inbox, ")) {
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
			}
			if !tt.HasText("Unread chats and rooms") || tt.HasText("Open matrix from Inbox") {
				t.Fatal("the read room stayed in Inbox or the Inbox was lost")
			}
		})
	}
}

func TestUnreadInboxKeepsItsPlaceOnResize(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(mock.New(time.Now()), nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleButton && strings.HasPrefix(item.Name, "Inbox, ") {
			if err := tt.Click(item.Name); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	settle(tt)
	tt.SetSize(390, 780)
	settle(tt)
	if !tt.HasText("Unread chats and rooms") {
		t.Fatal("Inbox disappeared at phone width")
	}
	if err := tt.Click("Open matrix from Inbox"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.SetSize(1100, 780)
	settle(tt)
	if !tt.HasText("Unread chats and rooms") {
		t.Fatal("returning from a compact chat lost Inbox at desktop width")
	}
}
