package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/animwebp"
	"slopement/embeds"
	"slopement/format"
	"slopement/kit"
	"slopement/linkpreview"
	"slopement/model"
)

// previewClient is what fetches previews from this device (tests give it
// their own, which may reach the local machine).
func (a *App) previewClient() *linkpreview.Client {
	if a.previewFetcher == nil {
		a.previewFetcher = &linkpreview.Client{}
	}
	return a.previewFetcher
}

// previewState is what the app knows of one link's preview.
type previewState struct {
	asked bool          // requested; asked stays true after a failure: one try per link
	got   bool          // preview metadata has arrived
	card  model.Preview // the card
	gif   tenorGIFState
}

func (a *App) linkCard(ev model.Event, doc *format.Node) *kit.LinkCard {
	return a.previewCard(a.linkPreview(ev, doc))
}

// linkPreview is the shared policy and request path for cards and Tenor GIFs.
// In an encrypted room the preview waits for the user's choice.
func (a *App) linkPreview(ev model.Event, doc *format.Node) (string, *previewState) {
	if !a.prefs.linkPreviews || doc == nil || a.noPreview[ev.ID] {
		return "", nil
	}
	if potentialExternalLink(ev, doc) {
		return "", nil // a shared integration link may be an access link; never fetch its preview
	}
	if r, ok := a.src.Room(ev.Room); ok && r.Encrypted && !a.prefs.previewsE2EE {
		return "", nil
	}
	if a.previewsDirect != a.prefs.previewsDirect {
		// The source of previews changed: what was asked (or failed) before
		// is asked again from the new one.
		a.previewsDirect = a.prefs.previewsDirect
		a.previews = map[string]*previewState{}
	}
	var link string
	for _, l := range embeds.Links(doc, 3) {
		if e := embeds.Classify(l); e.Kind == embeds.Generic {
			link = l
			break
		}
	}
	if link == "" {
		return "", nil
	}
	st := a.previews[link]
	if st == nil {
		st = &previewState{}
		a.previews[link] = st
	}
	if !st.asked {
		a.askPreview(link, st)
		return "", nil
	}
	return link, st
}

func (a *App) previewCard(link string, st *previewState) *kit.LinkCard {
	if st == nil || !st.got || (st.card.Title == "" && st.card.Description == "") {
		return nil
	}
	p := st.card
	card := &kit.LinkCard{URL: link, Site: p.Site, Title: p.Title, Description: p.Description}
	picture := p.Image
	if picture == "" {
		picture = p.GIF // a GIF-only Tenor page still has a first frame
	}
	if picture != "" {
		var still ui.ImageSource
		if picture == p.GIF {
			if poster := a.tenorPosters[tenorPlayerKey(link, picture)]; poster != nil {
				still = poster
			}
		}
		// Share an in-flight rendition fetch, and don't retry a missing
		// image. If only playback was rejected, the still can reload.
		if still == nil && (picture != p.GIF || (st.gif != tenorGIFLoading && st.gif != tenorGIFUnavailable)) {
			still = a.previewStill(link, picture, picture == p.GIF)
		}
		card.Image = kit.MediaSpec{ID: "link:" + link, Kind: kit.MediaImage, W: float32(p.W), H: float32(p.H), Progress: -1,
			Label: p.Title, Still: still}
		if card.Image.W == 0 || card.Image.H == 0 {
			card.Image.W, card.Image.H = 64, 64 // shown small, as the card's thumbnail
		}
	}
	return card
}

func (a *App) previewStillKey(link, picture string) string {
	if !a.prefs.previewsDirect {
		return "preview-still:" + picture
	}
	if share, err := url.Parse(link); err == nil && embeds.IsTenorShare(share) {
		return "tenor-still:" + picture
	}
	return picture
}

// previewStill uses only the selected preview transport, never the regular
// attachment loader (which can follow external redirects). It doesn't
// populate the GIF player cache, even if the metadata omits the image type.
func (a *App) previewStill(link, picture string, rendition bool) ui.ImageSource {
	key := a.previewStillKey(link, picture)
	var load func(func([]byte, error))
	if a.prefs.previewsDirect {
		u, err := url.Parse(picture)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return nil
		}
		share, err := url.Parse(link)
		client := a.previewClient()
		fetch := client.Image
		if err == nil && embeds.IsTenorShare(share) {
			fetch = client.TenorImage
			if embeds.IsTenorGIF(u) {
				fetch = client.TenorGIF // same CDN and redirect checks as playback
			}
		}
		load = func(done func([]byte, error)) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				done(fetch(ctx, picture))
			}()
		}
	} else if strings.HasPrefix(picture, "mxc://") {
		if loader, ok := a.src.(model.PreviewGIFLoader); rendition && ok {
			// The first frame must remain reloadable at the same byte
			// budget as the original rendition. It still decodes as a still.
			load = func(done func([]byte, error)) { loader.LoadPreviewGIF(picture, done) }
		} else if loader, ok := a.src.(model.PreviewImageLoader); ok {
			load = func(done func([]byte, error)) { loader.LoadPreviewImage(picture, done) }
		}
	}
	if load == nil {
		return nil
	}
	if b := a.stills[key]; b != nil {
		return b
	}
	if a.runUI == nil || a.stillBusy[key] {
		return nil
	}
	a.stillBusy[key] = true
	runUI := a.runUI
	load(func(data []byte, err error) {
		if err != nil {
			return
		}
		bmp := decodePreviewStill(data)
		if bmp == nil {
			return
		}
		runUI(func() {
			if !a.detached && a.stills[key] == nil {
				a.keepStill(key, bmp)
			}
		})
	})
	return nil
}

func decodePreviewStill(data []byte) *ui.Bitmap {
	const pixelLimit = 4 << 20
	if animwebp.Animated(data) {
		first, err := animwebp.FirstFrameWithin(data, pixelLimit)
		if err != nil {
			return nil
		}
		var buf bytes.Buffer
		if png.Encode(&buf, first) != nil {
			return nil
		}
		data = buf.Bytes()
	} else {
		// Scaling happens after decoding. Check the dimensions first.
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > pixelLimit {
			return nil
		}
	}
	// The stock bitmap decoder reads only the first frame of a GIF.
	bmp, _ := ui.DecodeBitmapScaled(data, stillSide)
	return bmp
}

// askPreview requests a link's preview from the source, once; the answer
// comes back through the window.
func (a *App) askPreview(link string, st *previewState) {
	st.asked = true
	if a.runUI == nil {
		return
	}
	runUI := a.runUI
	if a.prefs.previewsDirect {
		// "Fetch previews from this device": the page is fetched here, not by
		// the homeserver, so no link goes to the homeserver and the site sees
		// this device's address. Private addresses are never fetched.
		client := a.previewClient()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			p, err := client.Fetch(ctx, link)
			runUI(func() {
				if err == nil {
					st.card, st.got = p, true
				}
			})
		}()
		return
	}
	pv, ok := a.src.(model.Previewer)
	if !ok {
		return
	}
	pv.LinkPreview(link, func(p model.Preview, err error) {
		runUI(func() {
			if err == nil {
				st.card, st.got = p, true
			}
		})
	})
}
