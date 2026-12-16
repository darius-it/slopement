package app

import (
	"runtime"

	"github.com/egoist/mygo"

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
var showNotification = func(n model.Notice, silent bool) {
	if !mygo.NotificationsSupported() {
		return
	}
	go func() {
		err := mygo.NewNotification(mygo.NotificationOptions{
			ID: n.Room, Group: n.Room, Title: n.Title, Body: n.Body, Silent: silent,
		}).Show()
		if err != nil && !silent {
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
		showNotification(n, !bannerSounds)
	}
	if a.prefs.notifySound && !bannerSounds {
		playChime()
	}
}

// noticeConversationShown checks presentation, not whether a particular row
// is clipped or scrolled out of view.
func (a *App) noticeConversationShown(n model.Notice) bool {
	// Compact Back retains the selection; the full-window viewer covers it.
	if a.view != viewRoom || a.room != n.Room || (a.narrow && !a.pushed) || a.viewer {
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
