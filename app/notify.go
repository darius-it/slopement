package app

import (
	"bytes"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/image/draw"

	"slopement/model"
)

// Desktop notifications: the source tells of messages that may notify
// (model.Notifier); the app shows one unless the user turned them off, the
// window is in front with the conversation on screen, or it is a mention
// of them when mentions are off. One notification per room (a later one
// replaces the last), grouped by room; a click opens the room.

// systemSound says the banner itself carries the sound. On macOS the app's own
// chime is not heard once the app is in the background, while the system plays
// a notification's sound whatever the app is doing (and keeps it quiet in a
// Focus). A variable, so tests try both.
var systemSound = runtime.GOOS == "darwin"

// showNotification puts a notification on screen: the system's, off the UI
// thread (the first asks the user for permission and waits for the answer).
// One that should have sounded and was refused chimes instead.
// A variable, so tests see what would be shown.
var showNotification = func(opts mygo.NotificationOptions) {
	if !mygo.NotificationsSupported() {
		return
	}
	go func() {
		err := mygo.NewNotification(opts).Show()
		if err != nil && !opts.Silent {
			playChime()
		}
	}()
}

// listenForNotices has the source tell the app of messages that may notify.
func (a *App) listenForNotices() {
	if ns, ok := a.src.(model.Notifier); ok {
		ns.OnNotify(a.notice)
	}
}

// notice decides on one message that may notify. UI thread.
func (a *App) notice(n model.Notice) {
	switch {
	case a.detached || (!a.prefs.notifyDesktop && !a.prefs.notifySound):
		return
	case n.Mention && !n.DM && !a.prefs.notifyMentions:
		return
	case a.focused && a.noticeConversationShown(n):
		return
	}
	// "Sound" is its own switch: with or without the banner.
	bannerSounds := systemSound && a.prefs.notifyDesktop && a.prefs.notifySound
	if a.prefs.notifyDesktop {
		a.desktopNotice(n, !bannerSounds, runtime.GOOS == "linux")
	}
	if a.prefs.notifySound && !bannerSounds {
		playChime()
	}
}

// desktopNotice waits briefly for the Linux notification thumbnail. All
// pending lookups are decided on the UI thread so a late result cannot
// replace a newer notification for that room.
func (a *App) desktopNotice(n model.Notice, silent, images bool) {
	opts := mygo.NotificationOptions{ID: n.Room, Group: n.Room, Title: n.Title, Body: n.Body, Silent: silent}
	delete(a.noticeImages, n.Room)
	loader, ok := a.src.(model.NotificationThumbnailer)
	if !images || !ok || a.runUI == nil {
		showNotification(opts)
		return
	}
	url := ""
	if n.DM {
		if p, ok := a.src.Person(n.Sender); ok {
			url = p.Avatar
		}
	} else if r, ok := a.src.Room(n.Room); ok {
		url = r.Avatar
		if url == "" {
			if cm, ok := a.communityOf(r.Community); ok {
				url = cm.Avatar
			}
		}
	}
	if !strings.HasPrefix(url, "mxc://") {
		showNotification(opts)
		return
	}
	if a.noticeImages == nil {
		a.noticeImages = make(map[string]uint64)
	}
	a.noticeImageID++
	id := a.noticeImageID
	a.noticeImages[n.Room] = id
	run := a.runUI
	loader.NotificationThumbnail(url, func(data []byte) {
		// Matrix calls back from its download worker (or with nil on early failure).
		banner := opts
		banner.Image = notificationStill(data)
		run(func() {
			if a.noticeImages[n.Room] != id {
				return
			}
			delete(a.noticeImages, n.Room)
			if !a.detached && a.prefs.notifyDesktop {
				showNotification(banner)
			}
		})
	})
}

// notificationStill hands MyGo only our own small PNG: its Linux backend
// decodes the input before scaling. Check dimensions before decoding pixels.
func notificationStill(data []byte) []byte {
	const (
		maxBytes = 2 << 20
		maxSide  = 1024 // the server was asked for a 96 px thumbnail
		outSide  = 256
	)
	if len(data) == 0 || len(data) > maxBytes {
		return nil
	}
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	// Allow only these decoders. WebP's dimension check does not bound
	// its decoder allocations, so fall back to text without decoding it.
	switch http.DetectContentType(data) {
	case "image/png":
		config, decode = png.DecodeConfig, png.Decode
	case "image/jpeg":
		config, decode = jpeg.DecodeConfig, jpeg.Decode
	case "image/gif":
		config, decode = gif.DecodeConfig, gif.Decode // first frame only
	default:
		return nil
	}
	bounded := func(w, h int) bool { return w > 0 && h > 0 && w <= maxSide && h <= maxSide }
	cfg, err := config(bytes.NewReader(data))
	if err != nil || !bounded(cfg.Width, cfg.Height) {
		return nil
	}
	pic, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	bounds := pic.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if !bounded(w, h) {
		return nil
	}
	if side := max(w, h); side > outSide {
		w, h = max(1, w*outSide/side), max(1, h*outSide/side)
	}
	// Normalize to 8-bit pixels before re-encoding, dropping source metadata.
	still := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(still, still.Bounds(), pic, bounds, draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, still); err != nil {
		return nil
	}
	return out.Bytes()
}

// noticeConversationShown checks presentation, not whether a particular row
// is clipped or scrolled out of view.
func (a *App) noticeConversationShown(n model.Notice) bool {
	// Compact Back retains the selection; the viewer and Inbox cover it.
	if a.view != viewRoom || a.room != n.Room || (a.narrow && !a.pushed) || a.viewer || a.unreadPopup.open {
		return false
	}
	if !a.threadsOn() || n.ThreadRoot == "" {
		return true // this notice belongs to the main timeline
	}
	return a.panel == panelThread && a.thread.Room == n.Room && a.thread.Root == n.ThreadRoot
}

// OpenFromNotification opens the room a notification was about (its ID):
// the host calls it when the user clicks one.
func (a *App) OpenFromNotification(id string) {
	if _, ok := a.src.Room(id); ok {
		a.community = ""
		a.open(id)
	}
}
