package app

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"slopement/kit"
	"slopement/model"
)

type playingVideo struct {
	id            string
	player        *ui.VideoPlayer
	message       string
	fullscreen    bool
	windowOwned   bool // restore only fullscreen that the video requested
	windowEntered bool // native transitions can be asynchronous
}

const (
	videoPosterLimit = 8 << 20 // bytes per attachment, including local drafts
	videoPosterSlots = 3
)

type videoPosterKey struct {
	tile, url, secret string
	local             *byte
}

func posterKey(tile string, m model.Media) videoPosterKey {
	k := videoPosterKey{tile: tile, url: m.URL, secret: m.Secret}
	if len(m.Local) != 0 {
		k.local = &m.Local[0]
	}
	return k
}

type videoPoster struct {
	player   *ui.VideoPlayer
	seen     bool
	obsolete atomic.Bool // the worker can skip decode after the tile leaves
}

func (a *App) showVideoPosters() bool {
	return !a.detached && !a.viewer && a.view == viewRoom && (!a.narrow || a.pushed)
}

func (a *App) sweepVideoPosters(all bool) (removed bool) {
	for key, poster := range a.videoPosters {
		if all || !poster.seen {
			delete(a.videoPosters, key)
			poster.obsolete.Store(true)
			if poster.player != nil {
				poster.player.Close()
				a.posterSlots--
			}
			removed = true
		}
		poster.seen = false
	}
	return removed
}

func (a *App) closeInlineVideo() {
	if v := a.playingVideo; v != nil {
		a.setVideoFullscreen(v, false)
		a.playingVideo = nil
		if v.player != nil {
			v.player.Close()
		}
	}
}

func (a *App) setVideoFullscreen(v *playingVideo, open bool) {
	if a.playingVideo != v || v.fullscreen == open {
		return
	}
	if open {
		a.cancelPendingRoomVisits()
	}
	v.fullscreen = open
	if open {
		if a.win != nil && !kit.PhoneOS() && !a.win.IsFullScreen() {
			v.windowOwned = true
			a.win.Update(func() {
				if a.playingVideo == v && v.fullscreen && v.windowOwned {
					a.win.SetFullScreen(true)
				}
			})
		}
	} else if v.windowOwned {
		v.windowOwned, v.windowEntered = false, false
		a.win.Update(func() { a.win.SetFullScreen(false) })
	}
}

func (a *App) syncVideoFullscreen() {
	if v := a.playingVideo; v != nil && v.windowOwned {
		// The OS can leave fullscreen independently (e.g. its title bar).
		if a.win.IsFullScreen() {
			v.windowEntered = true
		} else if v.windowEntered {
			v.fullscreen, v.windowOwned, v.windowEntered = false, false, false
		}
	}
}

func (a *App) videoFullscreenView(c *ui.Context) {
	if v := a.playingVideo; v != nil && v.fullscreen && v.player != nil {
		kit.FullscreenVideo(c.Key("fullscreen:"+v.id), v.player, func() {
			a.setVideoFullscreen(v, false)
		})
	}
}

func (a *App) videoTile(spec *kit.MediaSpec, m model.Media) {
	spec.Kind = kit.MediaVideo
	hasThumb := strings.HasPrefix(m.Thumb, "mxc://")
	if hasThumb {
		spec.Still = a.still(model.Media{Kind: model.MediaImage, URL: m.Thumb})
	}
	if spec.W <= 0 || spec.H <= 0 {
		spec.W, spec.H = 16, 9
	}
	if m.Length > 0 {
		seconds := int(m.Length / time.Second)
		spec.Duration = fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
	}
	key := spec.ID
	spec.Video = &kit.InlineVideo{
		Current: func(visible bool) (bool, *ui.VideoPlayer, string) {
			if v := a.playingVideo; v != nil && v.id == key {
				a.inlineVideoSeen = a.inlineVideoSeen || visible
				return true, v.player, v.message
			}
			return false, nil, ""
		},
		Start: func() { a.startInlineVideo(key, m) },
	}
	if v := a.playingVideo; v != nil && v.id == key {
		spec.Video.Expanded = v.fullscreen
		spec.Video.Expand = func() { a.setVideoFullscreen(v, true) }
	}
	// A direct video link is only opened on Play. Only speculate on
	// bounded local/Matrix attachments, never unknown-size downloads.
	local := len(m.Local) > 0
	if !hasThumb && (local && len(m.Local) <= videoPosterLimit ||
		!local && strings.HasPrefix(m.URL, "mxc://") && m.Size > 0 && m.Size <= videoPosterLimit) {
		spec.Video.Poster = func() *ui.VideoPlayer { return a.firstVideoFrame(posterKey(key, m), m) }
	}
}

func (a *App) firstVideoFrame(key videoPosterKey, m model.Media) *ui.VideoPlayer {
	runUI := a.runUI
	if runUI == nil || !a.showVideoPosters() {
		return nil
	}
	if p := a.videoPosters[key]; p != nil {
		p.seen = true
		if p.player != nil && p.player.Err() != nil {
			p.player.Close()
			p.player = nil // keep the placeholder until this tile leaves view
			a.posterSlots--
		}
		return p.player
	}
	if len(a.videoPosters) >= videoPosterSlots || a.posterSlots >= videoPosterSlots {
		return nil
	}
	loader, canLoad := a.src.(model.BoundedMediaLoader)
	if len(m.Local) == 0 && !canLoad {
		return nil
	}
	poster := &videoPoster{seen: true}
	if a.videoPosters == nil {
		a.videoPosters = make(map[videoPosterKey]*videoPoster)
	}
	a.videoPosters[key] = poster
	a.posterSlots++
	finish := func(data []byte, err error) {
		go func() {
			var player *ui.VideoPlayer
			if err == nil && len(data) > 0 && len(data) <= videoPosterLimit && !poster.obsolete.Load() {
				player, _ = video.OpenData(data)
			}
			runUI(func() {
				if player == nil || a.videoPosters[key] != poster {
					if player != nil {
						player.Close()
					}
					a.posterSlots--
					return
				}
				player.SetMuted(true)
				player.Pause()
				poster.player = player
			})
		}()
	}
	if len(m.Local) != 0 {
		finish(m.Local, nil)
	} else {
		loader.LoadMediaBounded(m, videoPosterLimit, finish)
	}
	return nil
}

func (a *App) startInlineVideo(key string, m model.Media) {
	a.closeInlineVideo()
	a.inlineVideoSeen = true
	pk := posterKey(key, m)
	if p := a.videoPosters[pk]; p != nil {
		delete(a.videoPosters, pk)
		p.obsolete.Store(true)
		if player := p.player; player != nil {
			a.posterSlots--
			if player.Err() == nil {
				player.SetMuted(false)
				player.Play()
				a.playingVideo = &playingVideo{id: key, player: player}
				return
			}
			player.Close()
		}
	}
	v := &playingVideo{id: key, message: "Loading video…"}
	a.playingVideo = v
	finish := func(p *ui.VideoPlayer, err error) {
		a.later(func() {
			if a.detached || a.playingVideo != v {
				if p != nil {
					p.Close()
				}
				return
			}
			v.player, v.message = p, ""
			if err != nil {
				v.message = "Could not play this video."
			}
		})
	}
	if a.runUI == nil { // Headless renderers have no UI dispatcher for native results.
		return
	}
	if strings.HasPrefix(m.URL, "https://") || strings.HasPrefix(m.URL, "http://") {
		go func() { p, err := video.OpenURL(m.URL); finish(p, err) }()
	} else if m.Size > webSaveLimit {
		v.message = "This video is too large to play here. Use Download to save it."
	} else {
		load := a.mediaBytes(m)
		if loader, ok := a.src.(model.BoundedMediaLoader); ok && m.URL != "" {
			load = func(done func([]byte, error)) { loader.LoadMediaBounded(m, webSaveLimit, done) }
		}
		if len(m.Local) != 0 {
			load = func(done func([]byte, error)) { done(m.Local, nil) }
		}
		if load == nil {
			v.message = "Video unavailable on this account."
		} else {
			load(func(data []byte, err error) {
				if err != nil || len(data) > webSaveLimit {
					finish(nil, fmt.Errorf("video download failed or exceeded playback limit"))
					return
				}
				go func() { p, err := video.OpenData(data); finish(p, err) }()
			})
		}
	}
}
