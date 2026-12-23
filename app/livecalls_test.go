package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/calls"
	"slopement/kit"
	"slopement/model"
)

const unavailableCallCopy = "Live calls are unavailable while we review their security and privacy."

// Any live capability use here is a regression. Calls must stop before
// discovery, identity, a backend, or a watch, even with persisted consent.
type blockedCallSource struct{ model.Source }

func (*blockedCallSource) CallSupport(context.Context) (model.CallSupport, error) {
	panic("blocked call did server discovery")
}
func (*blockedCallSource) CallIdentity() model.CallIdentity { panic("blocked call requested identity") }
func (*blockedCallSource) CallBackend(string) calls.Backend { panic("blocked call created a backend") }
func (*blockedCallSource) WatchCall(string, func(bool, json.RawMessage)) func() {
	panic("blocked call started a watch")
}
func (*blockedCallSource) RefreshCall(string) { panic("disabled calls refreshed live call state") }

func TestLiveCallsUnavailableFromUI(t *testing.T) {
	original := callPlatform
	t.Cleanup(func() { callPlatform = original })
	for _, platform := range []string{"darwin", "windows", "linux", "ios", "android"} {
		t.Run(platform, func(t *testing.T) {
			callPlatform = platform
			phone := platform == "ios" || platform == "android"
			defer kit.SetPhoneOS(kit.SetPhoneOS(phone))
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
			snap(t, "calls-unavailable-settings-"+platform, tt)
			a.src = &blockedCallSource{Source: a.src}
			a.open("!dm-alex")
			settle(tt)
			if err := tt.Click("Call"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !tt.HasText(unavailableCallCopy) || a.inCall != "" || a.callSess != nil || activeCall.Load() != nil {
				t.Fatal("Call did not refuse without creating a live session")
			}
			snap(t, "calls-unavailable-room-"+platform, tt)
			// A delivered notification opens chat, not a call; Join from that
			// room must refuse too, including subsequent attempts.
			a.OpenFromNotification("!sync")
			settle(tt)
			if a.room != "!sync" || a.inCall != "" || a.callSess != nil {
				t.Fatal("notification did not open chat without a call")
			}
			for range 2 {
				if err := tt.Click("Join"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if !tt.HasText(unavailableCallCopy) || a.inCall != "" || a.callSess != nil || activeCall.Load() != nil {
					t.Fatal("Join did not refuse without creating a live session")
				}
			}
		})
	}
}

func TestDisabledLiveLaunchDoesNotCreateAWidget(t *testing.T) {
	a := &App{}
	s := &callSession{}
	a.launchCall(s, &blockedCallSource{}, model.Room{})
	if s.err != unavailableCallCopy || s.wv != nil || s.host != nil || s.stop != nil {
		t.Fatal("direct launch did not stop at the live-call gate")
	}
}
