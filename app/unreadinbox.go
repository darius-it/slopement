package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const phoneInboxTab = 4

const unreadInboxKey = ui.KeyI

// Desktop state stays separate from the compact tab's selection and scroll.
type unreadInboxPopupState struct {
	open     bool
	selected int
	list     ui.ListState
	composer string // restore focus to this room on dismissal, if unchanged
}

func unreadInboxKeys() string {
	if ui.Cmd == ui.Super {
		return "⌘I"
	}
	return "Ctrl+I"
}

func unreadInboxHint() string { return "Open unread inbox (" + unreadInboxKeys() + ")" }

func (a *App) openUnreadInbox(c *ui.Context) {
	if a.narrow {
		a.openCompactInbox()
		return
	}
	a.switcher.Open = false
	a.unreadPopup = unreadInboxPopupState{open: true, selected: -1}
	if a.view == viewRoom && a.room != "" && a.draft(a.room).Focused(c) {
		a.unreadPopup.composer = a.room
	}
}

func (a *App) openCompactInbox() {
	a.stopTyping(a.room)
	a.view, a.pushed, a.phoneTab = viewUnreadInbox, false, phoneInboxTab
}

// inboxCount keeps server unread counts separate from local markers.
func (a *App) inboxCount() tabCount {
	chats, rooms := a.tabCounts()
	return tabCount{
		unread: chats.unread + rooms.unread, mentions: chats.mentions + rooms.mentions,
		marked: chats.marked || rooms.marked,
	}
}

func (a *App) inboxButton(c *ui.Context) {
	count := a.inboxCount()
	label := "Open unread inbox"
	if !a.narrow {
		label = unreadInboxHint()
	}
	b := kit.IconButton(c.Key("unread-inbox"), kit.Ghost, kit.IconInbox, label).
		Label("Open unread inbox").Description(count.markerDescription())
	if !a.narrow {
		b.KeyShortcuts(ui.Cmd, unreadInboxKey)
	}
	if count.unread > 0 || count.mentions > 0 || count.marked {
		b.Children(func() {
			ui.Box(c).Attach(ui.AnchorTopRight, ui.AnchorCenter).Top(kit.S1).Left(-kit.S1).PassThrough().Children(func() {
				kit.Dot(c, count.mentions > 0)
			})
		})
	}
	if b.Clicked() {
		a.openUnreadInbox(c)
	}
}

type unreadInboxLine struct {
	room   model.Room
	title  string
	marker bool
}

// Live unread and a saved marker are separate destinations, even for the same room.
func (a *App) unreadInboxLines() []unreadInboxLine {
	a.scEnsure()
	if a.sc.unreadInboxOK && a.sc.unreadInboxScope == a.community {
		return a.sc.unreadInbox
	}
	var priority map[string]bool
	if cm, ok := a.communityOf(a.community); ok {
		priority = make(map[string]bool)
		for _, id := range a.communityRoomIDs(cm, 0) {
			priority[id] = true
		}
	}
	var first, rest []unreadInboxLine
	for _, r := range a.roomList() {
		dest := &rest
		if priority != nil && (r.Kind == model.KindDM || priority[r.ID]) {
			dest = &first
		}
		if !r.Muted && (r.Unread > 0 || r.Mentions > 0) {
			*dest = append(*dest, unreadInboxLine{room: r})
		}
		if a.hasMessageUnread(r.ID) {
			*dest = append(*dest, unreadInboxLine{room: r, marker: true})
		}
	}
	lines := rest
	if len(first) > 0 && len(rest) > 0 {
		lines = append([]unreadInboxLine{{title: "Current community and direct chats"}}, first...)
		lines = append(lines, unreadInboxLine{title: "Other unread rooms"})
		lines = append(lines, rest...)
	} else if len(first) > 0 {
		lines = first
	}
	a.sc.unreadInbox, a.sc.unreadInboxScope, a.sc.unreadInboxOK = lines, a.community, true
	return lines
}

func (a *App) unreadInboxView(c *ui.Context) {
	p := kit.Of(c)
	ui.Column(c.Key("unread-inbox-page")).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		listHeader(c, "Inbox", nil, "")
		ui.Text(c, "Unread chats and rooms").FontSize(kit.SizeSmall).TextColor(p.TextMuted).
			Padding(0, kit.S4, kit.S2, kit.S4).Shrink(0)
		a.unreadInboxList(c, false, 0)
	})
}

func (a *App) unreadInboxPopup(c *ui.Context) {
	st := &a.unreadPopup
	if !st.open {
		return
	}
	p := kit.Of(c)
	_, h := c.Size()
	ui.DialogBase(c.Key("unread-inbox-popup"), &st.open, func(backdrop, panel ui.Element) {
		if !st.open || panel.OverlayShortcut(ui.Cmd, unreadInboxKey) || panel.OverlayShortcut(ui.Cmd|ui.Shift, ui.KeyO) {
			st.open = false
			return
		}
		top := h * 0.14
		backdrop.Background(p.Scrim.Alpha(0.18)).Justify(ui.Start).Padding(top, kit.S3, kit.S3, kit.S3)
		panel.Width(600).MaxWidthPercent(100).Radius(kit.RadiusLg).Background(p.Raised).Border(1, p.Border).
			Shadow(0, 24, 64, -12, p.Shadow).Clip().Label("Unread Inbox")
		const header, footer = 52, 36
		ui.Row(c).Height(header).Shrink(0).PaddingX(kit.S4).Gap(kit.S3).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, kit.IconInbox).Size(18, 18).TextColor(p.TextMuted)
			ui.Text(c, "Unread chats and rooms").Grow(1).FontSize(kit.SizeLabel).FontWeight(kit.WeightSemibold).TextColor(p.Text)
			kit.Kbd(c, unreadInboxKeys())
			if kit.IconButton(c, kit.Ghost, kit.IconX, "Close unread inbox").Clicked() {
				st.open = false
			}
		})
		a.unreadInboxList(c, true, max(0, min(380, h-top-header-footer-kit.S3)))
		ui.Row(c).Height(footer).Shrink(0).PaddingX(kit.S4).AlignItems(ui.Center).Gap(kit.S2).
			Background(p.BgSubtle).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).Children(func() {
			kit.Kbd(c, "↑↓")
			ui.Text(c, "Navigate").FontSize(kit.SizeCaption).TextColor(p.TextMuted)
			kit.Kbd(c, "↵")
			ui.Text(c, "Open").FontSize(kit.SizeCaption).TextColor(p.TextMuted)
		})
	})
	if !st.open && a.view == viewRoom && st.composer != "" && st.composer == a.room {
		// In the pinned MyGo, the rich editor does not regain focus on modal dismissal.
		a.focusRoom = a.room
		c.Invalidate()
	}
}

func (a *App) unreadInboxList(c *ui.Context, popup bool, height float32) {
	lines := a.unreadInboxLines()
	if len(lines) == 0 {
		emptyNote(c, "You're all caught up.")
		return
	}
	ls := &a.unreadInboxLS
	if popup {
		ls = &a.unreadPopup.list
		ls.Selected = &a.unreadPopup.selected
		ls.Header = func(i int) bool { return lines[i].title != "" }
		ls.Label = func(i int) string {
			if name := lines[i].title; name != "" {
				return name
			}
			return lines[i].label()
		}
	}
	ls.Key = func(i int) any {
		l := lines[i]
		if l.marker {
			return "marker:" + l.room.ID
		}
		if l.room.ID != "" {
			return l.room.ID
		}
		return "section:" + l.title
	}

	list := ui.List(c.Key("unread-inbox-list"), ls, len(lines)).MinHeight(0).PaddingX(kit.S2).Gap(1).Rows(func(row ui.ListRow) {
		l := lines[row.Index]
		if l.title != "" {
			if popup {
				ui.Column(c).Background(kit.Of(c).Raised).Children(func() { a.sectionHeader(c, l.title, nil) })
			} else {
				a.sectionHeader(c, l.title, nil)
			}
			return
		}
		a.unreadInboxRow(c, l, row, popup)
	})
	if popup {
		list.MaxHeight(height).AutoFocus().Label("Unread rooms").OnSubmit(func() {
			if i := a.unreadPopup.selected; a.unreadPopup.open && i >= 0 && i < len(lines) {
				a.activateInboxLine(lines[i])
			}
		})
	} else {
		list.Grow(1)
	}
}

func inboxRoomLabel(r model.Room) string { return "Open " + r.Name + " from Inbox" }

func (l unreadInboxLine) label() string {
	if l.marker {
		return "Jump to unread marker in " + l.room.Name
	}
	return inboxRoomLabel(l.room)
}

func (a *App) unreadInboxRow(c *ui.Context, entry unreadInboxLine, row ui.ListRow, popup bool) {
	r := entry.room
	d := a.row(r)
	d.LocalUnread = entry.marker
	cm, inCommunity := a.communityOf(r.Community)
	if entry.marker {
		d.Unread, d.Mention, d.Typing = 0, 0, ""
		d.Preview = "Unread marker on this device"
	}
	if inCommunity {
		d.Avatar.Square = true
		switch {
		case d.LocalUnread:
			d.Preview += " · " + cm.Name
		case r.Preview == "":
			d.Preview = cm.Name
		default:
			d.Preview = cm.Name + " · " + r.Preview
		}
	}
	roomMenu := func(m *ui.Menu) {
		act := kit.RoomMenu(m, a.menuState(r), a.now)
		if act.Settings && popup {
			a.openInboxRoom(r.ID, openRoomNormally)
			a.panel = panelInfo
		} else {
			a.roomAction(r.ID, act)
		}
	}
	var menu func(*ui.Menu)
	if !entry.marker {
		menu = roomMenu
	}
	if !popup {
		kit.RoomRow(c, d, false, menu).Label(entry.label()).OnClick(func() { a.activateInboxLine(entry) })
		return
	}
	s := kit.RowState{Hovered: row.Hovered(), Pressed: row.Pressed(), Selected: row.Selected()}
	p := kit.Of(c)
	line := ui.Row(c).Height(kit.RowHeight).Radius(kit.RadiusMd - 2).PaddingX(kit.S2).Gap(kit.S3).AlignItems(ui.Center)
	switch {
	case s.Selected:
		line.Background(p.AccentSubtle)
	case s.Pressed:
		line.Background(p.Pressed)
	case s.Hovered:
		line.Background(p.Hover)
	}
	if menu != nil {
		kit.ContextMenu(c, line, menu)
	}
	line.Children(func() { kit.RoomRowContent(c, d, s) })
	if line.RowClicked() && a.unreadPopup.open {
		a.activateInboxLine(entry)
	}
}

func (a *App) activateInboxLine(entry unreadInboxLine) {
	id := entry.room.ID
	if entry.marker && !a.hasMessageUnread(id) {
		return
	}
	mode := openRoomNormally
	if entry.marker {
		mode = openRoomAtMarker
	} else if a.unreadReviewRoom == id || a.markerPositioned[id] || a.unreadLatest.room == id {
		mode = openRoomLatestAfterMarker
	}
	if a.openInboxRoom(id, mode) && entry.marker {
		a.jumpToMessageUnread(id)
	}
}

func (a *App) openInboxRoom(id string, mode roomOpenMode) bool {
	r, ok := a.src.Room(id)
	if !ok {
		return false
	}
	if !a.narrow {
		a.community, a.tab = r.Community, 0
		if r.Community != "" {
			a.tab = 1
		}
	}
	a.openRoom(id, mode)
	return true
}

func inboxRailLabel(count tabCount) string {
	if count.mentions > 0 {
		return "Inbox, " + strconv.Itoa(count.mentions) + " mentions"
	}
	if count.unread > 0 {
		return "Inbox, " + strconv.Itoa(count.unread) + " unread"
	}
	return "Open unread inbox"
}
