package app

import (
	"slopement/kit"
	"slopement/model"
)

// Two small caches keep a frame from redoing the work of the source's lists.
//
// srcCache is what the source's lists came to, kept while the source has not
// changed (its OnChange counts the changes) and for at most half a minute (the
// lists show times). A frame asks for the rooms, the communities and who is
// online many times over — every list, count and lookup — and each is a copy
// and a sort of all of them: in an account of hundreds of chats that was most
// of every frame, typing included.
//
// frameCache is what is built from them with pictures and statuses in it,
// which change without the source changing (a picture arrives): kept for one
// frame only.
type srcCache struct {
	set      bool
	gen      uint64
	bucket   int64
	rooms    []model.Room
	roomsOK  bool
	comms    []model.Community
	commsOK  bool
	inbox    *inboxData
	names    bool // the lists were made with usernames shown (names.go)
	contacts *contactSummary
	tabs     [2]tabCount // Chats, Communities
	tabsOK   bool

	unreadInbox      []unreadInboxLine
	unreadInboxScope string
	unreadInboxOK    bool
}

// tabCount is what a phone's tab bar says is waiting in a tab: how many
// unread messages, and how many of them mention the user.
type tabCount struct {
	unread, mentions int
	marked           bool // local marker: a dot, not an extra unread message
	unseen           bool // new messages without a count, in rooms that do not notify
}

func (t tabCount) any() bool { return t.unread > 0 || t.mentions > 0 || t.marked || t.unseen }

func (t tabCount) markerDescription() string {
	switch {
	case t.marked:
		return "Has unread markers on this device"
	case t.unseen && t.unread == 0 && t.mentions == 0:
		return "New messages"
	}
	return ""
}

// tabCounts are the indicators for Chats (rooms in no community) and Communities
// (rooms in one). Muted rooms contribute their local marks, but not counts.
func (a *App) tabCounts() (chats, comms tabCount) {
	a.scEnsure()
	if !a.sc.tabsOK {
		for _, r := range a.roomList() {
			t := &a.sc.tabs[0]
			if r.Community != "" {
				t = &a.sc.tabs[1]
			}
			t.marked = t.marked || a.hasMessageUnread(r.ID)
			if !r.Muted {
				t.unseen = t.unseen || r.Unseen
				t.unread += r.Unread
				t.mentions += r.Mentions
			}
		}
		a.sc.tabsOK = true
	}
	return a.sc.tabs[0], a.sc.tabs[1]
}

type frameCache struct {
	on         bool
	contacts   [contactFilterStates][]kit.Person
	contactsOK [contactFilterStates]bool
}

// cacheBucket is how long a cached list may be kept: half a minute.
func (a *App) cacheBucket() int64 { return a.now.Unix() / 30 }

// frameStart begins a frame: its own cache is empty, and the source's is kept
// if the source has not changed since.
func (a *App) frameStart() {
	a.fc = frameCache{on: true}
	if b := a.cacheBucket(); !a.scValid() || a.sc.bucket != b {
		a.sc = srcCache{set: true, gen: a.srcGen, bucket: b, names: a.prefs.usernames}
	}
}

func (a *App) frameEnd() { a.fc = frameCache{} }

// scValid says the source's cache is for the source as it is now.
func (a *App) scValid() bool {
	return a.sc.set && a.sc.gen == a.srcGen && a.sc.names == a.prefs.usernames
}

func (a *App) scEnsure() {
	if !a.scValid() {
		a.sc = srcCache{set: true, gen: a.srcGen, bucket: a.cacheBucket(), names: a.prefs.usernames}
	}
}

// roomList is the source's rooms (most recent first), kept while it does not
// change. Callers must not change the slice.
func (a *App) roomList() []model.Room {
	a.scEnsure()
	if !a.sc.roomsOK {
		rooms := a.src.Rooms()
		if a.namesMatter() { // chats with a person are named after them: by nickname or username
			named := make([]model.Room, len(rooms))
			for i, r := range rooms {
				named[i] = a.namedRoom(r)
			}
			rooms = named
		}
		a.sc.rooms, a.sc.roomsOK = rooms, true
	}
	return a.sc.rooms
}

// communityList is the source's communities, kept while it does not change.
func (a *App) communityList() []model.Community {
	a.scEnsure()
	if !a.sc.commsOK {
		a.sc.comms, a.sc.commsOK = a.src.Communities(), true
	}
	return a.sc.comms
}

type contactSummary struct {
	available contactFilter
	online    [contactBridged + 1]int // indexed by category, not filter combination
}

// contactSummary counts once per source change, without building People cards.
func (a *App) contactSummary() *contactSummary {
	a.scEnsure()
	if a.sc.contacts == nil {
		summary := new(contactSummary)
		home := a.contactHome()
		for _, p := range a.src.People() {
			if !p.Contact {
				continue
			}
			kind := contactKind(p.ID, home)
			summary.available |= kind
			if p.Presence == model.Online || p.Presence == model.Away {
				summary.online[kind]++
			}
		}
		a.sc.contacts = summary
	}
	return a.sc.contacts
}

func (a *App) onlineContacts() int {
	summary, filters := a.contactSummary(), a.peopleFilters()
	n := summary.online[contactLocal]
	for _, kind := range []contactFilter{contactOther, contactBridged} {
		if filters.includes(kind) {
			n += summary.online[kind]
		}
	}
	return n
}
