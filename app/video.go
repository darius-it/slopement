package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"slopement/kit"
	"slopement/model"
)

type playingVideo struct {
	id      string
	player  *ui.VideoPlayer
	message string
}

func (a *App) closeInlineVideo() {
	if v := a.playingVideo; v != nil {
		a.playingVideo = nil
		if v.player != nil {
			v.player.Close()
		}
	}
}

func (a *App) videoTile(spec *kit.MediaSpec, m model.Media) {
	spec.Kind = kit.MediaVideo
	if strings.HasPrefix(m.Thumb, "mxc://") {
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
}

func (a *App) startInlineVideo(key string, m model.Media) {
	a.closeInlineVideo()
	a.inlineVideoSeen = true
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
