package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const unavailableCallCopy = "Live calls are unavailable while we review their security and privacy."

// Embedding Source hides the fixture's opt-in preview capability.
type blockedCallSource struct{ model.Source }

func TestLiveCallsUnavailableFromUI(t *testing.T) {
	for _, layout := range []string{"desktop", "phone"} {
		t.Run(layout, func(t *testing.T) {
			phone := layout == "phone"
			defer kit.SetPhoneOS(kit.SetPhoneOS(phone))
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			a := testApp()
			tt := ui.NewTesterWith(a.View, 1300, 900, ui.TesterOptions{Dark: true})
			a.prefs.callsAccepted = true
			a.view, a.settings = viewSettings, "Calls"
			if phone {
				a.phoneTab = 3
				tt.SetSize(390, 844)
			}
			settle(tt)
			if !tt.HasText(unavailableCallCopy) || tt.HasText("Load the call page from call.element.io") || tt.HasText("Camera on when joining") {
				t.Fatal("Calls settings do not explain that live calls are unavailable")
			}
			snap(t, "calls-unavailable-settings-"+layout, tt)
			a.src = &blockedCallSource{Source: a.src}
			a.open("!dm-alex")
			settle(tt)
			if err := tt.Click("Call"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !tt.HasText(unavailableCallCopy) || a.inCall != "" || tt.HasText("Leave call") {
				t.Fatal("Call did not refuse without creating a live session")
			}
			snap(t, "calls-unavailable-room-"+layout, tt)
			// A delivered notification opens chat, not a call; Join from that
			// room must refuse too, including subsequent attempts.
			a.OpenFromNotification("!sync")
			settle(tt)
			if a.room != "!sync" || a.inCall != "" {
				t.Fatal("notification did not open chat without a call")
			}
			for range 2 {
				if err := tt.Click("Join"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if !tt.HasText(unavailableCallCopy) || a.inCall != "" || tt.HasText("Leave call") {
					t.Fatal("Join did not refuse without creating a live session")
				}
			}
		})
	}
}
