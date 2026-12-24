package app

import "testing"

// The disabled UI does not discard previously saved call preferences.
func TestCallPreferencesRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.prefs.callMicOff, a.prefs.callCamOn, a.prefs.callLobby, a.prefs.callsAccepted = true, true, true, true
	if got := a.prefs.state().prefs(); !got.callMicOff || !got.callCamOn || !got.callLobby || !got.callsAccepted {
		t.Fatalf("the call settings were not kept: %+v", got)
	}
	if d := defaultPrefs(); d.callMicOff || d.callCamOn || d.callLobby || d.callsAccepted {
		t.Fatal("by default a call joins with the microphone on, the camera off, no lobby, and nothing is agreed to")
	}
}
