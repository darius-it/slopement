package kit

import "testing"

func TestAppearanceReusesThemeAcrossWindows(t *testing.T) {
	originalAccent, originalContrast := Accent(), highContrast
	t.Cleanup(func() { SetAccent(originalAccent); SetHighContrast(originalContrast) })
	SetAccent(0)
	SetHighContrast(false)
	defaultTheme := Theme(true)
	SetHighContrast(true)
	contrastTheme := Theme(true)
	if contrastTheme == defaultTheme || contrastTheme.TextMuted == defaultTheme.TextMuted {
		t.Fatal("contrast did not produce a different palette")
	}
	for range 4 {
		SetAccent(1)
		SetHighContrast(false)
		SetAccent(0)
		if Theme(true) != defaultTheme {
			t.Fatal("default theme identity changed; backdrop cache would keep growing")
		}
		SetHighContrast(true)
		if Theme(true) != contrastTheme {
			t.Fatal("high contrast theme identity changed")
		}
	}
}
