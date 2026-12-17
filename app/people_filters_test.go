package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

const otherServersLabel = "Other homeservers"
const bridgedContactsLabel = "Bridged contacts"

type peopleFilterSource struct {
	model.Source
	contacts []model.Person
	reads    int
}

func (s *peopleFilterSource) People() []model.Person {
	s.reads++
	return s.contacts
}

func newPeopleFilterSource() *peopleFilterSource {
	return &peopleFilterSource{Source: mock.New(time.Now()), contacts: []model.Person{
		{ID: "@mira:matrix.org", Name: "Mira Local", Contact: true, Presence: model.Online},
		{ID: "@signal_fan:remote.invalid", Name: "Remote Signal", Contact: true, Presence: model.Away},
		{ID: "@discordfan:remote.invalid", Name: "Remote Native", Contact: true, Presence: model.Offline},
		{ID: "@_discord_123:matrix.org", Name: "Local Bridge", Contact: true, Presence: model.Offline},
		{ID: "@outsider:remote.invalid", Name: "Not a Contact", Presence: model.Online},
	}}
}

func clickPeopleFilter(tt *ui.Tester, el ui.AccessInfo) {
	r := el.Bounds
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
}

func TestPeopleFilterToggles(t *testing.T) {
	for _, tc := range []struct {
		name        string
		w, h        int
		dark, phone bool
		nav         kit.NavLayout
	}{
		{"rail-light", kit.CompactWidth, 360, false, false, kit.NavRail},
		{"rail-dark", kit.CompactWidth, 360, true, false, kit.NavRail},
		{"inbox", kit.CompactWidth, 360, false, false, kit.NavInbox},
		{"wide", 1200, 700, true, false, kit.NavRail},
		{"phone-light", 320, 480, false, true, kit.NavTabs},
		{"phone-dark", 320, 480, true, true, kit.NavTabs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.phone {
				was := kit.SetPhoneOS(true)
				t.Cleanup(func() { kit.SetPhoneOS(was) })
			}
			a := New(newPeopleFilterSource(), nil)
			a.nav = tc.nav
			a.openPeople()
			tt := ui.NewTesterWith(a.View, tc.w, tc.h, ui.TesterOptions{Dark: tc.dark})
			settle(tt)
			var other, bridged ui.AccessInfo
			for i, state := range []struct {
				other, bridged bool
				online         int
			}{
				{false, false, 1}, {true, false, 1}, {true, true, 2}, {false, true, 2}, {false, false, 1},
			} {
				for _, toggle := range []struct {
					label string
					on    bool
					el    *ui.AccessInfo
				}{{otherServersLabel, state.other, &other}, {bridgedContactsLabel, state.bridged, &bridged}} {
					el, ok := tt.AccessByRole(ui.RoleCheckBox, toggle.label)
					r := el.Bounds
					if !ok || el.Checked != toggle.on || !el.Focusable || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(tc.w) || r.Y+r.H > float32(tc.h) || (tc.phone && r.H < kit.TouchTarget) {
						t.Fatalf("%s: missing, clipped or wrong checked state (want %v): %+v", toggle.label, toggle.on, el)
					}
					*toggle.el = el
				}
				for label, want := range map[string]bool{"Mira Local": true, "Remote Native": state.other, "Local Bridge": state.bridged, "Remote Signal": state.bridged, "Not a Contact": false} {
					if got := tt.HasText(label); got != want {
						t.Fatalf("other=%v bridged=%v: visibility of %q = %v, want %v", state.other, state.bridged, label, got, want)
					}
				}
				if heading := fmt.Sprintf("Online — %d", state.online); !tt.HasText(heading) {
					t.Fatalf("missing People heading %q", heading)
				}
				if state.other && state.bridged {
					snap(t, "people-filters-"+tc.name+"-both", tt)
				}
				switch {
				case i == 4:
					continue // back where we started
				case state.other && !state.bridged:
					// Activate Bridged contacts with the keyboard after tabbing from Other homeservers.
					tt.Key(0, ui.KeyTab)
					if el, ok := tt.AccessByRole(ui.RoleCheckBox, bridgedContactsLabel); !ok || !el.Focused {
						t.Fatal("Tab did not reach the bridged filter")
					}
					tt.Key(0, ui.KeySpace)
				case state.other == state.bridged:
					clickPeopleFilter(tt, other)
				default:
					clickPeopleFilter(tt, bridged)
				}
				settle(tt)
			}
			start, ok := tt.AccessByRole(ui.RoleButton, "Start a chat")
			r := start.Bounds
			if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(tc.w) || r.Y+r.H > float32(tc.h) || (tc.phone && (r.W < kit.TouchTarget || r.H < kit.TouchTarget)) {
				t.Fatalf("missing or clipped Start a chat: %+v", start)
			}
			clickPeopleFilter(tt, start)
			settle(tt)
			if !a.inv.Chat || !a.inv.Sheet.Open {
				t.Fatal("Start a chat did not open the existing dialog")
			}
		})
	}
}

func TestPeopleFilterAvailability(t *testing.T) {
	for _, tc := range []struct {
		name  string
		index int
		label string
	}{
		{"neither", 0, ""},
		{"other only", 2, otherServersLabel},
		{"bridge only", 1, bridgedContactsLabel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := newPeopleFilterSource()
			src.contacts = []model.Person{src.contacts[0], src.contacts[4], src.contacts[tc.index]}
			if tc.index == 0 {
				src.contacts = src.contacts[:2]
			}
			a := New(src, nil)
			a.openPeople()
			tt := ui.NewTester(a.View, 900, 500)
			check := func(shown string, checked bool) ui.AccessInfo {
				t.Helper()
				var result ui.AccessInfo
				for _, label := range []string{otherServersLabel, bridgedContactsLabel} {
					el, ok := tt.AccessByRole(ui.RoleCheckBox, label)
					if ok != (label == shown) || (ok && el.Checked != checked) {
						t.Fatalf("%s: present=%v checked=%v, want only %q (checked=%v)", label, ok, el.Checked, shown, checked)
					}
					if ok {
						result = el
					}
				}
				return result
			}
			el := check(tc.label, false)
			if tc.label == "" {
				return
			}
			clickPeopleFilter(tt, el)
			settle(tt)
			src.contacts = src.contacts[:2]
			a.srcGen++ // source change, on the same thread as the test UI
			settle(tt)
			clickPeopleFilter(tt, check(tc.label, true))
			settle(tt)
			check("", false)
		})
	}
}

func TestPeopleFilterCountsWithinFrame(t *testing.T) {
	src := newPeopleFilterSource()
	a := New(src, nil)
	a.frameStart()
	defer a.frameEnd()
	for i, tc := range []struct {
		other, bridged bool
		cards, online  int
	}{
		{false, false, 1, 1}, {true, false, 2, 1}, {false, true, 3, 2}, {true, true, 4, 2},
		{false, true, 3, 2}, {true, false, 2, 1}, {true, true, 4, 2}, {false, false, 1, 1},
	} {
		a.peopleOther, a.peopleBridged = tc.other, tc.bridged
		if got := a.onlineContacts(); got != tc.online {
			t.Fatalf("other=%v bridged=%v: online %d, want %d", tc.other, tc.bridged, got, tc.online)
		}
		if got := len(a.contactsFor(a.peopleFilters())); got != tc.cards {
			t.Fatalf("other=%v bridged=%v: cards %d, want %d", tc.other, tc.bridged, got, tc.cards)
		}
		if want := 1 + min(i+1, 4); src.reads != want {
			t.Fatalf("source people reads = %d, want %d (one summary and one list per unique filter)", src.reads, want)
		}
	}
}
