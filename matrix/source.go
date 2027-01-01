package matrix

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/cryptohelper"

	"slopement/model"
)

// Source is one signed-in account's data for the app. Before Start it
// knows who is signed in and nothing else; the sync loop (sync.go)
// fills in the rooms, the timeline and the people, changing everything
// through SetUpdate's function, on the UI thread alone.
type Source struct {
	me    model.Person
	rooms map[string]*room
	// spaceCache is spaceOf's answer, kept until something changes: Room(id)
	// asks it for every room of every list in every frame, and computing it
	// takes a pass over all the rooms each time. Dropped wherever the model
	// changes (changed, the update runners, a room appearing).
	spaceCache map[string]string
	firstBatch bool // the sync being applied is a first one, not a continuation (unseen.go)

	personNotes          map[string]model.PersonNote // private nicknames and notes (notes.go)
	confirmedPersonNotes map[string]model.PersonNote
	noteSync             personNoteSync

	roomNicks       map[string]string // private room names (roomnames.go)
	uploadLimit     int64             // the server's largest file, 0 unknown (uploadlimit.go)
	savedStatus     model.Status      // expiry metadata, not authoritative status text
	statusTimer     *time.Timer
	statusExpiry    model.Status // schedule at most once for a given matching expiry
	statusRevision  uint64       // fences startup presence GETs (UI thread)
	statusCheck     *ownStatusCheck
	statusCleared   bool // the latest confirmed presence was blank
	statusClearSeen bool // after a confirmed clear, remote deadlines are ambiguous
	statusLocalEnd  bool // both parts of a local timed save were acknowledged after the clear
	statusContext   context.Context
	statusDataSeen  bool         // sync or a local edit takes precedence over startup GET
	statusDataKnown bool         // metadata came from an accepted snapshot or a PUT acknowledgement
	statusEdited    bool         // after a local save, changed echoes require readback
	statusKnown     model.Status // last confirmed text, without its expiry
	statusRecheck   statusFields // sync or expiry while a local write is pending
	statusEdit      *model.Status
	statusSaves     saveQueue[*model.Status]
	direct          map[string]bool // the DM rooms (m.direct)
	people          map[string]*model.Person
	// encrypted counts the messages still waiting for keys: the verify
	// prompt shows while any are there and the session is unverified.
	encrypted int
	update    func(func())
	onChange  []func()

	// The wiring Start needs; nil on a Source built by NewSource alone.
	cli     *mautrix.Client
	acc     *Account
	helper  *cryptohelper.CryptoHelper
	verify  *VerifyDriver
	started bool

	// mu guards the batch: posts made while a sync response is processed
	// are queued and applied together.
	mu        sync.Mutex
	batching  int
	queue     []func()
	pendToken string   // the sync token of a batch that ended inside another
	pendLeft  []string // and the rooms it left
	// Also guarded by mu: completed status PUTs awaiting model reconciliation.
	statusResults []statusSaveResult

	// callWatch are the call pages listening for a room's events (rtc.go).
	callMu     sync.Mutex
	callWatch  map[string]func(toDevice bool, raw json.RawMessage)
	callDelays map[string]int64 // a call membership's delayed event → its length in ms

	// offline: the connection to the server is down (failure.go); the app says so.
	offline bool
	// kick restarts the sync when the app comes back, or the server does
	// (wake.go).
	kick syncKick
	// The connection watcher's seams for tests (connection.go): the question put
	// to the server, the system's change events, and its two waits (settle, retry).
	probeFn     func(context.Context) error
	netChanges  func(context.Context) <-chan struct{}
	watchTiming *[2]time.Duration

	// keyKick wakes the key watcher when a message arrives locked.
	keyKick chan struct{}

	// The room cache (persist.go): the rooms changed since the last
	// write, the rooms gone, the sync token the state is at, and whether
	// a write is already scheduled. UI thread alone.
	cache          *Cache
	token          string
	dirty          map[string]bool
	gone           []string
	dirtyMeta      bool
	tokenDirty     bool
	persistPending bool
	// resumed: this run started from the cache's token (a token the
	// server refuses then means the cache is dropped and the sync starts
	// over).
	resumed bool

	// publicReceipts: the read receipts sent are public (SetPublicReceipts).
	publicReceipts bool

	// userColors are the colors chosen for names (profile.go); sessions
	// the account's devices as last asked for.
	userColors map[string]int
	sessions   []model.Session
	// invites are the invitations waiting, by room (rooms.go).
	invites map[string]*model.Invite
	// notify hears of messages that may notify (notify.go); notified are
	// those it was told of.
	notify   func(model.Notice)
	notified map[string]bool
	// ignored are the people the user ignores (ignore.go); dmMaking are the
	// chats being made, by person, with who waits for each.
	ignored  map[string]bool
	dmMaking map[string][]func(string)
	// railOrder is the order of the communities on the rail (spaces.go).
	railOrder []string
	// packs are the custom emoji and sticker packs (packs.go).
	packs packState
	// keyStatus is where the account's key storage stands (keys.go).
	keyStatus model.KeyStatus
}

// NewSource is the app's view of a signed-in account, before any sync.
func NewSource(s *Session) *Source {
	return &Source{
		me:     model.Person{ID: string(s.UserID), Name: mxidName(string(s.UserID))},
		rooms:  map[string]*room{},
		direct: map[string]bool{},
		people: map[string]*model.Person{},

		keyKick: make(chan struct{}, 1),
	}
}

// mxidName is the local part of an MXID, until the profile (display
// name, avatar) arrives with the sync.
func mxidName(mxid string) string {
	local, _, _ := strings.Cut(strings.TrimPrefix(mxid, "@"), ":")
	return local
}

// SetUpdate gives the source the window's update function: work done
// off the UI thread comes back through it.
func (s *Source) SetUpdate(update func(func())) { s.update = update }

// OnChange is called (on the UI thread) after anything changed.
func (s *Source) OnChange(fn func()) { s.onChange = append(s.onChange, fn) }

// changed runs what listens for changes on the UI thread, and redraws.
// Call it inside a SetUpdate function, never from a goroutine.
func (s *Source) changed() {
	s.spaceCache = nil
	for _, fn := range s.onChange {
		fn()
	}
}

// post runs fn on the UI thread if a window is there, and redraws.
func (s *Source) post(fn func()) {
	if s.update == nil {
		return
	}
	s.mu.Lock()
	if s.batching > 0 {
		s.queue = append(s.queue, fn)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.update(func() {
		s.spaceCache = nil
		fn()
		s.changed()
	})
}

// beginBatch starts collecting posts: one sync response is dozens of
// events, and the UI must see it whole — or a room shows in Chats for a
// frame before its space and parent claims arrive, then moves.
//
// Batches nest (a page of history loaded while a sync is processed): what
// is collected runs when the last one ends.
func (s *Source) beginBatch() {
	s.mu.Lock()
	s.batching++
	s.mu.Unlock()
}

// endBatch runs everything collected as one UI update, one redraw.
//
// token is the sync token this response continues to: the state is at it
// once the queue has run, so the cache writes them together. left are the
// rooms the user is no longer in: they go once the queue has run (their
// last events would otherwise bring them back).
func (s *Source) endBatch(token string, left []string) {
	s.mu.Lock()
	if token != "" {
		s.pendToken = token
	}
	s.pendLeft = append(s.pendLeft, left...)
	s.batching--
	if s.batching > 0 {
		s.mu.Unlock()
		return // an outer batch is still collecting
	}
	q, token, left := s.queue, s.pendToken, s.pendLeft
	s.queue, s.pendToken, s.pendLeft = nil, "", nil
	s.mu.Unlock()
	if s.update == nil {
		return
	}
	s.update(func() {
		s.spaceCache = nil
		for _, fn := range q {
			fn()
		}
		for _, id := range left {
			if _, ok := s.rooms[id]; ok {
				delete(s.rooms, id)
				s.gone = append(s.gone, id)
				delete(s.dirty, id)
				s.dirtyMeta = true
			}
		}
		if token != "" {
			s.token, s.tokenDirty = token, true
		}
		s.schedulePersist()
		s.changed()
	})
}

// person returns who an MXID is, as the timeline shows them.
func (s *Source) person(mxid string) *model.Person {
	if p, ok := s.people[mxid]; ok {
		return p
	}
	return &model.Person{ID: mxid, Name: mxidName(mxid)}
}

func (s *Source) Me() model.Person { return s.me }

// modelRoom is the room as the lists show it.
func (r *room) modelRoom() model.Room {
	m := model.Room{
		ID:           r.id,
		Kind:         model.KindGroup,
		Name:         r.name,
		Alias:        r.alias,
		Topic:        r.topic,
		Avatar:       r.avatar,
		Members:      r.members,
		Encrypted:    r.encrypted,
		Unread:       r.unread,
		Mentions:     r.mentions,
		Unseen:       len(r.unseen) > 0,
		Favourite:    r.favourite,
		LowPriority:  r.lowPriority,
		Muted:        r.muted,
		MutedUntil:   r.mutedUntil,
		Notify:       r.notify,
		LastActivity: r.last,
		Preview:      r.preview,
		Typing:       r.typing,
		ReadOnly:     r.cannotPost,
	}
	if mentions := r.megolmMentions(); mentions > 0 {
		m.Mentions += mentions
		if m.Unread == 0 {
			m.Unread = 1 // keep a tray indication without adding to a server total
		}
	}
	if n := r.callPeople(); n > 0 {
		m.Call, m.CallCount = true, n
	}
	if r.markedUnread && m.Unread == 0 {
		m.Unread = 1 // unread by the user's own mark: shown until it is opened
	}
	if r.dm {
		m.Kind, m.Partner = model.KindDM, r.partner
	} else if r.members > 20 {
		m.Kind = model.KindRoom
	}
	return m
}

// Rooms lists the joined rooms, the most recently active first, as the
// lists show them, each with the space it belongs to.
func (s *Source) Rooms() []model.Room {
	spaceOf := s.spaceOf()
	out := make([]model.Room, 0, len(s.rooms))
	for _, r := range s.rooms {
		if r.space {
			continue // a space is a community on the rail, never a chat
		}
		m := r.modelRoom()
		s.dmName(r, &m)
		m.Community = spaceOf[r.id]
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastActivity.After(out[j].LastActivity) })
	return out
}

func (s *Source) Room(id string) (model.Room, bool) {
	r, ok := s.rooms[id]
	if !ok {
		return model.Room{}, false
	}
	s.askPower(id) // whether the user may write here, once
	m := r.modelRoom()
	s.dmName(r, &m)
	m.Community = s.spaceOf()[id]
	return m, true
}

// dmName names a chat with one person, which nobody named, after that
// person's display name as it is now. (The name it was first stored with was
// the one known when the chat was first seen: the username, when the member's
// profile had not arrived yet — and it stayed.)
func (s *Source) dmName(r *room, m *model.Room) {
	if m.Kind == model.KindDM && !r.nameSet && m.Partner != "" {
		m.Name = s.nameOf(m.Partner)
		if m.Partner == s.me.ID { // a chat with oneself: notes to self
			m.Name = selfChatName
		} else if m.Name == "" { // the profile has not arrived: the username, not nothing
			m.Name = strings.TrimPrefix(strings.SplitN(m.Partner, ":", 2)[0], "@")
		}
	}
}

// Communities lists the spaces (the joined rooms of type m.space) by
// name, with the rooms each one lists.
func (s *Source) Communities() []model.Community {
	var out []model.Community
	spaceOf := s.spaceOf()
	for _, r := range s.rooms {
		if !r.space {
			continue
		}
		cm := model.Community{
			ID: r.id, Name: r.name, About: r.topic, Avatar: r.avatar,
			Members: r.members, Favourite: r.favourite,
			Rooms: s.childIDs(r),
		}
		if p := spaceOf[r.id]; p != "" && p != r.id {
			cm.Parent = p
		}
		for _, ch := range r.children {
			if cr, ok := s.rooms[ch.room]; ok && cr.space && spaceOf[ch.room] == r.id {
				cm.Spaces = append(cm.Spaces, ch.room)
			}
		}
		out = append(out, cm)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	s.sortCommunities(out) // then the order the user dragged them into
	return out
}

// childIDs is a space's rooms, in its own order — the sub-spaces among
// them stay out: they are communities themselves, on the rail, not rooms
// in a list.
func (s *Source) childIDs(r *room) []string {
	var out []string
	for _, ch := range r.children {
		if cr, ok := s.rooms[ch.room]; ok && cr.space {
			continue
		}
		out = append(out, ch.room)
	}
	return out
}

// spaceOf maps each room to the space it belongs to, deterministically —
// the same answer every call, or the lists would flicker. A room's own
// m.space.parent claim wins; otherwise the first space by ID that lists
// it, and only a joined space's claim counts (an unjoined space must not
// take a room out of Chats and give it nowhere to go).
func (s *Source) spaceOf() map[string]string {
	if s.spaceCache != nil {
		return s.spaceCache // read only
	}
	out := map[string]string{}
	defer func() { s.spaceCache = out }()
	var spaceIDs []string
	byID := map[string]*room{}
	for id, r := range s.rooms {
		if r.space {
			spaceIDs = append(spaceIDs, id)
			byID[id] = r
		}
	}
	sort.Strings(spaceIDs)
	for _, r := range s.rooms {
		if r.parent != "" {
			if _, ok := s.rooms[r.parent]; ok {
				out[r.id] = r.parent
			}
		}
	}
	for _, spaceID := range spaceIDs {
		for _, ch := range byID[spaceID].children {
			if _, ok := out[ch.room]; !ok {
				out[ch.room] = spaceID
			}
		}
	}
	return out
}

func (s *Source) People() []model.Person {
	out := make([]model.Person, 0, len(s.people))
	for _, p := range s.people {
		out = append(out, *p)
	}
	return out
}

func (s *Source) Person(id string) (model.Person, bool) {
	if id == s.me.ID {
		return s.me, true
	}
	if p, ok := s.people[id]; ok {
		return *p, true
	}
	return model.Person{ID: id, Name: mxidName(id)}, id == ""
}

func (s *Source) Timeline(room string) []model.Event {
	if r, ok := s.rooms[room]; ok {
		return s.withoutIgnored(r.timeline(s.me.ID))
	}
	return nil
}

// Verify is this device's verification: the emoji with another device,
// or the Security Key. Nil before sync.
func (s *Source) Verify() model.Verify {
	if s.verify == nil {
		return nil
	}
	return s.verify
}

// The room actions (tags, mute, leave, marking unread, DMs) are in
// roomactions.go; polls in polls.go.
