package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestStandaloneReplacementAfterStatusExpiry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		nav           kit.NavLayout
		width         int
		classic, hide bool
		open          []string
		enter         bool
	}{
		{name: "tabs", nav: kit.NavTabs, width: 1100, open: []string{"Edit your status"}},
		{name: "one-inbox", nav: kit.NavInbox, width: 1100, open: []string{"Edit your status"}, enter: true},
		{name: "account-menu", nav: kit.NavRail, width: 1100, classic: true, open: []string{"Account menu", "Set status…"}},
		{name: "self-profile", nav: kit.NavRail, width: 1100, hide: true, open: []string{"Account menu", "View profile", "Edit status"}, enter: true},
		{name: "settings-desktop", nav: kit.NavTabs, width: 1100, open: []string{"Settings", "Set a status"}, enter: true},
		{name: "settings-compact", nav: kit.NavTabs, width: 400, open: []string{"Settings", "Set a status"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			expired := model.Status{Emoji: "🎧", Text: "Expired public status", Until: now.Add(-time.Hour)}
			src := mock.New(now)
			src.SetStatus(expired)
			a := New(src, nil)
			a.nav, a.prefs.classicRailAccount, a.sidebar = tc.nav, tc.classic, !tc.hide
			a.pushed = false
			tt := ui.NewTesterWith(a.View, tc.width, 740, ui.TesterOptions{Dark: !tc.enter})
			settle(tt)
			open := func() {
				t.Helper()
				for _, label := range tc.open {
					clickRail(t, tt, label)
				}
				if !a.statusDraft.Open || !tt.Focused("Status") {
					t.Fatal("standalone editor did not open and focus Status")
				}
			}
			if tc.open[0] == "Edit your status" && (!tt.HasText("Set a status") || tt.HasText(expired.Text)) {
				t.Fatal("footer must render the expired status as unset")
			}
			open()
			if got := src.Me().Status; got != expired {
				t.Fatalf("opening the editor changed the retained public status: %+v", got)
			}
			start := a.statusDraft.Status(now)
			tt.Key(ui.Cmd, ui.KeyA)
			const replacement = "New visible status"
			tt.Type(replacement)
			settle(tt)
			snap(t, "status-replacement-editor-"+tc.name, tt)
			if tc.enter {
				tt.Key(0, ui.KeyEnter)
				settle(tt)
			} else {
				clickRail(t, tt, "Save")
			}
			got := src.Me().Status
			if got.Text != replacement || a.statusDraft.Open {
				t.Fatalf("replacement did not save and dismiss the editor: %+v", got)
			}
			if got != (model.Status{Text: replacement}) || !got.Set(time.Now()) || start != (kit.Status{}) {
				t.Fatalf("new status after local expiry: opened=%+v, saved=%+v", start, got)
			}
			switch tc.open[0] {
			case "Edit your status", "Settings":
				if !tt.HasText(replacement) {
					t.Fatal("saved replacement is not visible in the status line")
				}
			default:
				clickRail(t, tt, "Account menu")
				clickRail(t, tt, "View profile")
				if !tt.HasText(replacement) {
					t.Fatal("saved replacement is not visible on the self profile")
				}
			}
		})
	}
}

func TestStandaloneCanKeepFutureDeadlineAndClearExpiredStatus(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	src := mock.New(now)
	src.SetStatus(model.Status{Text: "Until later", Until: future})
	a := New(src, nil)
	a.nav = kit.NavInbox
	tt := ui.NewTester(a.View, 1100, 740)
	settle(tt)
	clickRail(t, tt, "Edit your status")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Still until later")
	clickRail(t, tt, "Save")
	if got := src.Me().Status; got != (model.Status{Text: "Still until later", Until: future}) || !tt.HasText(got.Text) {
		t.Fatalf("editing a still-active status did not preserve its deadline and visibility: %+v", got)
	}

	src.SetStatus(model.Status{Text: "Expired but still public", Until: now.Add(-time.Hour)})
	settle(tt)
	clickRail(t, tt, "Edit your status")
	clickRail(t, tt, "Clear status")
	if got := src.Me().Status; got != (model.Status{}) || a.statusDraft.Open || !tt.HasText("Set a status") {
		t.Fatalf("explicit Clear did not remove public status and dismiss the editor: %+v", got)
	}
}
