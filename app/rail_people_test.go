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

func TestRailPeopleOpensFromChatsAndCommunities(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		dark bool
	}{
		{"short-light", 720, 300, false},
		{"short-dark", 720, 300, true},
		{"wide-light", 1200, 800, false},
		{"wide-dark", 1200, 800, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The mock includes contacts on matrix.org and four on other servers.
			a := New(mock.New(time.Now()), nil)
			a.nav = kit.NavRail
			tt := ui.NewTesterWith(a.View, tc.w, tc.h, ui.TesterOptions{Dark: tc.dark})
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				settle(tt)
			}
			var chatsButton ui.Rect
			for _, scope := range []struct{ name, community string }{
				{"chats", ""},
				{"community", "!design"},
			} {
				if scope.community != "" {
					click("Design Collective")
				}
				if a.view != viewRoom || a.community != scope.community {
					t.Fatalf("not in %s before testing People", scope.name)
				}
				var people, inbox ui.AccessInfo
				count := 0
				for _, el := range tt.AccessAll() {
					if el.Role != ui.RoleButton {
						continue
					}
					if el.Name == "People" {
						people = el
						count++
					}
					if strings.HasPrefix(el.Name, "Inbox, ") {
						inbox = el
					}
				}
				if count != 1 || !people.Focusable || people.Checked {
					t.Fatalf("%s: want one focusable, inactive People button, got %d: %+v", scope.name, count, people)
				}
				search, ok := tt.AccessByRole(ui.RoleButton, "Search")
				p, i, s := people.Bounds, inbox.Bounds, search.Bounds
				if !ok || s.W < 90 || i.W == 0 || p.W != i.W || p.H != i.H || p.Y != i.Y || s.Y != i.Y ||
					s.X+s.W > i.X || i.X+i.W > p.X {
					t.Fatalf("%s: want usable Search, Inbox, People in one row; bounds: %v, %v, %v", scope.name, s, i, p)
				}
				if scope.community == "" {
					chatsButton = p
				} else if p != chatsButton {
					t.Fatalf("People moved between Chats and a community: %v to %v", chatsButton, p)
				}
				snap(t, "rail-people-"+tc.name+"-"+scope.name, tt)
				wantKeys := "Ctrl+Shift+P"
				if ui.Cmd == ui.Super {
					wantKeys = "⇧⌘P"
				}
				if people.KeyShortcuts == "" || people.Description != "People ("+wantKeys+")" {
					t.Fatalf("%s: missing shortcut or tooltip: %+v", scope.name, people)
				}
				tt.ClickAt(p.X+p.W/2, p.Y+p.H/2)
				settle(tt)
				if a.view != viewPeople || a.community != scope.community {
					t.Fatalf("%s: People did not open in the same sidebar context", scope.name)
				}
				active, ok := tt.AccessByRole(ui.RoleButton, "People")
				if !ok || !active.Checked {
					t.Fatalf("%s: People button does not expose its active state", scope.name)
				}
				start, ok := tt.AccessByRole(ui.RoleButton, "Start a chat")
				if !ok || start.Bounds.W == 0 || start.Bounds.H == 0 {
					t.Fatalf("%s: missing Start a chat action", scope.name)
				}
				snap(t, "rail-people-"+tc.name+"-"+scope.name+"-open", tt)
				click("Show other servers and bridges (4)")
				if !a.peopleAll || !tt.HasText("Only my server") || !tt.HasText("Jun") {
					t.Fatalf("%s: external contacts did not appear", scope.name)
				}
				click("Only my server")
				if a.peopleAll || tt.HasText("Jun") {
					t.Fatalf("%s: external contacts stayed visible", scope.name)
				}
				tt.ClickAt(start.Bounds.X+start.Bounds.W/2, start.Bounds.Y+start.Bounds.H/2)
				settle(tt)
				if !a.inv.Chat || !a.inv.Sheet.Open {
					t.Fatalf("%s: Start a chat did not open the existing dialog", scope.name)
				}
				tt.Key(0, ui.KeyEscape)
				settle(tt)
			}
		})
	}
}

func TestPeopleShortcutFromComposer(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.nav, a.community = kit.NavRail, "!design"
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, "Message #design-crit")
	if !ok || !field.Focused {
		t.Fatal("composer should have focus before trying the People shortcut")
	}
	tt.Type("Keep this draft")
	settle(tt)

	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Start a chat"); !ok || a.view != viewPeople {
		t.Fatal("People shortcut did not open People from the composer")
	}
	if a.room != "!crit" || a.community != "!design" || a.draft(a.room).DraftText() != "Keep this draft" {
		t.Fatal("People shortcut disturbed the current room, community, or draft")
	}
}

func TestPeopleShortcutWaitsBehindInbox(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyI)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); !ok {
		t.Fatal("test did not open a blocking dialog")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); !ok || a.view != viewRoom {
		t.Fatal("People shortcut navigated behind the blocking dialog")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.view != viewRoom {
		t.Fatal("People shortcut replayed after dismissal")
	}
}

type localPeopleSource struct{ model.Source }

func (s localPeopleSource) People() []model.Person {
	return []model.Person{{ID: "@mira:matrix.org", Name: "Mira", Contact: true}}
}

func TestRailPeopleWithSidebarHidden(t *testing.T) {
	a := New(localPeopleSource{mock.New(time.Now())}, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 400)
	// These are the commands behind View → Toggle Sidebar and File → New Message.
	// The tester does not host the OS menu bar.
	a.Actions().ToggleSidebar()
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "People"); a.sidebar || ok {
		t.Fatal("People toolbar button should not be shown with the sidebar hidden")
	}
	a.Actions().NewMessage()
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Start a chat"); a.view != viewPeople || !ok {
		t.Fatal("New Message did not open People with the sidebar hidden")
	}
	if tt.HasText("Show other servers and bridges (0)") || tt.HasText("Only my server") {
		t.Fatal("People exposed a filter without any external contacts")
	}
}
