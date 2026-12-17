package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/model"
)

// readStep marks the open room read as messages come in while the user is
// there: the window focused, the room shown, and the timeline at its end
// (scrolled back through history, they have not seen the new ones). Opening
// a room marks it read (open); this is the rest — without it, a message that
// arrives in the chat being read counts unread until the next time it is
// opened, and the server's own count, which every sync repeats, never goes
// down.
//
// Called each frame by the room's view, after the list's state is known.
func (a *App) readStep(c *ui.Context, r model.Room, rows []trow, ls *ui.ListState) {
	if a.unreadLatest.room != "" && a.unreadLatest.room == r.ID {
		a.readAfterMarker(c, r, rows, ls)
		return
	}
	if a.unreadReviewRoom == r.ID || (a.jumpUnread && a.jumpRoom == r.ID) {
		return
	}
	if r.Unread == 0 && r.Mentions == 0 {
		return
	}
	if a.view != viewRoom || a.unreadPopup.open || r.ID != a.room || !ls.AtEnd() {
		return
	}
	if a.win != nil && !a.win.IsFocused() {
		return // the user is elsewhere; their return marks it (Attach)
	}
	last := ""
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].ev != nil && !rows[i].ev.Pending {
			last = rows[i].ev.ID
			break
		}
	}
	if last == "" || a.readMarked[r.ID] == last {
		return // that one was already marked: the count is the server's, catching up
	}
	a.readMarked[r.ID] = last
	a.src.MarkRead(r.ID)
}

type unreadLatestHandoff struct {
	room string
	tail string // identity of the tail in the layout we requested
}

func (a *App) readAfterMarker(c *ui.Context, r model.Room, rows []trow, ls *ui.ListState) {
	if a.view != viewRoom || a.unreadPopup.open || a.room != r.ID || (a.narrow && !a.pushed) || len(rows) == 0 {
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
	if !ls.AtEnd() || first > last || last != len(rows)-1 || (a.win != nil && !a.win.IsFocused()) {
		return
	}
	for i := last; i >= first; i-- {
		if ev := rows[i].ev; ev != nil && !ev.Pending && !ev.Failed {
			a.unreadLatest = unreadLatestHandoff{}
			delete(a.markerPositioned, r.ID)
			a.readMarked[r.ID] = ev.ID
			a.src.MarkRead(r.ID)
			return
		}
	}
}
