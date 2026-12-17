package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func TestMessageUnreadFromContextMenuPersists(t *testing.T) {
	for _, tc := range []struct {
		name string
		w    int
	}{{"desktop", 1200}, {"compact", 390}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if tc.w == 390 {
				defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			}
			a, _, room := actApp(t)
			path := filepath.Join(t.TempDir(), "account", "ui.json")
			a.SetStatePath(path)
			tt := ui.NewTester(a.View, tc.w, 844)
			settle(tt)
			msg, ok := tt.Find("message number 28")
			if !ok {
				t.Fatal("target message is not visible")
			}
			x, y := msg.X+msg.W/2, msg.Y+msg.H/2
			if tc.w == 390 {
				tt.FingerDown(x, y)
				tt.Advance(time.Second)
				tt.Frame()
				tt.FingerUp(x, y)
			} else {
				tt.RightClickAt(x, y)
			}
			settle(tt)
			if tc.w == 390 {
				if err := tt.Click("Mark unread from here"); err != nil {
					t.Fatalf("%v (menu %v, open %v, texts %v)", err, tt.Menu(), a.msgPop.Open, tt.Texts())
				}
			} else if err := tt.ChooseMenuItem("Mark unread from here"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			checkDivider := func(tt *ui.Tester) {
				t.Helper()
				line, ok := tt.Find("Marked unread on this device")
				msg, found := tt.Find("message number 28")
				if !ok || !found || line.Y >= msg.Y {
					t.Fatalf("expected a divider before the chosen message: divider %+v, message %+v", line, msg)
				}
			}
			settleUnreadSave(a, tt)
			checkDivider(tt)
			a.SaveState() // separately persist the restored room, not the marker
			snap(t, "private-unread-"+tc.name, tt)
			other, _, _ := actApp(t)
			other.SetStatePath(filepath.Join(filepath.Dir(filepath.Dir(path)), "other-account", "ui.json"))
			if other.hasMessageUnread(room.ID) {
				t.Fatal("another account inherited the marker")
			}
			fresh, _, _ := actApp(t)
			fresh.SetStatePath(path)
			tt = ui.NewTester(fresh.View, tc.w, 844)
			settle(tt)
			checkDivider(tt)
			if tc.w == 390 {
				if err := tt.Click("Back"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				inbox := ""
				for _, node := range tt.AccessAll() {
					if node.Role == ui.RoleButton && !node.Offscreen &&
						(node.Name == "Inbox" || strings.HasPrefix(node.Name, "Inbox, ")) {
						inbox = node.Name
						break
					}
				}
				if inbox == "" {
					t.Fatal("compact Inbox tab was not reachable")
				}
				if err := tt.Click(inbox); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if err := tt.Click((unreadInboxLine{room: room, marker: true}).label()); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				checkDivider(tt)
			}
			if err := tt.Click("Clear unread marker"); err != nil {
				t.Fatal(err)
			}
			settleUnreadSave(fresh, tt)
			if tt.HasText("Marked unread on this device") {
				t.Fatal("clear left the divider visible")
			}

			reopened, _, _ := actApp(t)
			reopened.SetStatePath(path)
			tt = ui.NewTester(reopened.View, tc.w, 844)
			settle(tt)
			if tt.HasText("Marked unread on this device") {
				t.Fatalf("clear did not persist for %s", room.ID)
			}
		})
	}
}
