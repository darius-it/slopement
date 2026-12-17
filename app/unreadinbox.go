package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const phoneInboxTab = 4

func (a *App) openUnreadInbox() {
	a.stopTyping(a.room)
	a.view, a.pushed, a.phoneTab = viewUnreadInbox, false, phoneInboxTab
}

// inboxCount uses the same muted-room policy as the desktop tray and phone tabs.
func (a *App) inboxCount() tabCount {
	chats, rooms := a.tabCounts()
	return tabCount{chats.unread + rooms.unread, chats.mentions + rooms.mentions}
}

func (a *App) inboxButton(c *ui.Context) {
	count := a.inboxCount()
	b := kit.IconButton(c.Key("unread-inbox"), kit.Ghost, kit.IconInbox, "Open unread inbox").
		AccessSelected(a.view == viewUnreadInbox)
	if a.view == viewUnreadInbox {
		b.Background(kit.Of(c).AccentSubtle)
	}
	if count.unread > 0 || count.mentions > 0 {
		b.Children(func() {
			ui.Box(c).Attach(ui.AnchorTopRight, ui.AnchorCenter).Top(kit.S1).Left(-kit.S1).PassThrough().Children(func() {
				kit.Dot(c, count.mentions > 0)
			})
		})
	}
	if b.Clicked() {
		a.openUnreadInbox()
	}
}

type unreadInboxLine struct {
	room  model.Room
	title string
}

// unreadInboxLines lists each room once. Place the current space and DMs
// first, but never hide unread rooms in another space.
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
		if r.Muted || (r.Unread == 0 && r.Mentions == 0) {
			continue
		}
		line := unreadInboxLine{room: r}
		if priority != nil && (r.Kind == model.KindDM || priority[r.ID]) {
			first = append(first, line)
		} else {
			rest = append(rest, line)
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
		lines := a.unreadInboxLines()
		if len(lines) == 0 {
			emptyNote(c, "You're all caught up.")
			return
		}
		ls := &a.unreadInboxLS
		ls.Key = func(i int) any {
			l := lines[i]
			if l.room.ID != "" {
				return l.room.ID
			}
			return "section:" + l.title
		}
		ui.List(c.Key("unread-inbox-list"), ls, len(lines), func(i int) {
			l := lines[i]
			if l.title != "" {
				a.sectionHeader(c, l.title, nil)
				return
			}
			a.unreadInboxRow(c, l.room)
		}).Grow(1).MinHeight(0).PaddingX(kit.S2).Gap(1)
	})
}

func (a *App) unreadInboxRow(c *ui.Context, r model.Room) {
	d := a.row(r)
	if cm, ok := a.communityOf(r.Community); ok {
		d.Avatar.Square = true
		d.Preview = cm.Name
		if r.Preview != "" {
			d.Preview += " · " + r.Preview
		}
	}
	label := "Open " + r.Name + " from Inbox"
	b := kit.RoomRow(c, d, false, func(m *ui.Menu) {
		a.roomAction(r.ID, kit.RoomMenu(m, a.menuState(r), a.now))
	}).Label(label)
	if b.Clicked() {
		if !a.narrow {
			a.community = r.Community
			if r.Community != "" {
				a.tab = 1
			} else {
				a.tab = 0
			}
		}
		a.open(r.ID)
	}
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
