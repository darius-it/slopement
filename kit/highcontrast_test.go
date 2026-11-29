package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// With the system asking for contrast, secondary text and hairlines stand
// out more; without it they are exactly as designed.
func TestHighContrast(t *testing.T) {
	was := [2]quietColors{quietOf(&Light), quietOf(&DarkPalette)}
	tt := ui.NewTester(Apply, 200, 200)
	defer SetHighContrast(false)

	tt.SetPreferences(ui.Preferences{HighContrast: true})
	tt.Frame()
	for _, p := range []*Palette{&Light, &DarkPalette} {
		if r := contrast(p.TextMuted, p.Bg); r < 7 {
			t.Errorf("dark %v: muted text = %.2f, want >= 7", p.Dark, r)
		}
		if r := contrast(p.Border, p.Bg); r < 2.5 {
			t.Errorf("dark %v: hairline = %.2f, want >= 2.5", p.Dark, r)
		}
	}

	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	if got := [2]quietColors{quietOf(&Light), quietOf(&DarkPalette)}; got != was {
		t.Errorf("the usual colors did not come back: %+v", got)
	}
}
