package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func TestCopyImageFromMessageMenu(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	pic := pngPicture()
	ev := model.Event{Kind: model.EventMedia, Media: []model.Media{{Kind: model.MediaImage, Local: pic}}}
	old := writeClipboardImage
	t.Cleanup(func() { writeClipboardImage = old })
	var got []byte
	writeClipboardImage = func(data []byte) error { got = data; return nil }
	if !a.msgMenu(ev).CopyImage {
		t.Fatal("copy image is not offered on a picture")
	}
	a.messageChoice("!crit", ev, kit.MsgCopyImage)
	if !bytes.Equal(got, pic) || a.toast != "Image copied" {
		t.Fatalf("clipboard contains %d bytes; toast %q", len(got), a.toast)
	}
}

func TestCopyImageMenuRenders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	ev := model.Event{ID: "$pic", Room: room.ID, Kind: model.EventMedia, Sender: a.src.Me().ID,
		Media: []model.Media{{ID: "$pic", Kind: model.MediaImage, Local: pngPicture(), W: 80, H: 60}}}
	src.tl = append(src.tl, ev)
	a.msgRoom, a.msgID = room.ID, ev.ID
	a.msgPop.Open = true
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	if !tt.HasText("Copy image") {
		t.Fatal("image menu omitted Copy image")
	}
	snap(t, "phone-copy-image", tt)
}

func TestCopyImageDoesNotExposeSpoilersOrFiles(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	for _, media := range []model.Media{
		{Kind: model.MediaImage, Spoiler: true, Local: pngPicture()},
		{Kind: model.MediaFile, Local: []byte("a file")},
	} {
		if a.msgMenu(model.Event{Media: []model.Media{media}}).CopyImage {
			t.Fatalf("copy image was offered for %+v", media)
		}
	}
}

func TestAttachmentMenuOffersCopyFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	old := writeFileClipboard
	t.Cleanup(func() { writeFileClipboard = old })
	var paths []string
	var options mygo.ClipboardOptions
	writeFileClipboard = func(data transfer.Data, opts ...mygo.ClipboardOptions) error {
		options = opts[0]
		var err error
		paths, err = data.Files()
		return err
	}
	a, src, room := actApp(t)
	ev := model.Event{ID: "$pdf", Room: room.ID, Kind: model.EventMedia, Sender: a.src.Me().ID,
		Media: []model.Media{{Kind: model.MediaFile, Name: `..\reports/report.pdf`, Secret: "encrypted fixture", Local: []byte("file contents")}}}
	src.tl = append(src.tl, ev)
	a.msgRoom, a.msgID = room.ID, ev.ID
	a.msgPop.Open = true
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	if !tt.HasText("Copy file") {
		t.Fatal("attachment menu omitted Copy file")
	}
	snap(t, "compact-copy-file", tt)
	if err := tt.Click("Copy file"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(paths) != 1 || filepath.Base(paths[0]) != "report.pdf" || !options.Concealed || options.OnRelease == nil {
		t.Fatalf("clipboard paths = %v, concealed = %v", paths, options.Concealed)
	}
	if rel, err := filepath.Rel(cache, paths[0]); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("clipboard file was not staged under the private cache: %q, %v", paths[0], err)
	}
	if b, err := os.ReadFile(paths[0]); err != nil || string(b) != "file contents" {
		t.Fatalf("clipboard file = %q, %v", b, err)
	}
}

func TestFailedFileCopyRemovesItsStagedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	old := writeFileClipboard
	t.Cleanup(func() { writeFileClipboard = old })
	var path string
	writeFileClipboard = func(data transfer.Data, _ ...mygo.ClipboardOptions) error {
		paths, err := data.Files()
		if err != nil || len(paths) != 1 {
			t.Fatalf("clipboard paths = %v, %v", paths, err)
		}
		path = paths[0]
		return errors.New("clipboard unavailable")
	}
	a := testApp()
	ev := model.Event{Kind: model.EventMedia, Media: []model.Media{{Kind: model.MediaFile, Name: "report.pdf", Local: []byte("contents")}}}
	a.messageChoice("!crit", ev, kit.MsgCopyFile)
	if path == "" || a.toast != "Could not copy file: clipboard unavailable" {
		t.Fatalf("staged path = %q, toast = %q", path, a.toast)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged copy survived failed clipboard write: %v", err)
	}
}
