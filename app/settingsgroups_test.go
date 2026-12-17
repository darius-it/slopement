package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The small switches of Appearance share one group. The Rail status footer
// replaces the old appearance switch for the floating bubble.
func TestAppearanceSwitchesShareAGroup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	tt := ui.NewTester(a.View, 1100, 1700)
	a.view, a.settings = viewSettings, "Appearance"
	settle(tt)
	for _, want := range []string{"Chats and people", "Show usernames", "Jump to last chat"} {
		if !tt.HasText(want) {
			t.Fatalf("Appearance has no %q", want)
		}
	}
	for _, gone := range []string{"Switching", "Your status", "Names", "Status on my picture"} {
		if tt.HasText(gone) {
			t.Fatalf("Appearance still has %q", gone)
		}
	}
	snap(t, "settings-appearance-switches", tt)
}

func TestSettingsSeparatesDisplayFromSending(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.view, a.settings = viewSettings, "Appearance"
	tt := ui.NewTester(a.View, 1100, 1700)
	settle(tt)
	for _, heading := range []string{"Link and media previews", "Animation", "Timeline events"} {
		if _, ok := tt.AccessByRole(ui.RoleHeading, heading); !ok {
			t.Errorf("Appearance missing heading %q", heading)
		}
	}
	if tt.HasText("Send GIFs as files") {
		t.Fatal("sending preferences are mixed into Appearance")
	}
	if err := tt.Click("GIFs"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickSwitch(t, tt, "Send GIFs as files")
	if !a.prefs.gifFiles {
		t.Fatal("GIF sending switch did not change behavior")
	}
}
