package app

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func TestSearchTouchFiltersFitAndToggle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, dark := range []bool{false, true} {
		for i, size := range uiSizes {
			t.Run(size.Name+"/dark="+strconv.FormatBool(dark), func(t *testing.T) {
				a := testApp()
				a.prefs.uiSize = i
				a.openSearch("")
				tt := ui.NewTesterWith(a.View, 320, 660, ui.TesterOptions{
					Dark: dark, Preferences: ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true},
				})
				settle(tt)
				for _, label := range []string{"Image", "Gif", "Video", "File", "Link", "Mentions me"} {
					chip, ok := tt.AccessByRole(ui.RoleButton, label)
					b := chip.Bounds
					if !ok || b.H < kit.TouchTarget-0.01 || b.W < kit.TouchTarget-0.01 || b.X < 0 || b.X+b.W > 320 {
						t.Errorf("%s does not have a full touch target: %+v", label, b)
					}
				}
				if err := tt.Click("Mentions me"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if !strings.Contains(a.srch.Text, "mentions:me") {
					t.Fatalf("the filter did not toggle: %q", a.srch.Text)
				}
				snap(t, "search-touch-"+strings.ToLower(size.Name)+"-dark-"+strconv.FormatBool(dark), tt)
			})
		}
	}
}

func TestSearchHelpUsesReadableText(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, p := range []*kit.Palette{&kit.Light, &kit.DarkPalette} {
		a := testApp()
		a.openSearch("")
		tt := ui.NewTesterWith(a.View, 960, 660, ui.TesterOptions{Dark: p.Dark})
		settle(tt)
		var paragraph string
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "Encrypted chats are searched on this device") {
				paragraph = text
				break
			}
		}
		box, ok := tt.Find(paragraph)
		if paragraph == "" || !ok || box.W <= 0 || box.H <= 0 {
			t.Fatal("the search guidance is missing")
		}
		img := tt.Image()
		muted := color.RGBA{R: p.TextMuted.R, G: p.TextMuted.G, B: p.TextMuted.B, A: p.TextMuted.A}
		pixels := 0
		for y := max(0, int(box.Y)); y < min(img.Bounds().Max.Y, int(box.Y+box.H)); y++ {
			for x := max(0, int(box.X)); x < min(img.Bounds().Max.X, int(box.X+box.W)); x++ {
				if img.RGBAAt(x, y) == muted {
					pixels++
				}
			}
		}
		if pixels < 3 {
			t.Errorf("dark=%t: search guidance did not render with the readable secondary-text token", p.Dark)
		}
	}
}
