package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// unreadBookmark holds only the exact timeline position and a history-seek
// hint. It is saved in account UI state, never on the Matrix Source.
type unreadBookmark struct {
	Event string
	Time  time.Time
}

func unreadAnchorEligible(ev model.Event) bool {
	if !strings.HasPrefix(ev.ID, "$") || len(ev.ID) == 1 || ev.Pending || ev.Failed || ev.Uploading || ev.ThreadRoot != "" {
		return false
	}
	switch ev.Kind {
	case model.EventText, model.EventNotice, model.EventEmote, model.EventMedia, model.EventPoll:
		return true
	}
	return false
}

func (a *App) canMarkMessageUnread(room string, ev model.Event) bool {
	return room != "" && room == ev.Room && room == a.room && a.view == viewRoom &&
		(!a.narrow || a.pushed) && unreadAnchorEligible(ev)
}

func (a *App) markMessageUnread(room string, ev model.Event) {
	if !a.canMarkMessageUnread(room, ev) {
		return
	}
	a.saveUnreadBookmark(room, unreadBookmark{Event: ev.ID, Time: ev.Time})
}

func (a *App) hasMessageUnread(room string) bool { return a.messageUnread[room].Event != "" }

func (a *App) clearMessageUnread(room string) {
	if !a.hasMessageUnread(room) {
		return
	}
	a.saveUnreadBookmark(room, unreadBookmark{})
}

func (a *App) stopUnreadSeek(room string) {
	if a.jumpUnread && a.jumpRoom == room {
		a.jumpRoom, a.jumpID, a.jumpLooking, a.jumpUnread = "", "", false, false
	}
}

func (a *App) jumpToMessageUnread(room string) {
	if mark := a.messageUnread[room]; mark.Event != "" {
		a.unreadReviewRoom = room
		a.jumpToEvent(room, model.Event{ID: mark.Event, Time: mark.Time})
		a.jumpUnread = true
	}
}

func (a *App) endUnreadReview() {
	a.stopUnreadSeek(a.jumpRoom)
	a.unreadReviewRoom = ""
	a.unreadLatest = unreadLatestHandoff{}
}

func (a *App) checkUnreadVisit() {
	if (a.jumpUnread && a.room != a.jumpRoom) || (a.unreadReviewRoom != "" && a.room != a.unreadReviewRoom) ||
		(a.unreadLatest.room != "" && a.room != a.unreadLatest.room) ||
		a.view != viewRoom || (a.narrow && !a.pushed) {
		a.endUnreadReview()
	}
}

// This stays accessible even if the marked event is offscreen, evicted, or
// gone. Opening the room, paging, and regular read receipts do not clear it.
func (a *App) messageUnreadBar(c *ui.Context, room string) {
	if !a.hasMessageUnread(room) {
		return
	}
	p := kit.Of(c)
	where := "Saved on this device only"
	if a.statePath == "" {
		where = "Available for this session only"
	}
	ui.Row(c.Key("message-unread:"+room)).Shrink(0).PaddingX(kit.S3).Gap(kit.S2).
		AlignItems(ui.Center).Background(p.BgSubtle).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Children(func() {
		if kit.Button(c.Key("jump"), kit.Ghost, "Jump to unread marker", kit.IconInbox).Grow(1).MinWidth(0).
			Description(where).Clicked() {
			a.jumpToMessageUnread(room)
			c.Invalidate()
		}
		if kit.IconButton(c.Key("clear"), kit.Ghost, kit.IconX, "Clear unread marker").Disabled(a.unreadWrite != nil).Clicked() {
			a.clearMessageUnread(room)
			c.Invalidate()
		}
	})
}
