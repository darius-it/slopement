package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/embeds"
	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

const (
	quoteThumbSide     = 96 // 32 DIP at up to 3× scale
	quoteThumbBytes    = 8 << 20
	quoteThumbLimit    = 64
	quoteThumbParallel = 4
	quoteThumbRetry    = 30 * time.Second
)

type quoteThumbKey struct {
	url, secret string
	local       string // room/event identity of pending bytes
}

type quoteThumbResult struct {
	image   *ui.Bitmap
	retryAt time.Time // only temporary failures expire before LRU eviction
}

type quoteThumbCache struct {
	images map[quoteThumbKey]quoteThumbResult
	lru    []quoteThumbKey
	busy   map[quoteThumbKey]bool
}

func (a *App) quotePicture(q *kit.Quote, ev model.Event, doc *format.Node) {
	if ev.Kind == model.EventUndecryptable || ev.Kind == model.EventSystem || potentialEtherpadLink(ev, doc) {
		return
	}
	for _, m := range ev.Media {
		if m.Spoiler {
			continue // a quote must never reveal a hidden attachment
		}
		label, fallback := "image", "Image"
		name, url := m.Name, m.URL
		switch m.Kind {
		case model.MediaImage:
			if m.Sticker {
				label, fallback = "sticker", "Sticker"
			}
		case model.MediaSticker:
			label, fallback = "sticker", "Sticker"
		case model.MediaGIF:
			label, fallback = "GIF", "GIF"
			if strings.HasPrefix(m.Mime, "video/") {
				if !strings.HasPrefix(m.Thumb, "mxc://") || m.Secret != "" {
					continue // no video decode just to draw a reply
				}
				m = model.Media{URL: m.Thumb}
			}
		default:
			continue
		}
		if len(m.Local) == 0 && !strings.HasPrefix(m.URL, "mxc://") {
			continue
		}
		q.MediaLabel = label
		if body := strings.TrimSpace(q.Body); body == "" || body == name || body == url {
			q.Body = fallback
		}
		if bmp := a.quoteStill(ev, m); bmp != nil {
			q.Thumbnail = bmp
		}
		return
	}
	if len(ev.Media) != 0 {
		return // attachment messages do not need an unrelated link's picture
	}
	// Reuse a preview that was already loaded for its original message. A
	// quote alone never submits a URL to the homeserver or a third party.
	if !a.previewAllowed(ev) {
		return
	}
	soleLink := embeds.SoleLink(doc)
	bareLink := soleLink != "" && soleLink == strings.TrimSpace(q.Body)
	if e, ok := embeds.SoleMedia(doc); ok && a.prefs.gifPreviews && embeds.IsGIF(e.MediaURL) && a.pick != nil {
		if bmp := a.pick.CachedGIFStill(e.MediaURL); bmp != nil {
			q.Thumbnail, q.MediaLabel = bmp, "GIF"
			if bareLink {
				q.Body = "GIF"
			}
			return
		}
	}
	link := a.previewLink(ev, doc)
	if link == "" || a.previewsDirect != a.prefs.previewsDirect {
		return
	}
	st := a.previews[link]
	if st == nil || !st.got {
		return
	}
	gif := st.card.GIF
	if a.prefs.gifPreviews && gif != "" && link == soleLink {
		if bmp := a.tenorPosters[tenorPlayerKey(link, gif)]; bmp != nil {
			q.Thumbnail, q.MediaLabel = bmp, "GIF"
			if bareLink {
				q.Body = "GIF"
			}
			return
		}
	}
	// GIF playback may be disabled while link cards still show cached art.
	if bmp := a.cachedPreviewCardStill(link, previewCardPicture(st.card), gif); bmp != nil {
		q.Thumbnail, q.MediaLabel = bmp, "link preview"
		if st.card.Title != "" && bareLink && soleLink == link {
			q.Body = st.card.Title
		}
	}
}

func (a *App) quoteStill(ev model.Event, m model.Media) *ui.Bitmap {
	cache := &a.quoteThumbs
	key := quoteThumbKey{url: m.URL, secret: m.Secret}
	if len(m.Local) > 0 {
		key.local = ev.Room + "\x00" + ev.ID
	}
	if result, ok := cache.images[key]; ok && (result.retryAt.IsZero() || a.now.Before(result.retryAt)) {
		i := slices.Index(cache.lru, key)
		copy(cache.lru[i:], cache.lru[i+1:])
		cache.lru[len(cache.lru)-1] = key
		return result.image
	}
	if a.runUI == nil || a.detached || cache.busy[key] || len(cache.busy) >= quoteThumbParallel {
		return nil
	}
	loader, canLoad := a.src.(model.ReplyThumbnailLoader)
	if len(m.Local) == 0 && (!canLoad || (m.Secret != "" && m.Size > quoteThumbBytes)) {
		return nil
	}
	if cache.busy == nil {
		cache.busy = make(map[quoteThumbKey]bool)
		cache.images = make(map[quoteThumbKey]quoteThumbResult)
	}
	if i := slices.Index(cache.lru, key); i >= 0 {
		cache.lru = slices.Delete(cache.lru, i, i+1)
		delete(cache.images, key)
	}
	cache.busy[key] = true
	runUI := a.runUI
	finish := func(data []byte, err error) {
		var bmp *ui.Bitmap
		if err == nil && len(data) <= quoteThumbBytes {
			bmp = decodePreviewStillAt(data, quoteThumbSide)
		}
		runUI(func() {
			delete(cache.busy, key)
			if a.detached {
				return
			}
			result := quoteThumbResult{image: bmp}
			if err != nil && !errors.Is(err, model.ErrReplyThumbnailUnavailable) {
				// Let a later render retry, without starting a retry timer or
				// causing immediate requests on consecutive frames.
				result.retryAt = time.Now().Add(quoteThumbRetry)
			}
			cache.images[key] = result
			cache.lru = append(cache.lru, key)
			if len(cache.lru) > quoteThumbLimit {
				delete(cache.images, cache.lru[0])
				cache.lru = slices.Delete(cache.lru, 0, 1)
			}
		})
	}
	if len(m.Local) > 0 {
		go finish(m.Local, nil)
	} else {
		// Encrypted originals need their own key and cannot go through the
		// homeserver's thumbnail endpoint. The quote loader never redirects.
		m.Square = 0
		if m.Secret == "" {
			m.Square = quoteThumbSide
		}
		loader.LoadReplyThumbnail(m, quoteThumbBytes, finish)
	}
	return nil
}
