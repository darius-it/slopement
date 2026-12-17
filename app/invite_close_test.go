package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model/mock"
)

func TestInviteDialogHasOneCloseButton(t *testing.T) {
	for _, size := range []struct {
		name  string
		width int
	}{{"desktop", 1100}, {"compact", 390}} {
		t.Run(size.name, func(t *testing.T) {
			a := New(mock.New(time.Now()), nil)
			a.openInvite("!crit")
			tt := ui.NewTesterWith(a.View, size.width, 800, ui.TesterOptions{Dark: true})
			settle(tt)
			if _, ok := tt.AccessByRole(ui.RoleHeading, "Invite people"); !ok {
				t.Fatal("invite dialog title is missing")
			}
			count := 0
			for _, el := range tt.AccessAll() {
				if el.Role == ui.RoleButton && el.Name == "Close" {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("invite dialog has %d Close buttons, want one", count)
			}
			snap(t, "invite-single-close-"+size.name, tt)
			if err := tt.Click("Close"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.inv.Sheet.Open || tt.HasText("Invite people") {
				t.Fatal("close button did not dismiss the dialog")
			}
		})
	}
}
