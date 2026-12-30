package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"slopement/model"
)

// Desktop notifications: the source tells of messages that may notify
// (model.Notifier); the app shows one unless the user turned them off, the
// window is in front with the conversation on screen, or it is a mention
// of them when mentions are off. Each delivered banner can take the user to
// its own message. Group stacks a room's banners on macOS; it does not
// replace the room's previous banner as a shared ID would.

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
	opts := mygo.NotificationOptions{Title: n.Title, Body: n.Body, Silent: silent}
	if account := a.src.Me().ID; account != "" && n.Room != "" {
		// MyGo returns only the ID on click, even if this App is gone.
		opts.Group = notificationPrefix + notificationPart(account) + "." + notificationPart(n.Room)
		opts.ID = opts.Group + "." + notificationPart(n.Event)
	}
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

const notificationPrefix = "slopement-notice-v1:"

func notificationPart(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func readNotificationPart(s string) (string, bool) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return string(decoded), err == nil && notificationPart(string(decoded)) == s
}

// NotificationOwner reads only the account envelope. The host checks that
// it is a saved account before handing the ID to that account's app.
func NotificationOwner(id string) (string, bool) {
	if !strings.HasPrefix(id, notificationPrefix) || len(id) > 4096 {
		return "", false
	}
	owner, _, cut := strings.Cut(id[len(notificationPrefix):], ".")
	account, ok := readNotificationPart(owner)
	return account, cut && ok && strings.HasPrefix(account, "@")
}

type notificationTarget struct{ room, event string }

func readNotificationTarget(id, account string) (notificationTarget, bool) {
	if owner, ok := NotificationOwner(id); !ok || owner != account {
		return notificationTarget{}, false
	}
	parts := strings.Split(id[len(notificationPrefix):], ".")
	if len(parts) != 3 {
		return notificationTarget{}, false
	}
	room, roomOK := readNotificationPart(parts[1])
	event, eventOK := readNotificationPart(parts[2])
	// The decoded room ID is opaque, including embedded slashes.
	return notificationTarget{room, event}, roomOK && len(room) >= 2 && len(room) <= 255 && room[0] == '!' &&
		eventOK && (event == "" || strings.HasPrefix(event, "$"))
}

// NotificationForAccount validates a click after the host binds it to a
// saved account. It does not look up the target in another account's rooms.
func NotificationForAccount(id, account string) bool {
	_, ok := readNotificationTarget(id, account)
	return account != "" && ok
}

type notificationOrigin struct {
	pl        place
	phoneTab  int
	pushed    bool
	phonePath string
	jump      time.Time
	panel     panel
	thread    string
	switcher  bool
	help      bool
	viewer    bool
	inbox     bool
	share     bool
	modal     uint64
	search    string
}

func (a *App) notificationOrigin() notificationOrigin {
	o := notificationOrigin{pl: a.here(), phoneTab: a.phoneTab, pushed: a.pushed,
		jump: a.jumpSince, panel: a.panel, thread: a.thread.Root, switcher: a.switcher.Open, help: a.keyboardHelp,
		viewer: a.viewer, inbox: a.unreadPopup.open, share: a.shareDlg.Sheet.Open, modal: a.modals.Opened()}
	if a.view == viewSearch {
		o.search = a.srch.Text
	}
	if a.phoneNav != nil {
		o.phonePath = a.phoneNav.Path()
	} else if o.pushed {
		o.phonePath = pathRoom
	} else {
		o.phonePath = pathLists
	}
	return o
}

type notificationVisit struct {
	target    notificationTarget
	origin    notificationOrigin
	deadline  time.Time
	armedAt   time.Time
	scanGen   uint64
	scanned   bool
	scheduled bool
	kind      messageVisitKind
}

type messageVisitKind uint8

const (
	visitExternal messageVisitKind = iota // notification or Matrix message link
	visitSearch
	visitFind
)

// OpenFromNotification queues a click on this account without acknowledging it.
func (a *App) OpenFromNotification(id string) {
	a.OpenNotificationUntil(id, time.Now().Add(jumpSeek))
}

// OpenNotificationUntil keeps the original click's deadline across unlock.
func (a *App) OpenNotificationUntil(id string, deadline time.Time) {
	to, ok := readNotificationTarget(id, a.src.Me().ID)
	if !ok || a.detached || !time.Now().Before(deadline) {
		return
	}
	a.queueMessageVisit(to, deadline)
}

func (a *App) queueMessageVisit(to notificationTarget, deadline time.Time) {
	a.unreadLatest = unreadLatestHandoff{} // this is a newer, passive intent
	a.noticeVisit = &notificationVisit{target: to, origin: a.notificationOrigin(), deadline: deadline}
}

func (a *App) queueLookupVisit(hit model.SearchHit, kind messageVisitKind) {
	a.queueMessageVisit(notificationTarget{room: hit.Room, event: hit.Event}, time.Now().Add(jumpSeek))
	a.noticeVisit.kind = kind
}

func (a *App) visitCurrent(v *notificationVisit) bool {
	if a.detached || v.origin != a.notificationOrigin() {
		return false
	}
	switch v.kind {
	case visitSearch:
		return a.searchActive()
	case visitFind:
		return a.findActive() && a.find.Text == a.find.Asked && a.find.Cur == v.target.event
	}
	return true
}

// CancelNotificationVisit is also used when the account is explicitly left.
func (a *App) CancelNotificationVisit() { a.noticeVisit = nil }

// notificationStep waits for the joined room and exact event without displacing
// the current view. Once ready, yield one build to let actions in this input
// pass (including MyGo's deferred OnClick handlers) supersede the click.
func (a *App) notificationStep(c *ui.Context) {
	v := a.noticeVisit
	if v == nil {
		return
	}
	if !a.visitCurrent(v) {
		a.CancelNotificationVisit()
		return
	}
	if !a.now.Before(v.deadline) {
		a.CancelNotificationVisit()
		a.toast = "Couldn't open that message or chat"
		c.Invalidate()
		return
	}
	if v.scheduled {
		return
	}
	c.After(v.deadline.Sub(a.now))
	if v.scanned && v.scanGen == a.srcGen {
		return // don't rebuild a hidden timeline or queue another page on pointer movement
	}
	to := v.target
	if _, ok := a.src.Room(to.room); !ok {
		return
	}
	var ev model.Event
	if to.event != "" {
		for _, candidate := range a.src.Timeline(to.room) {
			if candidate.ID == to.event {
				ev = candidate
				break
			}
		}
		if ev.ID == "" {
			v.scanGen, v.scanned = a.srcGen, true
			v.armedAt = time.Time{}
			if hist, ok := a.src.(model.History); ok && hist.HasOlder(to.room) {
				if seek, ok := a.src.(model.HistorySeek); ok {
					seek.LoadOlderBy(to.room, seekPage)
				} else {
					hist.LoadOlder(to.room)
				}
			} else if v.kind != visitExternal {
				a.CancelNotificationVisit()
				a.toast = "Couldn't find that message in this room's history"
				c.Invalidate()
			}
			return
		}
	}
	if a.runUI != nil {
		// MyGo dispatches registered clicks and shortcuts after View returns.
		// Let them replace the visit before changing navigation.
		v.scheduled = true
		gen := a.srcGen
		a.runUI(func() {
			if a.noticeVisit != v {
				return
			}
			v.scheduled = false
			if !a.visitCurrent(v) {
				a.CancelNotificationVisit()
				return
			}
			if gen == a.srcGen && time.Now().Before(v.deadline) {
				a.CancelNotificationVisit()
				a.visitMessage(v, ev)
			}
		})
		return
	}
	// The unattached headless view has no Window.Update dispatcher.
	if v.armedAt == c.Now() {
		return // another build in the same frame is not a new input pass
	}
	if v.armedAt.IsZero() {
		v.armedAt = c.Now()
		c.Invalidate()
		return
	}
	a.CancelNotificationVisit()
	a.visitMessage(v, ev)
	c.Invalidate()
}

func (a *App) visitMessage(v *notificationVisit, ev model.Event) {
	room := v.target.room
	// A covered timeline cannot show an exact visit. Do not consume a
	// previously queued jump, even one for the same room.
	a.cancelMessageJump()
	a.switcher.Open, a.viewer = false, false
	if v.kind == visitSearch {
		if !a.openInboxRoom(room, openRoomPassively) {
			return
		}
		a.scope, a.scopeInit = a.community, true // preserve the exact result across scopeSync
		a.srch.hitRoom = room
	} else if v.kind == visitExternal && !a.openInboxRoom(room, openRoomPassively) {
		return
	}
	if ev.ThreadRoot != "" && a.threadsOn() {
		a.openThread(room, ev)
		a.thread.visit = ev.ID
		return
	}
	// A compact reply is inline; an old thread pane would cover the target.
	if a.panel == panelThread {
		a.panel = panelNone
	}
	if ev.ID != "" {
		a.jumpToEvent(room, ev)
	}
}
