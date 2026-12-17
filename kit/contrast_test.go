package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCustomNameColorStaysReadable(t *testing.T) {
	for _, raw := range []string{"#FFFFFF", "#000000", "#FCA800", "#6644AA"} {
		for _, p := range []*Palette{&Light, &DarkPalette} {
			colors := &UserColors{Custom: map[string]string{"@me:test": raw}}
			fg := colors.Color(p, "@me:test")
			for _, bg := range []ui.Color{p.Bg, p.BgSubtle, p.BgInset, p.Raised, p.Wallpaper, p.BubbleIn} {
				if got := contrast(fg, bg); got < 4.5 {
					t.Errorf("%s (dark=%v) contrast %.2f on %v", raw, p.Dark, got, bg)
				}
			}
		}
	}
}

func TestContrast(t *testing.T) {
	for _, p := range []*Palette{&Light, &DarkPalette} {
		name := "light"
		if p.Dark {
			name = "dark"
		}
		check := func(what string, fg, bg ui.Color, min float64) {
			t.Helper()
			if r := contrast(fg, bg); r < min {
				t.Errorf("%s: %s = %.2f, want >= %.1f (fg %v bg %v)", name, what, r, min, fg, bg)
			}
		}
		for _, bg := range []struct {
			n string
			c ui.Color
		}{{"Bg", p.Bg}, {"BgSubtle", p.BgSubtle}, {"Raised", p.Raised}} {
			check("Text on "+bg.n, p.Text, bg.c, 7)
			check("TextMuted on "+bg.n, p.TextMuted, bg.c, 4.5)
			check("AccentStrong on "+bg.n, p.AccentStrong, bg.c, 4.5)
			check("Accent (UI) on "+bg.n, p.Accent, bg.c, 3)
			for i, u := range p.Users {
				check("User color "+string(rune('0'+i))+" on "+bg.n, u, bg.c, 4.5)
			}
		}
		check("OnAccent on Accent", p.OnAccent, p.Accent, 4.5)
		check("OnAccent on AccentHover", p.OnAccent, p.AccentHover, 4.5)
		check("AccentStrong on AccentSubtle", p.AccentStrong, p.AccentSubtle, 4.5)
		check("Text on AccentSubtle", p.Text, p.AccentSubtle, 7)
		check("Danger on Bg", p.Danger, p.Bg, 4.5)
		check("TextFaint on BgInset (decorative only)", p.TextFaint, p.BgInset, 2.5)
		check("Text on BgInset", p.Text, p.BgInset, 7)
		// The phone chat.
		check("Text on BubbleIn", p.Text, p.BubbleIn, 7)
		check("OnBubbleOut on BubbleOut", p.OnBubbleOut, p.BubbleOut, 7)
		check("LinkOnBubble on BubbleOut", p.LinkOnBubble, p.BubbleOut, 4.5)
		check("AccentStrong links on Bg", p.AccentStrong, p.Bg, 4.5)
		check("TextMuted on Wallpaper (times)", p.TextMuted, p.Wallpaper, 4.5)
		check("AccentStrong on Wallpaper (read)", p.AccentStrong, p.Wallpaper, 4.5)
		check("BubbleIn stands off Wallpaper", p.BubbleIn, p.Wallpaper, 1.05)
		for i, u := range p.Users {
			check("User color "+string(rune('0'+i))+" on BubbleIn", u, p.BubbleIn, 4.5)
		}
	}
}
