package kit

import "github.com/egoist/mygo/ui"

// The system's Increase Contrast (macOS), contrast themes (Windows) and the
// desktop portal's higher contrast: hairlines and the quieter text move
// toward the text color. Nothing changes without it. The amounts follow
// mygo's own default theme.

// quietColors are the colors that setting darkens (lightens, in the dark).
type quietColors struct {
	border, borderStrong, textMuted, textFaint ui.Color
}

var (
	highContrast     bool
	appearanceThemes = map[appearanceKey][2]*ui.Theme{}
	// usual are both palettes' colors as designed, to go back to.
	usual = [2]quietColors{quietOf(&Light), quietOf(&DarkPalette)}
)

type appearanceKey struct {
	accent   int
	contrast bool
}

func selectAppearanceThemes() {
	key := appearanceKey{accentNow, highContrast}
	if cached, ok := appearanceThemes[key]; ok {
		themes = cached
		return
	}
	themes = [2]*ui.Theme{build(&Light, ui.LightTheme()), build(&DarkPalette, ui.DarkTheme())}
	appearanceThemes[key] = themes
}

func quietOf(p *Palette) quietColors {
	return quietColors{p.Border, p.BorderStrong, p.TextMuted, p.TextFaint}
}

// SetHighContrast follows the system's setting in both palettes and their
// themes. A no-op when nothing changes; Apply and ApplyTheme call it.
func SetHighContrast(on bool) {
	if on == highContrast {
		return
	}
	highContrast = on
	for i, p := range []*Palette{&Light, &DarkPalette} {
		q := usual[i]
		if on {
			q.border = q.border.Mix(p.Text, 0.45)
			q.borderStrong = q.borderStrong.Mix(p.Text, 0.55)
			q.textMuted = q.textMuted.Mix(p.Text, 0.4)
			q.textFaint = q.textFaint.Mix(p.Text, 0.4)
		}
		p.Border, p.BorderStrong, p.TextMuted, p.TextFaint = q.border, q.borderStrong, q.textMuted, q.textFaint
	}
	selectAppearanceThemes()
}
