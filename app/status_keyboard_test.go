package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestCompactStatusActionsStayAboveKeyboard(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	for _, tc := range []struct {
		name, action string
		changeExpiry bool
	}{
		{"save", "Save", false},
		{"clear", "Clear status", false},
		{"scroll-to-expiry", "Save", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const width, height, top, bottom = 340, 740, 24, 230
			now := time.Now()
			status := model.Status{Text: "Still active", Until: now.Add(time.Hour)}
			src := mock.New(now)
			src.SetStatus(status)
			a := New(src, nil)
			a.nav, a.pushed = kit.NavInbox, false
			tt := ui.NewTesterWith(a.View, width, height, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(tt)
			clickRail(t, tt, "Settings")
			clickRail(t, tt, "Set a status")
			tt.Key(ui.Cmd, ui.KeyA)
			const replacement = "Touch replacement"
			tt.Type(replacement)
			settle(tt)
			tt.SetInsets(top, 0, bottom, 0)
			settle(tt)
			field, ok := tt.AccessByRole(ui.RoleTextField, "Status")
			if !ok || !field.Focused || field.Value != replacement || field.Bounds.Y < top || field.Bounds.Y+field.Bounds.H > height-bottom {
				t.Fatalf("keyboard inset lost the visible status draft: %+v", field)
			}
			button, ok := tt.AccessByRole(ui.RoleButton, tc.action)
			b := button.Bounds
			if !ok || b.W < kit.TouchTarget || b.H < kit.TouchTarget || b.Y < top || b.Y+b.H > height-bottom {
				t.Fatalf("%s bounds %+v are not entirely tappable above y=%d", tc.action, b, height-bottom)
			}
			if tc.changeExpiry {
				option, ok := tt.AccessByRole(ui.RoleButton, "Never")
				if ok && option.Bounds.Y+option.Bounds.H <= b.Y {
					t.Fatalf("fixture needs a clipped option: %+v", option)
				}
				chip, ok := tt.AccessByRole(ui.RoleButton, "1 hour")
				if !ok || chip.Bounds.H < kit.TouchTarget {
					t.Fatalf("fixture needs a visible 44-DIP expiry chip: %+v", chip)
				}
				x, y := chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2
				tt.FingerDown(x, y)
				for i := 1; i <= 4; i++ {
					tt.Advance(30 * time.Millisecond)
					tt.FingerMove(x, y-float32(i)*24)
				}
				tt.FingerUp(x, y-96)
				settle(tt)
				option, ok = tt.AccessByRole(ui.RoleButton, "Never")
				if !ok || option.Bounds.H < kit.TouchTarget || option.Bounds.Y+option.Bounds.H > b.Y {
					t.Fatalf("gesture did not reveal the full Never target: %+v", option)
				}
				r := option.Bounds
				tt.FingerDown(r.X+r.W/2, r.Y+r.H/2)
				tt.FingerUp(r.X+r.W/2, r.Y+r.H/2)
				settle(tt)
				status.Until = time.Time{}
			}
			snap(t, "status-keyboard-inset-"+tc.name, tt)
			tt.FingerDown(b.X+b.W/2, b.Y+b.H/2)
			tt.FingerUp(b.X+b.W/2, b.Y+b.H/2)
			settle(tt)
			want := model.Status{}
			if tc.action == "Save" {
				want = model.Status{Text: replacement, Until: status.Until}
			}
			if got := src.Me().Status; got != want || a.statusDraft.Open {
				t.Fatalf("%s did not dismiss with the expected payload: %+v", tc.action, got)
			}
		})
	}
}
