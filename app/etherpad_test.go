package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEtherpadRoomOpensOnlyOnPress(t *testing.T) {
	const pad = "https://pads.example.org/p/meeting-notes?showChat=false#L5"
	const warning = "Etherpad stores this pad. Matrix encryption does not protect it."
	for _, size := range []struct {
		name string
		w, h int
		dark bool
	}{{"desktop", 1200, 780, true}, {"phone", 390, 800, false}} {
		t.Run(size.name, func(t *testing.T) {
			a, src := externalFixture(t, "Etherpad: "+pad)
			src.room.Name, src.room.Topic, src.room.Encrypted = "Meeting notes", "Friends only", true
			// Matrix's formatted fallback may label the link instead of displaying its address.
			src.pins[0].Formatted = "\u003cp>Etherpad: \u003ca href=\"" + pad + "\">Meeting notes\u003c/a>\u003c/p>"
			tt := ui.NewTesterWith(a.View, size.w, size.h, ui.TesterOptions{Dark: size.dark})
			settle(tt)
			if !tt.HasText(warning) || !tt.HasText(linkWarning) || !tt.HasText("pads.example.org · Opens in browser") {
				t.Fatalf("Etherpad warnings or destination missing: %v", tt.Texts())
			}
			if len(tt.OpenedURLs()) != 0 {
				t.Fatal("room opened the pad before being asked")
			}
			snap(t, "etherpad-"+size.name, tt)
			if err := tt.Click("Open Etherpad"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !slices.Equal(tt.OpenedURLs(), []string{pad}) {
				t.Fatalf("opened %v, want the exact shared pad URL once", tt.OpenedURLs())
			}
		})
	}
}
