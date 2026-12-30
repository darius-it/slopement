package app

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

// A picture can be copied where it is looked at: from the viewer's bar, and by
// a right click on the picture. A file or video there has no such button.
func TestViewerCopiesThePicture(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	pic := pngPicture()
	ev := model.Event{ID: "$pic", Room: room.ID, Kind: model.EventMedia, Sender: a.src.Me().ID,
		Media: []model.Media{{ID: "$pic", Kind: model.MediaImage, Local: pic, W: 400, H: 300}}}
	src.tl = append(src.tl, ev)
	old := writeClipboardImage
	t.Cleanup(func() { writeClipboardImage = old })
	var got [][]byte
	writeClipboardImage = func(data []byte) error { got = append(got, data); return nil }

	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	_, media, _ := a.content(ev)
	a.openMediaViewer(media, 0)
	settle(tt)
	if err := tt.Click("Copy image"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(got) != 1 || !bytes.Equal(got[0], pic) || !tt.HasText("Image copied") {
		t.Fatalf("the bar's button copied %d pictures, or didn't say so", len(got))
	}

	tt.RightClickAt(550, 380) // the picture, in the middle
	settle(tt)
	snap(t, "viewer-copy-image", tt)
	if _, ok := tt.AccessByRole(ui.RoleMenuItem, "Copy image"); !ok {
		t.Fatal("a right click on the picture opened no menu")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if len(got) != 2 || !bytes.Equal(got[1], pic) {
		t.Fatalf("the menu copied %d pictures", len(got)-1)
	}
	if !a.viewer {
		t.Fatal("copying closed the viewer")
	}

	for _, m := range []model.Media{{Kind: model.MediaVideo, Local: pic}, {Kind: model.MediaImage}} {
		if a.pictureCopier(m) != nil {
			t.Fatalf("copying is offered for %+v", m)
		}
	}
}
