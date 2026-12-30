package app

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"

	"github.com/egoist/mygo"

	"slopement/kit"
	"slopement/model"
)

var writeClipboardImage = mygo.Clipboard.WriteImage

func (a *App) copyableAttachment(ev model.Event) (model.Media, bool) {
	if ev.Pending || ev.Failed || ev.Uploading || len(ev.Media) != 1 {
		return model.Media{}, false
	}
	m := ev.Media[0]
	if m.Spoiler || m.Size > maxFile {
		return model.Media{}, false
	}
	if len(m.Local) > 0 || strings.HasPrefix(m.URL, "https://") {
		return m, true
	}
	_, canLoad := a.src.(model.MediaLoader)
	return m, canLoad && strings.HasPrefix(m.URL, "mxc://")
}

func copyAsImage(m model.Media) bool {
	return m.Kind == model.MediaImage || m.Kind == model.MediaSticker
}

func (a *App) copyAttachment(ev model.Event, image bool) {
	m, ok := a.copyableAttachment(ev)
	if !ok || image != copyAsImage(m) || (!image && kit.PhoneOS()) {
		return
	}
	a.copyMedia(m, image)
}

// pictureCopier is the viewer's Copy image for a picture, nil for what is not
// a still picture or has no bytes to get.
func (a *App) pictureCopier(m model.Media) func() {
	if !copyAsImage(m) || m.Size > maxFile {
		return nil
	}
	if len(m.Local) == 0 && (m.URL == "" || a.mediaBytes(m) == nil) {
		return nil
	}
	return func() { a.copyMedia(m, true) }
}

// copyMedia gets a medium's bytes and puts them on the clipboard, as a picture
// or as a file.
func (a *App) copyMedia(m model.Media, image bool) {
	kind := "file"
	if image {
		kind = "image"
	}
	finish := func(data []byte, err error) {
		var publish func() error
		var cleanup func()
		if err == nil {
			if image {
				data, err = clipboardPNG(data)
				publish = func() error { return writeClipboardImage(data) }
			} else {
				publish, cleanup, err = stageClipboardFile(m, data)
			}
		}
		a.later(func() {
			if a.detached {
				if cleanup != nil {
					cleanup()
				}
				return
			}
			if err == nil {
				err = publish()
			}
			if err != nil {
				if cleanup != nil {
					cleanup()
				}
				a.toast = "Could not copy " + kind + ": " + err.Error()
			} else if image {
				a.toast = "Image copied"
			} else {
				a.toast = "File copied"
			}
		})
	}
	if len(m.Local) > 0 {
		if a.runUI == nil {
			finish(m.Local, nil)
		} else {
			go finish(m.Local, nil)
		}
		return
	}
	a.mediaBytes(m)(finish)
}

func clipboardPNG(data []byte) ([]byte, error) {
	if len(data) > webSaveLimit {
		return nil, errors.New("image is too large")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	const maxPixels = 16 << 20
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return nil, errors.New("image is too large")
	}
	if kind == "png" {
		return data, nil // WriteImage validates PNG before publishing it.
	}
	pic, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = png.Encode(&out, pic)
	return out.Bytes(), err
}
