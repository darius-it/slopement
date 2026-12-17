package app

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestRailPopupNameEditWithExistingAvatarFitsAndPreservesStatus(t *testing.T) {
	for _, height := range []int{300, 700} {
		t.Run(strconv.Itoa(height), func(t *testing.T) {
			src := &railProfileSource{Source: mock.New(time.Now()), name: "Robin Original", picture: "mxc://example.invalid/picture"}
			a := New(src, nil)
			a.nav = kit.NavRail
			tt := ui.NewTester(a.View, 800, height)
			settle(tt)
			bounds := func(role ui.Role, label string) ui.Rect {
				t.Helper()
				panel, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
				item, ok := tt.AccessByRole(role, label)
				p, r := panel.Bounds, item.Bounds
				if !open || !ok || !item.Focusable || r.W <= 0 || r.H <= 0 || r.X < p.X || r.X+r.W > p.X+p.W || r.Y < p.Y || r.Y+r.H > p.Y+p.H {
					t.Fatalf("%s is not fully usable in the popup: %v inside %v", label, r, p)
				}
				return r
			}
			clickAt := func(label string) {
				t.Helper()
				r := bounds(ui.RoleButton, label)
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				settle(tt)
			}
			verifyStatus := func() {
				t.Helper()
				bounds(ui.RoleTextField, "Status")
				bounds(ui.RoleButton, "Save")
				bounds(ui.RoleButton, "Clear status")
				status, _ := tt.AccessByRole(ui.RoleTextField, "Status")
				if status.Value != "Keep my status draft" {
					t.Fatalf("returning from name edit changed the status draft: %q", status.Value)
				}
			}
			clickRail(t, tt, "Account menu")
			tt.Type("Keep my status draft")
			for _, action := range []string{"Cancel", "Save name"} {
				clickAt("Change display name")
				field := bounds(ui.RoleTextField, "Display name")
				if !tt.Focused("Display name") {
					t.Fatal("name editor did not take focus")
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type("Robin Renamed")
				controls := []ui.Rect{field, bounds(ui.RoleButton, "Cancel"), bounds(ui.RoleButton, "Save name")}
				for i, r := range controls {
					for _, other := range controls[:i] {
						if r.X < other.X+other.W && other.X < r.X+r.W && r.Y < other.Y+other.H && other.Y < r.Y+r.H {
							t.Errorf("name editor controls overlap: %v and %v", r, other)
						}
					}
				}
				for _, label := range []string{"Remove picture", "View profile picture", "Profile details", "Change picture", "Status emoji", "Clear status", "Save"} {
					if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
						t.Errorf("%s is still exposed during name editing", label)
					}
				}
				snap(t, "rail-inline-profile-avatar-name-edit-"+strconv.Itoa(height), tt)
				clickAt(action)
				verifyStatus()
				want := "Robin Original"
				if action == "Save name" {
					want = "Robin Renamed"
				}
				if src.Me().Name != want || src.removals != 0 || a.profileSheet.Open || src.Me().Status.Text != "" {
					t.Fatalf("%s caused an unintended change: name=%q avatar removals=%d status=%q", action, src.Me().Name, src.removals, src.Me().Status.Text)
				}
			}
			clickAt("Save")
			if got := src.Me().Status.Text; got != "Keep my status draft" {
				t.Fatalf("status Save did not persist the original draft: %q", got)
			}
			clickRail(t, tt, "Account menu")
			clickAt("Clear status")
			if got := src.Me().Status; got != (model.Status{}) {
				t.Fatalf("Clear status did not clear: %+v", got)
			}
		})
	}
}
