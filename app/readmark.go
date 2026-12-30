package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

type unreadLatestHandoff struct {
	room, target string // frozen when the action is taken
	tail         string // identity of the tail in the layout we requested
	modalEpoch   uint64 // a modal opened later must cancel the read
	ready        bool   // the requested position is in the viewport
	dispatch     *latestReadDispatch
}

type latestReadDispatch struct{ frame time.Time }

// readAlong is a chat being read as it happens: its latest message was seen
// and acknowledged, and nothing has come between the user and its end since.
// What arrives there next is a visit to the latest too, with the same checks.
// It ends with the first frame the chat is covered, left, scrolled back or
// without the window's focus; only another explicit visit begins it again.
type readAlong struct {
	room, tail string // tail: the message already acknowledged
}

func (a *App) followLatest(r model.Room, rows []trow, ls *ui.ListState) {
	f := &a.following
	if f.room == "" || a.unreadLatest.room != "" {
		return
	}
	if f.room != r.ID || !ls.AtEnd() || a.unreadReviewRoom == r.ID || a.jumpRoom == r.ID {
		*f = readAlong{}
		return
	}
	target, _ := latestTarget(rows)
	if target == "" || target == f.tail {
		return
	}
	if !r.HasUnread() {
		f.tail = target // the user's own message, or one already read elsewhere
		return
	}
	a.queueLatest(r.ID, rows)
}

// followingCurrent says nothing is between the user and the chat they follow.
func (a *App) followingCurrent(c *ui.Context) bool {
	return !a.detached && a.showingRoom(a.following.room) && c.WindowActive() && !c.WindowHidden() &&
		!a.modals.Built() && !a.keyboardHelp && !a.switcher.Open && !a.viewer && a.noticeVisit == nil
}

// Navigation and covering actions can supersede a visit before the next build
// updates the active room or records the dialog in the modal tracker.
func (a *App) cancelPendingRoomVisits() {
	a.unreadLatest, a.following = unreadLatestHandoff{}, readAlong{}
	a.CancelNotificationVisit()
}

// openCover is the action-time boundary for dialogs and sheets. Keep the
// mount/exit tracker for layout: MyGo can drain another UI callback before
// building this layer, and can keep drawing it after open becomes false.
func (a *App) openCover(open *bool) {
	a.cancelPendingRoomVisits()
	*open = true
}

func (a *App) markRoomRead(room string) {
	if a.unreadLatest.room == room {
		// Let the scroll finish, but don't send a second receipt.
		a.unreadLatest.target, a.unreadLatest.ready, a.unreadLatest.dispatch = "", false, nil
	}
	a.src.MarkRead(room)
}

func latestTarget(rows []trow) (id string, at int) {
	for i := len(rows) - 1; i >= 0; i-- {
		if ev := rows[i].ev; ev != nil && !ev.Pending && !ev.Failed && !ev.Uploading {
			if ev.Kind != model.EventUndecryptable {
				return ev.ID, i
			}
			break
		}
	}
	return "", -1
}

func (a *App) queueLatest(room string, rows []trow) {
	if a.find.Open && a.find.Room == room {
		a.find.holdPosition = true // a late Find answer may update matches, not this visit
	}
	target, _ := latestTarget(rows)
	a.unreadLatest = unreadLatestHandoff{room: room, target: target, modalEpoch: a.modals.Opened()}
}

func (a *App) visitRoomLatest(room string) {
	a.cancelMessageJump()
	a.queueLatest(room, a.rows(room))
}

func (a *App) cancelMessageJump() {
	a.jumpRoom, a.jumpID, a.jumpLooking, a.jumpUnread = "", "", false, false
}

func (a *App) visitLatest(c *ui.Context, room string, rows []trow) {
	if !a.showingRoom(room) {
		return
	}
	a.CancelNotificationVisit()
	a.endUnreadReview()
	a.cancelMessageJump()
	a.queueLatest(room, rows)
	c.Invalidate()
}

// readLatestStep scrolls an explicit visit and checks its position against
// the last layout. It does not authorize receipts for passive scrolling.
func (a *App) readLatestStep(c *ui.Context, r model.Room, rows []trow, ls *ui.ListState, page ui.Element) {
	a.followLatest(r, rows, ls)
	if a.unreadLatest.room != r.ID || !a.showingRoom(r.ID) || len(rows) == 0 {
		return
	}
	h := &a.unreadLatest
	tail := rows[len(rows)-1].key
	if h.tail != tail {
		h.tail = tail
		ls.ScrollToEnd()
		c.Invalidate() // also confirm a layout that was already at the end
		return         // the current AtEnd/Visible still describe the previous layout
	}
	first, last := ls.Visible()
	if !ls.AtEnd() || first > last || last != len(rows)-1 {
		return
	}
	target, at := latestTarget(rows)
	if target == "" || target != h.target || at < first {
		a.unreadLatest = unreadLatestHandoff{}
		return
	}
	// The compact router lays out the list even while its page is sliding
	// in offscreen. Let MyGo wake us when the page itself fits in its clip.
	h.ready = !a.narrow || page.InViewAmount(1)
}

func (a *App) latestVisitCurrent() bool {
	h := a.unreadLatest
	if a.detached || !a.showingRoom(h.room) ||
		h.modalEpoch != a.modals.Opened() || a.keyboardHelp || a.switcher.Open || a.viewer || a.noticeVisit != nil {
		return false
	}
	_, joined := a.src.Room(h.room)
	return joined
}

// An overlay or Back can take the same input pass even after the list was
// built. Publish only after MyGo dispatches that input, never from layout.
func (a *App) finishLatestVisit(c *ui.Context) {
	if a.following.room != "" && !a.followingCurrent(c) {
		a.following = readAlong{}
	}
	h := &a.unreadLatest
	if h.room == "" {
		return
	}
	if !a.latestVisitCurrent() || c.WindowHidden() || !c.WindowActive() {
		a.unreadLatest = unreadLatestHandoff{}
		return
	}
	if !h.ready || (!a.modals.Built() && a.modals.Exiting()) {
		return
	}
	if a.modals.Built() {
		a.unreadLatest = unreadLatestHandoff{}
		return
	}
	if h.dispatch == nil {
		h.dispatch = &latestReadDispatch{frame: c.Now()}
		if a.afterInput != nil {
			d := h.dispatch
			a.afterInput(func() { a.sendLatestRead(d) })
		} else {
			c.Invalidate() // unattached Tester: process deferred input first
		}
		return
	}
	if a.afterInput == nil && h.dispatch.frame != c.Now() {
		a.sendLatestRead(h.dispatch)
	}
}

func (a *App) sendLatestRead(d *latestReadDispatch) {
	h := a.unreadLatest
	if h.dispatch != d {
		return
	}
	allowed := h.ready && a.latestVisitCurrent() && !a.modals.Built() &&
		a.activeRoomRoute() &&
		(a.win == nil || a.win.IsFocused() && a.win.IsVisible() && !a.win.IsMinimized())
	a.unreadLatest = unreadLatestHandoff{}
	if !allowed {
		return
	}
	a.following = readAlong{room: h.room, tail: h.target}
	if source, ok := a.src.(model.LatestReader); ok {
		source.MarkReadIfLatest(h.room, h.target)
		return
	}
	// Offline sources without an exact-tail capability still must not
	// acknowledge newer rows that this view filters out.
	events := a.src.Timeline(h.room)
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if !e.Pending && !e.Failed && !e.Uploading {
			if e.ID == h.target {
				a.src.MarkRead(h.room)
			}
			return
		}
	}
}
