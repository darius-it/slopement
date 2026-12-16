package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/draw"
	"image/gif"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/embeds"
	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

// timelinePreview keeps the generic card until a sole Tenor link has an
// actual GIF player. A failed rendition leaves the original link and card.
func (a *App) timelinePreview(ev model.Event, doc *format.Node) (*kit.LinkCard, []kit.MediaSpec) {
	link, st := a.linkPreview(ev, doc)
	if st != nil && st.got && a.prefs.gifPreviews && link == embeds.SoleLink(doc) {
		if u, err := url.Parse(link); err == nil && embeds.IsTenorShare(u) {
			if m, ok := a.tenorMedia(ev, link, st); ok {
				return nil, []kit.MediaSpec{m}
			}
		}
	}
	return a.previewCard(link, st), nil
}

func tenorPlayerKey(link, rendition string) string {
	return "tenor:" + link + "\x00" + rendition
}

type tenorGIFState uint8

const (
	tenorGIFIdle tenorGIFState = iota // a successful player can reload after eviction
	tenorGIFLoading
	tenorGIFStillOnly
	tenorGIFUnavailable
)

func (a *App) tenorMedia(ev model.Event, link string, st *previewState) (kit.MediaSpec, bool) {
	gifURL := st.card.GIF
	if gifURL == "" || a.runUI == nil {
		return kit.MediaSpec{}, false
	}

	var name string
	var load func(func([]byte, error))
	if a.prefs.previewsDirect {
		u, err := url.Parse(gifURL)
		if err != nil || !embeds.IsTenorGIF(u) {
			return kit.MediaSpec{}, false
		}
		client := a.previewClient()
		name = mediaFileName(model.Media{URL: gifURL, Mime: "image/gif"})
		load = func(done func([]byte, error)) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				done(client.TenorGIF(ctx, gifURL))
			}()
		}
	} else if loader, ok := a.src.(model.PreviewGIFLoader); ok && strings.HasPrefix(gifURL, "mxc://") && gifURL == st.card.Image {
		name = "tenor.gif"
		load = func(done func([]byte, error)) {
			loader.LoadPreviewGIF(gifURL, done)
		}
	} else {
		return kit.MediaSpec{}, false
	}

	// Keep the player with the preview that requested it, separate from
	// ordinary GIF links, which use the picker.
	key := tenorPlayerKey(link, gifURL)
	if pl := a.gifs[key]; pl != nil && a.tenorPosters[key] != nil {
		w, h := pl.Size()
		return kit.MediaSpec{ID: ev.ID + ":media", Kind: kit.MediaGIF, W: float32(w), H: float32(h),
			Progress: -1, Label: "GIF", Paused: !a.prefs.gifAutoplay, Player: pl, Still: a.tenorPosters[key], VisibleGIF: true,
			Save: func() { a.saveLoaded(name, load) }}, true
	}
	if st.gif != tenorGIFIdle {
		return kit.MediaSpec{}, false
	}
	st.gif = tenorGIFLoading
	runUI := a.runUI
	stillKey := a.previewStillKey(link, gifURL)
	load(func(data []byte, err error) {
		var pl *ui.VideoPlayer
		var still *ui.Bitmap
		if err == nil {
			pl, still = newTenorPlayer(data)
			if pl == nil {
				still = decodePreviewStill(data)
			}
		}
		runUI(func() {
			// Ignore a result from the old preview mode after switching.
			if a.detached || a.previews[link] != st {
				return
			}
			if pl == nil {
				st.gif = tenorGIFUnavailable
				if still != nil || a.stills[stillKey] != nil {
					st.gif = tenorGIFStillOnly
					if a.stills[stillKey] == nil {
						a.keepStill(stillKey, still)
					}
				}
				return
			}
			st.gif = tenorGIFIdle
			if a.tenorPosters == nil {
				a.tenorPosters = make(map[string]*ui.Bitmap)
			}
			a.tenorPosters[key] = still
			a.keepPlayer(key, pl)
		})
	})
	return kit.MediaSpec{}, false
}

const (
	tenorCanvasSide = 640     // bounds compositing and the player's RGBA buffers
	tenorFrameLimit = 160     // bounds frame and color-table overhead
	tenorPixelLimit = 4 << 20 // aggregate paletted pixels retained by DecodeAll
)

func newTenorPlayer(data []byte) (*ui.VideoPlayer, *ui.Bitmap) {
	if !boundedGIF(data, tenorFrameLimit, tenorPixelLimit) {
		return nil, nil
	}
	d, err := ui.NewGIFDecoder(data)
	if err != nil {
		return nil, nil
	}
	// Take an immutable poster from the very same composited first frame.
	// The decoder reuses its canvas when playing, so the poster needs a copy.
	f, err := d.Next()
	if err != nil {
		return nil, nil
	}
	poster := image.NewRGBA(f.Image.Bounds())
	draw.Draw(poster, poster.Bounds(), f.Image, f.Image.Bounds().Min, draw.Src)
	if d.Rewind() != nil {
		return nil, nil
	}
	pl, err := ui.NewVideoPlayer(d)
	if err != nil {
		return nil, nil
	}
	pl.Pause()
	return pl.SetLoop(true).SetMuted(true), ui.NewBitmap(poster)
}

// boundedGIF checks the GIF block framing before DecodeAll allocates any
// frame rasters. Skip palettes and length-prefixed sub-blocks without ever
// inflating LZW data. DecodeAll remains responsible for decoding and validating
// the pixels. A structure we cannot size safely stays a website card.
func boundedGIF(data []byte, maxFrames, maxPixels int) bool {
	if len(data) < 13 || len(data) > gifMaxBytes {
		return false
	}
	cfg, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > tenorCanvasSide || cfg.Height > tenorCanvasSide {
		return false
	}
	colorTableSize := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (1 + (flags & 7))
	}
	i := 13 + colorTableSize(data[10])
	skipBlocks := func() bool {
		for i < len(data) {
			n := int(data[i])
			i += 1 + n
			if n == 0 {
				return true
			}
		}
		return false
	}
	frames, pixels := 0, 0
	for i < len(data) {
		tag := data[i]
		i++
		switch tag {
		case 0x3b: // trailer (DecodeAll stops here too)
			return frames > 0
		case 0x21: // extension
			if i == len(data) {
				return false
			}
			kind := data[i]
			i++
			switch kind {
			case 0xf9: // graphic control: fixed-size block and terminator
				if len(data)-i < 6 || data[i] != 4 || data[i+5] != 0 {
					return false
				}
				i += 6
				continue
			case 0xff: // application: its header, then sub-blocks
				if i == len(data) {
					return false
				}
				i += 1 + int(data[i])
			case 0xfe: // comment: only sub-blocks
			default:
				return false // don't guess an extension's framing
			}
		case 0x2c: // image descriptor
			if len(data)-i < 9 {
				return false
			}
			x := int(binary.LittleEndian.Uint16(data[i:]))
			y := int(binary.LittleEndian.Uint16(data[i+2:]))
			w := int(binary.LittleEndian.Uint16(data[i+4:]))
			h := int(binary.LittleEndian.Uint16(data[i+6:]))
			if w == 0 || h == 0 || x+w > cfg.Width || y+h > cfg.Height {
				return false
			}
			frames++
			pixels += w * h
			if frames > maxFrames || pixels > maxPixels {
				return false
			}
			i += 9 + colorTableSize(data[i+8]) + 1 // plus LZW code size
		default:
			return false
		}
		if !skipBlocks() {
			return false
		}
	}
	return false
}
