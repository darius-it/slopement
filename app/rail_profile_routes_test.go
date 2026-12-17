package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestRailSelfDMHeaderOpensUnifiedProfile(t *testing.T) {
	m := mock.New(time.Now())
	a := New(m, nil)
	a.nav, a.sidebar = kit.NavRail, true
	r, ok := m.Room("!dm-alex")
	if !ok {
		t.Fatal("missing mock DM")
	}
	r.Partner, r.Name = m.Me().ID, "Notes to self"
	a.src = &selfHeaderSource{Source: m, room: r}
	a.open(r.ID)
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	// The header is to the right of the sidebar's chat row.
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleButton && el.Name == r.Name && el.Bounds.X > 300 {
			tt.ClickAt(el.Bounds.X+el.Bounds.W/2, el.Bounds.Y+el.Bounds.H/2)
			if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || !tt.Focused("Status") || a.profileOpen != "" {
				t.Fatal("self-DM header did not open the unified status-focused profile")
			}
			return
		}
	}
	t.Fatal("missing self-DM header")
}

type selfHeaderSource struct {
	model.Source
	room model.Room
}

func (s *selfHeaderSource) Room(id string) (model.Room, bool) {
	if id == s.room.ID {
		return s.room, true
	}
	return s.Source.Room(id)
}

func TestRailSelfProfileRoutes(t *testing.T) {
	for _, tc := range []struct {
		name                                    string
		width, height                           int
		members, avatar, hidden, classic, other bool
	}{
		{name: "timeline name", width: 1100, height: 700},
		{name: "timeline avatar", width: 1100, height: 700, avatar: true},
		{name: "docked members", width: 1200, height: 700, members: true},
		{name: "modal members", width: 800, height: 500, members: true},
		{name: "hidden sidebar timeline fallback", width: 1100, height: 700, hidden: true},
		{name: "hidden sidebar member fallback", width: 1100, height: 700, hidden: true, members: true},
		{name: "classic timeline fallback", width: 1100, height: 700, classic: true},
		{name: "classic member fallback", width: 1200, height: 700, classic: true, members: true},

		{name: "other timeline sender", width: 1100, height: 700, other: true},
		{name: "other member", width: 1200, height: 700, members: true, other: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const room, event, composer = "!crit", "$profile-route", "Message #design-crit"
			m := mock.New(time.Now())
			me := m.Me()
			sender, name := me.ID, me.Name
			if tc.other {
				sender, name = "@ada:example.org", "Ada"
				if !tc.members {
					sender, name = "@alex:example.com", "Alex Rivera"
				}
			}
			src := &threeMembers{Source: &fixtureSource{Source: m, room: room, evs: []model.Event{
				{ID: event, Room: room, Sender: sender, Time: time.Now(), Plain: true, Body: "A message for the profile route test"},
			}}}
			a := New(src, nil)
			a.nav, a.sidebar, a.prefs.classicRailAccount = kit.NavRail, !tc.hidden, tc.classic
			a.open(room)
			tt := ui.NewTester(a.View, tc.width, tc.height)
			settle(tt)
			clickRail(t, tt, composer)
			tt.Type("Keep the room draft")
			switch {
			case tc.members:
				clickRail(t, tt, "Members")
				member, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok {
					t.Fatal("no room member row")
				}
				r := member.Bounds
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			case tc.avatar:
				senderText, ok := tt.Find("Show " + name + "'s profile")
				if !ok {
					t.Fatal("no timeline sender anchor")
				}
				// The 36 DIP avatar is in the timeline gutter beside the name.
				tt.ClickAt(senderText.X-kit.S3-18, senderText.Y+12)
			default:
				if err := tt.Click("Show " + name + "'s profile"); err != nil {
					t.Fatal(err)
				}
			}
			_, popup := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
			if tc.hidden || tc.classic || tc.other {
				if popup || tc.members && (!a.profileSheet.Open || a.profileOpen != sender) || !tc.members && a.profileMsg != event {
					t.Fatalf("missing legacy fallback: popup=%v sheet=%v person=%q message=%q", popup, a.profileSheet.Open, a.profileOpen, a.profileMsg)
				}
				if tc.hidden || tc.classic {
					tt.Key(0, ui.KeyEscape)
					settle(tt)
					a.sidebar, a.prefs.classicRailAccount = true, false
					settle(tt)
					if _, popup := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); popup {
						t.Fatal("a stale request opened when the unified anchor was mounted")
					}
				}
				return
			}
			if !popup || !tt.Focused("Status") || a.profileSheet.Open || a.profileMsg != "" || tt.HasText("Edit status") {
				t.Fatalf("did not immediately focus the single Rail editor: popup=%v focused=%v sheet=%v message=%q", popup, tt.Focused("Status"), a.profileSheet.Open, a.profileMsg)
			}
			wantPanel := panelNone
			if tc.members && tc.width == 1200 {
				wantPanel = panelMembers
			}
			if a.panel != wantPanel {
				t.Fatal("only the blocking Members dialog should yield to the Rail editor; the docked pane should stay")
			}
			footers := 0
			for _, n := range tt.AccessAll() {
				if n.Role == ui.RoleButton && n.Name == "Account menu" {
					footers++
				}
			}
			if footers != 1 {
				t.Fatalf("expected exactly one account footer, found %d", footers)
			}
			tt.Type("First character lands here")
			if tc.members {
				settle(tt)
				if wantPanel == panelMembers {
					snap(t, "rail-self-profile-from-docked-members", tt)
				} else {
					snap(t, "rail-self-profile-from-modal-members", tt)
				}
			}
			clickRail(t, tt, "Save")
			if m.Me().Status.Text != "First character lands here" || a.room != room || a.draft(room).Text != "Keep the room draft" {
				t.Fatalf("profile typing changed the wrong draft: status=%q room=%s draft=%q", m.Me().Status.Text, a.room, a.draft(room).Text)
			}
			if _, popup := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); popup {
				t.Fatal("one-shot request reopened the editor after Save")
			}
			if !tt.Focused("Account menu") {
				t.Fatal("closing the editor did not return focus to its footer anchor")
			}
		})
	}
}

func TestRailSelfProfileRequestExpiresWhenAnchorUnmounts(t *testing.T) {
	for _, change := range []string{"sidebar", "layout"} {
		t.Run(change, func(t *testing.T) {
			const room = "!crit"
			m := mock.New(time.Now())
			me := m.Me()
			a := New(&fixtureSource{Source: m, room: room, evs: []model.Event{
				{ID: "$unmount", Room: room, Sender: me.ID, Time: time.Now(), Plain: true, Body: "Unmount fixture"},
			}}, nil)
			a.nav = kit.NavRail
			a.open(room)
			changed := false
			tt := ui.NewTester(func(c *ui.Context) {
				a.View(c)
				// Change the layout after the click is handled but before its
				// next build can deliver the request to the footer.
				if a.railProfileRequest != "" && !changed {
					changed = true
					if change == "sidebar" {
						a.sidebar = false
					} else {
						a.nav = kit.NavTabs
					}
				}
			}, 1100, 700)
			settle(tt)
			clickRail(t, tt, "Show "+me.Name+"'s profile")
			if !changed || a.railProfileRequest != "" || a.railProfileMounted {
				t.Fatal("the request survived unmounting its footer anchor")
			}
			a.sidebar, a.nav = true, kit.NavRail
			settle(tt)
			if _, popup := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); popup {
				t.Fatal("restoring the footer replayed the expired request")
			}
		})
	}
}
