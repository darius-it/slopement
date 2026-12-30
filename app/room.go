package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// trow is a row of the timeline: a separator or an event.
type trow struct {
	key    string
	day    string // a separator's label
	ev     *model.Event
	first  bool // the first of a run from one sender
	unread bool // this account's local unread divider
}

// rows lays out a room's timeline: separators between days, runs of one
// sender within five minutes grouped.
func (a *App) rows(room string) []trow {
	held := a.src.Timeline(room)
	var prev *model.Event
	threads := a.threadsOn()
	// Messages from before the user joined were never encrypted to this
	// device: they are no key's to wait for. They show as one quiet line.
	var joined time.Time
	me := a.src.Me().ID
	for i := range held {
		if e := &held[i]; e.Kind == model.EventSystem && e.Membership == "join" && e.Sender == me && e.Time.After(joined) {
			joined = e.Time
		}
	}
	evs := held
	if !a.prefs.hideJoins {
		evs = a.collapseMembership(held) // a run of joins is one line
	}
	out := make([]trow, 0, len(evs)+2)
	marked := a.messageUnread[room].Event
	saidBefore := false
	for i := range evs {
		ev := &evs[i]
		if threads && ev.ThreadRoot != "" {
			continue // a reply in a thread shows in its thread's panel
		}
		if ev.Kind == model.EventUndecryptable && ev.Time.Before(joined) {
			if saidBefore {
				continue
			}
			saidBefore = true
			line := model.Event{ID: "before-join:" + room, Room: room, Time: ev.Time, Kind: model.EventSystem,
				Body: "Messages from before you joined can't be read here"}
			ev = &line
		}
		if a.prefs.hideJoins && ev.Kind == model.EventSystem && (ev.Membership == "join" || ev.Membership == "leave") {
			continue // "Hide joins and leaves"
		}
		newDay := prev == nil || !sameDay(prev.Time, ev.Time)
		if newDay {
			out = append(out, trow{key: "day:" + ev.Time.Format("2006-01-02"), day: dayLabel(ev.Time, a.now)})
		}
		first := newDay || prev.Sender != ev.Sender || ev.Time.Sub(prev.Time) > 5*time.Minute ||
			prev.Kind == model.EventSystem || ev.Kind == model.EventPoll || prev.Kind == model.EventPoll
		if marked != "" && ev.ID == marked && unreadAnchorEligible(*ev) {
			out = append(out, trow{key: "unread:" + marked, unread: true})
			first = true
		}
		out = append(out, trow{key: ev.ID, ev: ev, first: first})
		prev = ev
	}
	return out
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func (a *App) listState(room string) *ui.ListState {
	ls := a.lists[room]
	if ls == nil {
		ls = &ui.ListState{FollowEnd: true}
		a.lists[room] = ls
	}
	return ls
}

// scrollState is the room timeline's scroll position, for Jump to latest.
func (a *App) scrollState(room string) *ui.ScrollState {
	s := a.scrolls[room]
	if s == nil {
		s = &ui.ScrollState{}
		a.scrolls[room] = s
	}
	return s
}

func (a *App) draft(room string) *kit.ComposerState {
	d := a.drafts[room]
	if d == nil {
		d = &kit.ComposerState{}
		a.drafts[room] = d
	}
	return d
}

// roomView is the open room on desktops: header, call banner, timeline,
// who is typing, and the composer.
func (a *App) roomView(c *ui.Context, back bool) {
	r, _ := a.roomByID(a.room)
	// What is pinned here, as the server has it (asked once per room a run).
	if pins, ok := a.src.(model.Pins); ok {
		pins.RefreshPins(r.ID)
	}
	if cs, ok := a.src.(model.CallStates); ok {
		cs.RefreshCall(r.ID) // who is in the room's call
	}
	col := ui.Column(c.Key("room:" + r.ID)).Grow(1).MinWidth(0)
	col.Children(func() {
		a.roomHeader(c, r, back)
		a.pinnedBanner(c, r, false)
		a.findBar(c) // ⌘F, under the header
		a.messageUnreadBar(c, r.ID)
		a.callReturnBar(c, r)
		if r.Call && !(kit.PhoneOS() && a.inCall == r.ID) {
			if kit.CallBanner(c, r.CallCount, a.inCall == r.ID) {
				a.joinCall(r)
			}
		}
		// The room below the header: the timeline and the composer. In a call
		// the call page sits above it, and a divider between them drags the
		// page bigger or smaller.
		body := func() {
			rows := a.rows(r.ID)
			draft := a.draft(r.ID)
			escapeReserved := (a.edit != nil && a.edit.st.Focused(c)) || draft.Editing != "" || draft.Reply != nil || a.find.Open
			a.rs = a.receiptStateOf(r.ID)
			ls := a.listState(r.ID)
			ls.Key = func(i int) any { return rows[i].key }
			a.jumpStep(r.ID, rows, ls)
			a.editorStep(r.ID, rows, ls)
			a.readLatestStep(c, r, rows, ls, col)
			a.failStep(r.ID, rows)
			a.pageStep(r.ID, ls)
			// The timeline with what floats over it: who is typing and Jump to
			// latest sit on its bottom edge, in the 24 left under the last
			// message, and take no room — a line that came and went would move
			// every message.
			ui.Column(c.Key("tlarea:" + r.ID)).Grow(1).Children(func() {
				// 24 under the last message before the composer, as Meetup's and
				// Fresha's web chats leave (Mobbin); it scrolls with the messages.
				padTop, padBottom := timelinePadding(c, kit.S6)
				list := ui.List(c.Key("tl:"+r.ID), ls, len(rows), func(i int) { a.safeRow(c, rows[i], func() { a.timelineRow(c, r, rows[i], true) }) }).
					Grow(1).Justify(ui.End).Padding(padTop, 0, padBottom, 0).TrackScroll(a.scrollState(r.ID)).
					Selectable(). // one selection over the messages built: a drag crosses them
					Children(func() {
						if len(rows) == 0 {
							emptyNote(c, "No messages yet. Say hi!")
						}
					})
				focusPane(c, list, "Timeline")
				if (!ls.AtEnd() || a.unreadReviewRoom == r.ID) && len(rows) > 0 && !(a.jumpLooking && a.jumpRoom == r.ID) { // the seeking pill takes its place
					ui.Row(c.Key("jump")).Attach(ui.AnchorBottom, ui.AnchorBottom).Top(-kit.S1).Children(func() {
						if kit.Button(c, kit.Secondary, "Jump to latest", kit.IconArrowDown).Clicked() {
							a.visitLatest(c, r.ID, rows)
						}
					})
				}
				if len(r.Typing) > 0 {
					kit.TypingOverlay(c, strings.Join(r.Typing, ", ")+" is typing…")
				}
				a.seekPill(c, r.ID)
			})
			if a.encryptedWaiting(rows) {
				a.verifyBanner(c)
			}
			a.composer(c, r)
			// Escape belongs to the visible picker or suggestion list before
			// it can jump the timeline, even if the field is not focused.
			escapeReserved = escapeReserved || a.composerPickerOpen(r.ID) || (!r.ReadOnly && len(draft.Suggest) != 0)
			// Android offers Escape before KeyBack, even at desktop widths.
			if !kit.PhoneOS() && !ls.AtEnd() && len(rows) > 0 && !escapeReserved && !(a.jumpLooking && a.jumpRoom == r.ID) {
				c.OnWindowShortcut(0, ui.KeyEscape, func() {
					if !c.ShortcutRepeated() {
						a.endUnreadReview()
						ls.ScrollToEnd() // a generic dismissal key is not read acknowledgement
					}
				})
			}
		}
		if a.inCall == r.ID {
			// The page in a box of its own height, as it was when clicks reached
			// it, and a thin grip under it that moves the height.
			if a.callHeight <= 0 {
				a.callHeight = 440
			}
			minH, maxH := callHeightLimits(c)
			height := min(max(a.callHeight, minH), maxH)
			a.callArea(c, r, height)
			a.callGrip(c, height, minH, maxH)
		}
		body()
	})
	// Files dropped anywhere on the room wait in its composer.
	if files := col.DroppedFiles(); len(files) > 0 {
		a.addPaths(r.ID, files)
	}
	if col.FileDragOver() {
		col.Background(kit.Of(c).AccentSubtle.Alpha(0.5))
	}
}

// encryptedWaiting reports whether this room has messages waiting for
// keys and the session is unverified: the quiet banner under the
// timeline, the entry point that never goes away until it's done.
func (a *App) encryptedWaiting(rows []trow) bool {
	if a.verifier == nil || !a.verifier.State().Needed {
		return false
	}
	for i := range rows {
		if rows[i].ev != nil && rows[i].ev.Kind == model.EventUndecryptable {
			return true
		}
	}
	return false
}

// verifyBanner is the quiet line under a timeline with messages this
// session cannot read yet.
func (a *App) verifyBanner(c *ui.Context) {
	p := kit.Of(c)
	ui.Row(c).Padding(kit.S2, kit.S3).Gap(kit.S2).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, kit.IconShield).Size(16, 16).TextColor(p.Accent)
		ui.Text(c, "Encrypted messages need this session verified.").FontSize(kit.SizeSmall).
			TextColor(p.TextMuted).Grow(1)
		if kit.Button(c, kit.Secondary, "Verify", nil).Clicked() {
			a.verifyKey = ""
			a.openVerification(0)
		}
	})
}

// roomHeader is the bar over the timeline. A DM's name opens the
// person's card; the buttons call, search, and open the side panel.
func (a *App) roomHeader(c *ui.Context, r model.Room, back bool) {
	p := kit.Of(c)
	ui.Row(c).Height(52).PaddingX(kit.S3).Gap(kit.S2).AlignItems(ui.Center).Shrink(0).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Border).DragWindow().Children(func() {
		if back && kit.IconButton(c, kit.Ghost, kit.IconChevronL, "Back").Clicked() {
			a.pushed = false
		}
		if !back && !a.sidebar && kit.IconButton(c, kit.Ghost, kit.IconChevronR, "Show the sidebar").Clicked() {
			a.showSidebar(true)
		}
		dm := r.Kind == model.KindDM
		partner, _ := a.person(r.Partner)
		who := ui.ButtonBase(c.Key("who")).Gap(kit.S2).AlignItems(ui.Center).Justify(ui.Start).Grow(1).MinWidth(0).
			Radius(kit.RadiusSm).Label(r.Name)
		kit.PressFill(c, who)
		who.Children(func() {
			av := kit.AvatarSpec{Name: r.Name, ID: r.ID, Size: 28, Colors: &a.colors, Square: !dm}
			if dm {
				av = a.avatar(partner, 28)
			} else {
				av.Image = a.avatarPic(r.Avatar)
			}
			kit.RoomIdentity(c, av, isChannel(r))
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(kit.S15).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.Name).FontSize(kit.SizeLabel).FontWeight(kit.WeightSemibold).SingleLine().Shrink(1)
					if !r.Encrypted {
						kit.Pill(c, "Not encrypted")
					}
					if r.Muted {
						ui.Icon(c, kit.IconBellOff).Size(12, 12).TextColor(p.TextFaint).Label(kit.MutedUntilText(r.MutedUntil, a.now))
					}
				})
				switch {
				case dm && partner.Status.Set(a.now):
					kit.StatusLine(c, status(partner.Status), a.now, false)
				case dm && partner.Presence == model.Online:
					ui.Text(c, "Online").FontSize(kit.SizeCaption).TextColor(p.TextMuted)
				case r.Topic != "":
					ui.Text(c, r.Topic+" · "+strconv.Itoa(r.Members)+" members").FontSize(kit.SizeCaption).TextColor(p.TextMuted).SingleLine()
				}
			})
		})
		if who.Clicked() {
			if dm {
				if !a.requestRailProfile(c, partner.ID) {
					a.profileOpen = partner.ID
				}
			} else {
				a.togglePanel(panelInfo)
			}
		}
		if dm {
			open := a.profileOpen == partner.ID && !kit.Compact(c)
			ui.PopoverBase(c, who, &open, func(panel ui.Element) {
				panel.Margin(6, 0, 0, 0).Padding(kit.S4).Radius(kit.RadiusLg).Background(p.Raised).Border(1, p.Border).
					Shadow(0, 12, 32, -6, p.Shadow).Transition(kit.PopIn()).AttachedOrigin()
				a.profileActs(partner.ID, kit.ProfileCard(c, *a.profile(partner.ID), &a.colors, a.now))
			})
			if !open && a.profileOpen == partner.ID && !kit.Compact(c) {
				a.profileOpen = ""
			}
		}
		if kit.IconButton(c, kit.Ghost, kit.IconPhone, "Call").Clicked() {
			a.joinCall(r)
		}
		if !back {
			findKeys := a.workflowKey(findShortcut)
			if findKeys.access(kit.IconButton(c, kit.Ghost, kit.IconSearch, "Find in this chat ("+findKeys.label()+")")).Clicked() {
				if a.find.Open {
					a.closeFind()
				} else {
					a.openFind()
				}
			}
			// Pinned messages, with how many there are in the label.
			pinLabel := "Pinned messages"
			if n := len(a.pinnedEvents(r.ID)); n > 0 {
				pinLabel += " (" + strconv.Itoa(n) + ")"
			}
			pinKeys := a.workflowKey(pinsShortcut)
			if pinKeys.access(kit.IconButton(c, kit.Ghost, kit.IconPin, pinLabel+" — "+pinKeys.label())).
				Label(pinLabel).AccessSelected(a.panel == panelPins).Clicked() {
				a.togglePanel(panelPins)
			}
			if !dm {
				if kit.IconButton(c, kit.Ghost, kit.IconUsers, "Members").Clicked() {
					a.togglePanel(panelMembers)
				}
			}
		}
		// The room's ⋯ opens its panel, with every option and setting,
		// rather than a dropdown (as Element's room options do).
		if kit.IconButton(c, kit.Ghost, kit.IconMore, "Room options").AccessSelected(a.panel == panelInfo).Clicked() {
			a.togglePanel(panelInfo)
		}
	})
}

func (a *App) togglePanel(p panel) {
	if a.panel == p {
		p = panelNone
	}
	a.setRoomPanel(p)
}

// timelineRow builds one row: a separator, a system line, or a message.
func (a *App) timelineRow(c *ui.Context, r model.Room, tr trow, mainTimeline bool) {
	if tr.unread {
		kit.LocalUnreadDivider(c)
		return
	}
	if tr.ev == nil {
		kit.DateSeparator(c, tr.day)
		return
	}
	ev := *tr.ev
	if ev.Kind == model.EventSystem {
		if ev.Call != nil { // a call began or ended: with the time, and how long it lasted
			kit.CallEvent(c, callLineText(ev), ev.Time.Format("15:04"))
			return
		}
		kit.SystemEvent(c, ev.Body)
		return
	}
	sender, _ := a.person(ev.Sender)
	me := ev.Sender == a.src.Me().ID
	m := kit.MessageData{ID: ev.ID, Sender: sender.Name, SenderID: sender.ID, Time: ev.Time.Format("15:04"), TimeFull: fullTime(ev.Time, a.now), First: tr.first,
		Highlight: ev.Mentions, Flash: ev.ID == a.flash, FlashOut: ev.ID == a.flashOut, Edited: ev.Edited, Pending: ev.Pending, Failed: ev.Failed, Error: ev.Error, CanRetry: ev.Failed && a.canRetry(r.ID, ev.ID), Undecryptable: ev.Kind == model.EventUndecryptable,
		Reactions: a.reactions(ev.Reactions), Reply: a.quote(r.ID, ev.ReplyTo), Reveals: a.reveals, Quick: a.quickReactions(),
		LinkAction: a.messageLinkAction,
		Avatar:     a.avatar(sender, 36), Unverified: sender.Trust == model.TrustWarning, ReadBy: a.readers(ev),
		Sent: ev.ID == a.rs.sentID && a.rs.sentID != ""}
	if ev.Thread != nil && a.threadsOn() && !a.inThread {
		m.Thread = a.threadChipOf(ev.Thread)
	}
	if ev.Kind != model.EventUndecryptable {
		m.Doc, m.Media, m.YouTube = a.content(ev)
		m.File = a.fileSpec(ev)
		m.Location, m.Notice = a.locationSpec(ev), ev.Kind == model.EventNotice
		if m.Location != nil {
			m.Doc = nil // the card says what the message does
		}
		if am, ok := audioOf(ev); ok {
			m.Audio = a.audioData(ev, am) // it plays; the file card stays for saving it
		}
		if m.YouTube == nil && len(m.Media) == 0 {
			m.Embed, m.Media = a.timelinePreview(ev, m.Doc)
			if len(m.Media) != 0 {
				m.Doc = nil // a sole Tenor link resolved to a native GIF
			}
		}
	}
	m.Menu = a.msgMenu(ev)
	m.Menu.MarkUnread = mainTimeline && a.canMarkMessageUnread(r.ID, ev)
	if ev.Poll != nil {
		m.Poll = a.pollData(ev.ID, *ev.Poll, me)
	}
	// Your own name and picture open your card too.
	m.Profile, m.ProfileOpen = a.profile(ev.Sender), a.profileMsg == ev.ID
	if e := a.editing(r.ID, ev); e != nil {
		m.Editor = func() {
			a.prepareSuggestions(r.ID, &e.st)
			if kit.EditBox(c, &e.st) {
				a.editStep(r.ID, &e.st)
				c.Invalidate()
			}
		}
	}
	ui.Column(c.Key(ev.ID)).Children(func() {
		act := kit.Message(c, m, &a.colors)
		if act.Profile && a.requestRailProfile(c, ev.Sender) {
			return
		}
		a.messageAct(r.ID, ev, m.Media, act)
	})
}

// messageAct applies what a message asked for.
func (a *App) messageAct(room string, ev model.Event, media []kit.MediaSpec, act kit.MessageAction) {
	switch {
	case act.Retry: // "Try again" on a message that was not sent
		if rt, ok := a.src.(model.Retrier); ok {
			rt.Retry(room, ev.ID)
		}
	case act.Discard: // "Discard" beside it
		if rt, ok := a.src.(model.Retrier); ok {
			rt.Discard(room, ev.ID)
		}
	case act.React != "":
		a.react(room, ev.ID, act.React)
	case act.OpenEmoji:
		a.reactTo = ev.ID
		a.setPickerOpen(true)
		a.picker.Tab = kit.TabEmoji
	case act.Reply:
		d := a.draft(room)
		if d.Editing != "" {
			d.EndEdit() // replying instead: the draft comes back, then takes the quote
		}
		d.Reply = a.quote(room, ev.ID)
		a.replyTo[room] = ev.ID
		d.Focus()
	case act.OpenThread:
		a.openThread(room, ev)
	case act.Audio.Toggle || act.Audio.Seek:
		a.audioAct(ev, act.Audio)
	case act.Menu != kit.MsgNone:
		a.messageChoice(room, ev, act.Menu)
	case act.OpenMedia >= 0:
		a.openMediaViewer(media, act.OpenMedia)
	case act.JumpTo != "":
		a.jumpTo(room, act.JumpTo)
	case act.Download:
		a.downloadFile(ev)
	case act.DismissPreview:
		a.noPreview[ev.ID] = true
	case act.PlayVideo:
		if _, _, yt := a.content(ev); yt != nil {
			a.openURL = "https://www.youtube.com/watch?v=" + yt.ID
		}
	case act.Vote >= 0:
		a.src.Vote(room, ev.ID, act.Vote)
	case act.EndPoll:
		a.src.EndPoll(room, ev.ID)
	case act.Profile:
		if a.profileMsg == ev.ID {
			a.profileMsg = ""
		} else {
			a.profileMsg = ev.ID
		}
	case act.ProfileClosed:
		a.profileMsg = ""
		a.profileActs(ev.Sender, act.ProfileAct)
	case act.ProfileAct.SetColor:
		a.profileActs(ev.Sender, act.ProfileAct)
	}
}

// profileActs applies a profile card's buttons.
func (a *App) profileActs(person string, act kit.ProfileAction) {
	switch {
	case act.SetColor: // the card stays open: the name changes under it
		a.chooseColor(person, act.Color)
	case act.Ignore, act.Unignore:
		a.profileOpen, a.profileMsg, a.profileSheet.Open = "", "", false
		a.setIgnore(person, act.Ignore)
	case act.OpenPicture:
		a.openProfilePicture(person)
	case act.EditColor:
		a.profileOpen, a.profileMsg, a.profileSheet.Open = "", "", false
		a.openNameColor(person)
	case act.EditNote:
		a.openNoteEditor(person)
	case act.Message:
		a.profileOpen, a.profileMsg, a.profileSheet.Open = "", "", false
		a.openDM(person, a.open)
	case act.Call:
		a.profileOpen, a.profileSheet.Open = "", false
		a.openDM(person, func(room string) {
			if r, ok := a.src.Room(room); ok {
				a.openRoom(r.ID, openRoomPassively)
				a.joinCall(r)
			}
		})
	case act.Verify:
		a.profileOpen, a.profileSheet.Open = "", false
		a.openVerification(0)
	case act.EditStatus:
		a.profileOpen, a.profileMsg, a.profileSheet.Open = "", "", false
		a.openStatusEditor(a.src.Me().Status)
	}
}

func (a *App) composerPickerOpen(room string) bool {
	return a.pick != nil && a.picker.Open && a.pickerRoom == room
}

func (a *App) setPickerOpen(open bool) {
	if open && !a.picker.Open && a.pick != nil && a.narrow {
		a.openCover(&a.picker.Open)
	} else {
		a.picker.Open = open
	}
}

// composer is the message field with its picker: Enter sends.
func (a *App) composer(c *ui.Context, r model.Room) {
	if r.ReadOnly {
		// The room's power levels do not let the user write: a bar says so
		// instead of a field that would only fail to send.
		a.picker.Open = false
		kit.ReadOnlyBar(c, "You don't have permission to post in this room")
		return
	}
	st := a.draft(r.ID)
	if st.Reply != nil && a.replyTo[r.ID] != "" {
		// Look up the current event so an asynchronous thumbnail can arrive,
		// and a redaction or changed preview preference can't leave it visible.
		if q := a.quote(r.ID, a.replyTo[r.ID]); q != nil {
			st.Reply = q
		} else {
			st.Reply.Thumbnail, st.Reply.MediaLabel = nil, ""
		}
	}
	if a.focusRoom == r.ID {
		a.focusRoom = ""
		if !kit.Touch(c) { // a phone's keyboard would cover the chat
			st.Focus()
		}
	}
	place := "Message " + r.Name
	if r.Kind == model.KindRoom {
		place = "Message #" + r.Name
	}
	a.typingStep(r.ID, st.Text) // tell the room they are typing
	st.PickerOpen = a.composerPickerOpen(r.ID)
	if e := a.edit; e != nil && e.room == r.ID && e.st.Focused(c) {
		st.Suggest = nil // the inline edit owns autocomplete while it has focus
	} else {
		a.prepareSuggestions(r.ID, st)
	}
	a.voiceStep(r, st)
	var res kit.ComposerResult
	if kit.Compact(c) {
		res = kit.PhoneComposer(c.Key("composer:"+r.ID), st, "Message", &a.colors)
	} else {
		res = kit.Composer(c.Key("composer:"+r.ID), st, place, &a.colors)
	}
	if st.Reply == nil && st.Editing == "" {
		delete(a.replyTo, r.ID)
	}
	a.composerAct(c, r, st, res)
}

func (a *App) composerAct(c *ui.Context, r model.Room, st *kit.ComposerState, res kit.ComposerResult) {
	switch {
	case res.Emoji && res.Unified:
		a.setPickerOpen(!a.picker.Open)
	case res.GIF:
		a.setPickerOpen(!a.picker.Open || a.picker.Tab != kit.TabGIFs)
		a.picker.Tab = kit.TabGIFs
	case res.Emoji:
		a.setPickerOpen(!a.picker.Open || a.picker.Tab != kit.TabEmoji)
		a.picker.Tab = kit.TabEmoji
	case res.Poll:
		a.pollRoom = r.ID
		a.openCover(&a.pollSheet.Open)
	case res.Attach:
		a.pickFiles(r.ID)
	case res.Photo:
		a.pickPhotos(r.ID)
	case res.Camera:
		a.takePhoto(r.ID)
	}
	if res.Pick >= 0 && res.Pick < len(st.Suggest) {
		a.applySuggestion(st, st.Suggest[res.Pick], res.PickKey)
		c.Invalidate() // changed after the build: draw it now, not at the next event
		return         // taking a suggestion is not sending
	}
	if res.EditLast {
		a.editLast(r.ID)
		c.Invalidate()
	}
	if res.Send || res.Paste || res.RemovedFile >= 0 || res.Attach || res.Photo || res.Camera {
		defer c.Invalidate() // these change the draft after the build, too
	}
	if res.Paste {
		a.pasteStep(r.ID)
	}
	if res.RemovedFile >= 0 {
		a.removeFile(r.ID, res.RemovedFile)
	}
	if a.picker.Open {
		a.pickerRoom = r.ID
	}
	if a.pick != nil && a.pickerRoom == r.ID {
		anchor := res.GIFButton
		if (a.picker.Tab == kit.TabEmoji || res.Unified) && res.EmojiButton.Valid() {
			anchor = res.EmojiButton
		}
		m := a.pick.Model(&a.picker)
		a.fillPacks(r.ID, m)
		pr := kit.Picker(c, anchor, &a.picker, m)
		if pr.ImportDiscord {
			a.importDiscordGIFs()
		}
		if a.reactTo != "" && pr.CustomEmoji != nil {
			// A custom emoji picked to react with: the reaction's key is its
			// image's mxc:// URI, its shortcode goes with it.
			if e, ok := a.findPackEmoji(r.ID, pr.CustomEmoji); ok {
				a.reactCustom(r.ID, a.reactTo, e)
			}
			a.reactTo, a.picker.Open = "", false
		} else {
			a.packAct(r.ID, st, pr)
		}
		ch := a.pick.Handle(&a.picker, pr)
		switch {
		case ch.Emoji != "" && a.reactTo != "":
			a.react(r.ID, a.reactTo, ch.Emoji)
			a.reactTo, a.picker.Open = "", false
		case ch.Emoji != "":
			st.Text += ch.Emoji
		case ch.Item != nil:
			// A GIF or sticker is uploaded as a picture (its link where
			// that cannot be).
			a.sendPicked(r.ID, *ch.Item)
			a.picker.Open = false
		}
	}
	if !a.picker.Open {
		a.reactTo = ""
	}
	switch {
	case res.Mic:
		a.startVoice(r.ID)
		c.Invalidate()
	case res.VoiceCancel:
		hapticLight() // thrown away, by the user's own press
		a.endVoice(false)
		c.Invalidate()
	case res.VoiceSend:
		a.endVoice(true)
		c.Invalidate()
	}
	if res.Send && a.editStep(r.ID, st) {
		return // the words replaced a message; nothing new was sent
	}
	if res.Send {
		reply := a.replyTo[r.ID]
		if a.sendFiles(r.ID, reply) {
			reply = "" // the files took the reply; the words follow as their own message
		}
		if hasWords(st.Text) {
			a.src.Send(r.ID, st.Draft(), reply) // with the mentions chosen as links to their people
		}
		st.Text, st.Reply = "", nil
		delete(a.replyTo, r.ID)
		a.visitRoomLatest(r.ID) // to the end, and on reading along from there
		a.listState(r.ID).ScrollToEnd()
	}
}

// ---- Phone ----------------------------------------------------------------

// phoneRoom is a chat on a phone: bubbles on the wallpaper.
func (a *App) phoneRoom(c *ui.Context) {
	p := kit.Of(c)
	r, _ := a.roomByID(a.room)
	if pins, ok := a.src.(model.Pins); ok {
		pins.RefreshPins(r.ID)
	}
	if cs, ok := a.src.(model.CallStates); ok {
		cs.RefreshCall(r.ID)
	}
	col := ui.Column(c).Grow(1).MinHeight(0).Background(p.Wallpaper)
	// Where the page is (its bounds, a frame behind), for a swipe back that is
	// let go: the app slides it out from there (phonenav.go). Not while it is
	// that slide itself.
	if !a.swipeOut {
		a.noteRoomX(col.Bounds().X)
	}
	// The chat blurs as a message's menu opens over it (msgmenu.go), and clears
	// as it closes: the message is drawn sharp above, where it was.
	menuBlur := float32(0)
	if a.msgPop.Open {
		menuBlur = 14
	}
	if sigma := col.AnimateWith("menu-blur", menuBlur, kit.DurBase, kit.EaseOut); sigma > 0.1 {
		col.Blur(sigma)
	}
	col.Children(func() {
		sub := ""
		av := kit.AvatarSpec{Name: r.Name, ID: r.ID, Colors: &a.colors, Square: r.Kind != model.KindDM}
		if r.Kind == model.KindDM {
			pp, _ := a.person(r.Partner)
			av = a.avatar(pp, 0)
			switch {
			case pp.Status.Set(a.now):
				sub = pp.Status.Emoji + " " + pp.Status.Text
			case pp.Presence == model.Online:
				sub = "online"
			}
		} else {
			sub = strconv.Itoa(r.Members) + " members"
		}
		unread := 0
		for _, o := range a.roomList() {
			if o.ID != r.ID && !o.Muted {
				unread += o.Unread
			}
		}
		h := kit.PhoneChatHeader(c, kit.ChatHeader{Title: r.Name, Status: sub, Avatar: av, Unread: unread, Muted: r.Muted})
		switch {
		case h.Back:
			if !a.inSearchHit() || !a.backFromSearch() {
				a.backToPhoneLists()
			}
		case h.Call:
			a.joinCall(r)
		case h.Info:
			if r.Kind == model.KindDM {
				a.openProfileSheet(r.Partner)
			} else {
				a.setRoomPanel(panelInfo)
				a.openCover(&a.roomInfo.Open)
			}
		case h.More:
			a.roomSheetID = r.ID
			a.openCover(&a.roomSheet.Open)
		}
		a.pinnedBanner(c, r, true)
		if a.find.Open && a.find.Room == r.ID {
			a.findBar(c) // the same bar as wide windows, under the header
		}
		a.messageUnreadBar(c, r.ID)
		if a.inCall == r.ID {
			// Keep the call controls and composer reachable when the phone
			// rotates or the keyboard leaves a short viewport.
			_, h := c.Size()
			top, _, bottom, _ := c.SafeArea()
			a.callArea(c, r, min(8*kit.TouchTarget, max(2*kit.TouchTarget, h-top-bottom-3*kit.TouchTarget)))
		} else if r.Call && kit.CallBanner(c, r.CallCount, false) {
			a.joinCall(r)
		}
		rows := a.rows(r.ID)
		a.rs = a.receiptStateOf(r.ID)
		ls := a.listState(r.ID)
		ls.Key = func(i int) any { return rows[i].key }
		a.jumpStep(r.ID, rows, ls)
		a.readLatestStep(c, r, rows, ls, col)
		a.failStep(r.ID, rows)
		a.pageStep(r.ID, ls)
		// The messages, then who is typing: a bubble of its own under the last
		// message, as Messages, WhatsApp and Element X show it. It takes its
		// room (the list is held to its end, so the messages move up for it):
		// floating over the timeline it covered the last message.
		ui.Column(c.Key("ptlarea:" + r.ID)).Grow(1).MinHeight(0).Children(func() {
			padTop, padBottom := timelinePadding(c, kit.S4)
			ui.List(c.Key("ptl:"+r.ID), ls, len(rows), func(i int) { a.safeRow(c, rows[i], func() { a.bubbleRow(c, r, rows, i) }) }).
				Grow(1).Justify(ui.End).Padding(padTop, 0, padBottom, 0)
			if len(r.Typing) > 0 {
				ui.Column(c.Key("ptyping")).Shrink(0).Padding(0, 0, kit.S2, 0).Children(func() {
					if r.Kind == model.KindDM {
						pp, _ := a.person(r.Partner)
						kit.TypingBubbleDirect(c, pp.Name)
					} else {
						kit.TypingBubble(c, typingWho(r.Typing), kit.AvatarSpec{Name: r.Typing[0]}, &a.colors)
					}
				})
			}
			// Away from the newest messages: a small arrow on the right takes
			// you back (the seeking pill, when it shows, takes its place).
			if (!ls.AtEnd() || a.unreadReviewRoom == r.ID) && len(rows) > 0 && !(a.jumpLooking && a.jumpRoom == r.ID) {
				if kit.JumpToLatest(c, r.Unread, r.Mentions) {
					a.visitLatest(c, r.ID, rows)
				}
			}
			a.seekPill(c, r.ID)
		})
		a.composer(c, r)
	})
}

// Give the last message the space normally set aside for the timeline gutter
// when the safe viewport has to fit the composer and its accessories too.
func timelinePadding(c *ui.Context, bottom float32) (float32, float32) {
	if kit.ShortChat(c) {
		return kit.S05, kit.S1
	}
	return kit.S2, bottom
}

// typingWho names who is typing, for the bubble's label: "Kai", "Kai and
// Leo", "Kai and 2 others".
func typingWho(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return names[0] + " and " + strconv.Itoa(len(names)-1) + " others"
}

// bubbleRow is row i of a phone's timeline: a date, a system line, or a
// message bubble.
func (a *App) bubbleRow(c *ui.Context, r model.Room, rows []trow, i int) {
	a.bubbleRowAs(c, r, rows, i, false)
}

// bubbleRowAs is bubbleRow; lifted draws the message again, without gestures
// and without acting on what it asks for, as a phone's menu shows it over the
// blurred chat (msgmenu.go).
func (a *App) bubbleRowAs(c *ui.Context, r model.Room, rows []trow, i int, lifted bool) {
	me := a.src.Me().ID
	tr := rows[i]
	if tr.unread {
		kit.LocalUnreadDivider(c)
		return
	}
	if tr.ev == nil {
		kit.DatePill(c, tr.day)
		return
	}
	ev := *tr.ev
	if ev.Kind == model.EventSystem {
		if ev.Call != nil { // a call began or ended: with the time, and how long it lasted
			kit.CallEvent(c, callLineText(ev), ev.Time.Format("15:04"))
			return
		}
		kit.SystemEvent(c, ev.Body)
		return
	}
	sender, _ := a.person(ev.Sender)
	last := i == len(rows)-1 || rows[i+1].ev == nil || rows[i+1].first
	b := kit.BubbleData{ID: ev.ID, Sender: sender.Name, SenderID: sender.ID, Avatar: a.avatar(sender, 0), Out: ev.Sender == me,
		Time: ev.Time.Format("15:04"), Reactions: a.reactions(ev.Reactions), Reply: a.quote(r.ID, ev.ReplyTo),
		First: tr.first, Last: last, Direct: r.Kind == model.KindDM, Pending: ev.Pending, Failed: ev.Failed, Error: ev.Error, Edited: ev.Edited, MaxWidth: 300,
		CanRetry: ev.Failed && a.canRetry(r.ID, ev.ID)}
	// On the bubble's side, as on desktop: the hollow circle on your last
	// message while nobody has read it (it says only that the server has it, so
	// it shows with Read receipts off too, until somebody answers), and the
	// circles of whoever has read up to a message (only with Read receipts on).
	b.Sent = b.Out && a.rs.sentID != "" && ev.ID == a.rs.sentID
	b.ReadBy = a.readers(ev)
	if ev.Kind != model.EventUndecryptable {
		var yt *kit.YouTubeSpec
		b.Doc, b.Media, yt = a.content(ev)
		b.File = a.fileSpec(ev)
		b.Location, b.Notice = a.locationSpec(ev), ev.Kind == model.EventNotice
		if b.Location != nil {
			b.Doc = nil // the card says what the message does
		}
		if yt == nil && len(b.Media) == 0 {
			b.Embed, b.Media = a.timelinePreview(ev, b.Doc)
			if len(b.Media) != 0 {
				b.Doc = nil
			}
		}
	}
	b.Menu = a.msgMenu(ev)
	if ev.Poll != nil {
		b.Poll = a.pollData(ev.ID, *ev.Poll, b.Out)
	}
	if !b.Out {
		b.Profile, b.ProfileOpen = a.profile(ev.Sender), a.profileMsg == ev.ID
	}
	if lifted {
		b.Plain, b.Menu.Off = true, true
		b.Profile, b.ProfileOpen = nil, false // only to be seen
	} else {
		b.LinkAction = a.messageLinkAction
	}
	key := ev.ID
	if lifted {
		key = "lift:" + ev.ID
	}
	ui.Column(c.Key(key)).Children(func() {
		act := kit.Bubble(c, b, &a.colors, a.reveals)
		if lifted {
			return
		}
		if a.msgPop.Open && ev.ID == a.msgID {
			a.msgPop.At = act.At // the menu draws the message where it is now
		}
		a.messageAct(r.ID, ev, b.Media, act)
	})
}
