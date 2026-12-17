package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"slopement/kit"
	"slopement/model/mock"
)

type directChatTestSource struct {
	*rmSource
	target string
}

func (s *directChatTestSource) OpenDM(person string) string {
	s.target = person
	return "!crit"
}

func TestStartChatByLocalMatrixID(t *testing.T) {
	src := &directChatTestSource{rmSource: &rmSource{Source: mock.New(time.Now())}}
	a := New(src, nil)
	a.openAddPerson()
	tt := ui.NewTester(a.View, 1100, 800)
	settle(tt)
	tt.Type("@another")
	settle(tt)
	const target = "@another:matrix.org"
	if err := tt.Click("Message " + target); err != nil {
		t.Fatal(err)
	}
	if src.target != target || a.room != "!crit" || a.inv.Sheet.Open || len(src.searches) != 0 {
		t.Fatalf("did not open exact ID directly: %q, searches=%v", src.target, src.searches)
	}
	for _, bad := range []string{"@", "@:matrix.org", "@someone:invalid/path", "@space name:matrix.org", src.Me().ID} {
		if got := directChatID(bad, src.Me().ID); got != "" {
			t.Errorf("invalid or own ID %q accepted as %q", bad, got)
		}
	}
}

func TestContrastOverrideAndSystemTheme(t *testing.T) {
	defer kit.SetHighContrast(false)
	a := New(mock.New(time.Now()), nil)
	if a.theme != 0 {
		t.Fatal("fresh app must match the system")
	}
	low := kit.DarkPalette.TextMuted
	var renderedDark bool
	tt := ui.NewTesterWith(func(c *ui.Context) { a.View(c); renderedDark = c.Theme().Dark }, 1100, 850, ui.TesterOptions{Dark: true})
	a.view, a.settings = viewSettings, "Appearance"
	settle(tt)
	if !renderedDark {
		t.Fatal("default did not follow dark system")
	}
	clickSwitch(t, tt, "Increase contrast")
	if !a.prefs.extraContrast || !a.state().Prefs.prefs().extraContrast || kit.DarkPalette.TextMuted == low {
		t.Fatal("contrast override did not apply or survive state conversion")
	}
}
