package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
)

// The Appearance choices apply (the tint reaches the theme) and persist.
func TestAppearanceSettings(t *testing.T) {
	defer kit.SetAccent(0)
	defer func() { kit.Dense = false }()
	a := testApp()
	a.settings = "Appearance"
	a.view = viewSettings
	tt := ui.NewTester(a.View, 1100, 1400)
	settle(tt)
	if err := tt.Click("Rose accent"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.prefs.accent != 4 || kit.Accent() != 4 {
		t.Fatalf("accent pref %d, kit %d", a.prefs.accent, kit.Accent())
	}
	if !tt.HasText("Compact timeline") {
		t.Fatal("no compact timeline row")
	}
	a.prefs.dense = true // the switch itself is mygo's
	settle(tt)
	if !a.prefs.dense || !kit.Dense {
		t.Fatal("compact timeline not applied")
	}
	// Round trip through the saved state.
	st := a.prefs.state()
	if got := st.prefs(); got.accent != 4 || !got.dense || got.uiSize != a.prefs.uiSize {
		t.Fatalf("state round trip: %+v", got)
	}
}

func TestShortRailSettingsChoiceLabelsFit(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		t.Run(tc.name, func(t *testing.T) {
			const width, height = 800, 300
			a := New(mock.New(time.Now()), nil)
			a.nav = kit.NavRail
			labels := []string{"Match system", "Light", "Dark", "Off", "Tinted", "Clear", "Default", "Small", "Large", "Larger", "Status", "Last chat", "Quit", "Keep in tray"}
			measured := map[string]float32{}
			tt := ui.NewTesterWith(func(c *ui.Context) {
				for _, label := range labels {
					measured[label], _ = c.MeasureText(1000, ui.Span{Text: label, Size: kit.SizeSmall, Weight: kit.WeightMedium})
				}
				a.View(c)
			}, width, height, ui.TesterOptions{Dark: tc.dark})
			settle(tt)
			before, _ := tt.AccessByRole(ui.RoleButton, "Account menu")
			clickRail(t, tt, "Settings")
			after, _ := tt.AccessByRole(ui.RoleButton, "Account menu")
			if !railBoundsInside(after, width, height) || after.Bounds != before.Bounds {
				t.Fatalf("Settings moved the Rail account: %v to %v", before.Bounds, after.Bounds)
			}
			snap(t, "rail-settings-choices-short-"+tc.name, tt)
			check := func(label string) {
				t.Helper()
				item, ok := tt.AccessByRole(ui.RoleRadio, label)
				text, found := tt.Find(label)
				if !ok || !found || text.W+1 < measured[label] || text.X < item.Bounds.X || text.X+text.W > item.Bounds.X+item.Bounds.W+1 || !railBoundsInside(item, width, height) {
					t.Errorf("%q is clipped or missing: text %v, radio %v, label needs %.1f DIP", label, text, item.Bounds, measured[label])
				}
			}
			for _, label := range labels[:6] {
				check(label)
			}
			clickRail(t, tt, "Dark")
			if a.theme != 2 {
				t.Fatal("Dark could not be selected in the short window")
			}
			clickRail(t, tt, "Match system")
			if a.theme != 0 {
				t.Fatal("Match system could not be selected again")
			}
			theme, _ := tt.AccessByRole(ui.RoleRadio, "Match system")
			scrollTo := func(label string) {
				t.Helper()
				item, ok := tt.AccessByRole(ui.RoleRadio, label)
				if !ok {
					t.Fatalf("missing %q", label)
				}
				tt.Scroll(theme.Bounds.X+theme.Bounds.W/2, height/2, 0, item.Bounds.Y-height/2)
				settle(tt)
			}
			scrollTo("Default")
			for _, label := range labels[6:10] {
				check(label)
			}
			scrollTo("Status")
			for _, label := range labels[10:12] {
				check(label)
			}
			nav, _ := tt.AccessByRole(ui.RoleButton, "Appearance")
			tt.Scroll(nav.Bounds.X+nav.Bounds.W/2, nav.Bounds.Y+nav.Bounds.H/2, 0, 500)
			settle(tt)
			clickRail(t, tt, "Advanced")
			for _, label := range labels[12:] {
				check(label)
			}
		})
	}
}
