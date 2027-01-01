package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// overlays are the dialogs, sheets and popovers any screen can open.
func (a *App) overlays(c *ui.Context) {
	a.switcherOverlay(c)
	a.unreadInboxPopup(c)

	me := a.src.Me()
	switch act := kit.StatusEditor(c, &a.statusDraft, a.avatar(me, 0), me.Name, a.now); {
	case act.Save:
		s := a.statusDraft.Status(a.now)
		a.src.SetStatus(model.Status{Emoji: s.Emoji, Text: s.Text, Until: s.Until})
	case act.Clear:
		a.src.SetStatus(model.Status{})
	}

	if kit.PollDialog(c, &a.pollSheet, &a.pollDraft) {
		d := a.pollDraft
		pl := model.Poll{Question: d.Question, Multiple: d.Multiple, Hidden: d.Hidden}
		if du := kit.PollDurations[d.Duration].For; du > 0 {
			pl.Ends = a.now.Add(du)
		}
		for _, an := range d.Answers {
			if an != "" {
				pl.Answers = append(pl.Answers, model.PollAnswer{Text: an})
			}
		}
		a.src.CreatePoll(a.pollRoom, pl)
		a.pollDraft = kit.NewPollDraft()
	}

	// A person's card opened from People, members, or a phone header.
	if a.profileSheet.Open && a.profileOpen != "" {
		spec := a.profile(a.profileOpen)
		person := a.profileOpen
		body := func() { a.profileActs(person, kit.ProfileCard(c, *spec, &a.colors, a.now)) }
		if kit.Compact(c) {
			kit.Sheet(c, &a.profileSheet, "", body)
		} else {
			kit.Dialog(c, &a.profileSheet.Open, "", 340, body)
		}
	} else if a.profileSheet.Open {
		a.profileSheet.Open = false
	}

	if r, ok := a.src.Room(a.leaving); ok {
		if done, yes := kit.Confirm(c, &a.leave, kit.ConfirmSpec{
			Title:   "Leave " + r.Name + "?",
			Body:    "You can rejoin later if it's public, or if someone invites you. Its history stays on the server.",
			Confirm: "Leave", Danger: true,
		}); done {
			if yes {
				a.leaveRoom(r)
			}
			a.leaving = ""
		}
	}

	a.deleteDialog(c)
	a.removeAccountDialog(c)
	a.roomsOverlays(c)
	kit.MediaViewer(c, &a.viewer, a.viewerItems, &a.viewerAt)
	a.verifyDialog(c)
	a.keysDialogView(c)
	a.sourceDialogView(c)
	a.editHistoryView(c)
	a.updateDialogView(c)
	a.noteEditorView(c)
	a.nameColorEditorView(c)
	a.roomNickView(c)
	a.forwardDialogView(c)
	a.shareDialogView(c)
	a.phoneSheets(c)
}

func (a *App) confirmLeaveRoom(room string) {
	a.leaving = room
	a.openCover(&a.leave.Open)
}

func (a *App) openProfileSheet(person string) {
	a.profileOpen = person
	a.openCover(&a.profileSheet.Open)
}

func (a *App) openMediaViewer(items []kit.MediaSpec, index int) {
	a.viewerItems, a.viewerAt = items, index
	a.openCover(&a.viewer)
}

func (a *App) openStatusEditor(st model.Status) {
	a.cancelPendingRoomVisits()
	// Start a fresh draft for a locally hidden status. The source retains the
	// public status until the user explicitly saves a replacement or clears it.
	if !st.Set(a.now) {
		st = model.Status{}
	}
	a.statusDraft.Edit(status(st))
}

func (a *App) openVerification(step int) {
	a.verifyStep = step
	a.openCover(&a.verify.Open)
}

func (a *App) toggleSwitcher() {
	if !a.switcher.Open {
		a.cancelPendingRoomVisits()
	}
	a.switcher.Toggle()
}

// leaveRoom leaves a room: it goes from the lists at once, and a community
// that offers it under "More to join" offers it again.
func (a *App) leaveRoom(r model.Room) {
	delete(a.justJoined, r.ID)
	a.src.Leave(r.ID)
	if a.room == r.ID {
		a.room, a.panel = "", panelNone
	}
}

// switcherOverlay is the ⌘K switcher over rooms, people and communities.
func (a *App) switcherOverlay(c *ui.Context) {
	if !a.switcher.Open {
		return
	}
	recent := map[string]int{}
	for i, id := range a.lastRooms {
		recent[id] = i
	}
	rank := func(id string) int {
		if i, ok := recent[id]; ok {
			return i
		}
		return 100
	}
	var items []kit.SwitcherItem
	for _, r := range a.roomList() {
		it := kit.SwitcherItem{ID: r.ID, Name: r.Name, Unread: r.Unread, Unseen: r.Unseen && !r.Muted, Mention: r.Mentions, Recent: rank(r.ID),
			Avatar: kit.AvatarSpec{Name: r.Name, ID: r.ID, Colors: &a.colors}}
		switch r.Kind {
		case model.KindDM:
			it.Kind, it.Sub, it.Alias = kit.KindPerson, r.Partner, r.Partner
		default:
			it.Kind = kit.KindRoom
			if cm, ok := a.communityOf(r.Community); ok {
				it.Sub = cm.Name
			}
			it.Alias = "#" + r.Name
		}
		items = append(items, it)
	}
	for _, cm := range a.src.Communities() {
		items = append(items, kit.SwitcherItem{ID: cm.ID, Name: cm.Name, Kind: kit.KindSpace, Recent: 200,
			Avatar: kit.AvatarSpec{Name: cm.Name, ID: cm.ID, Square: true}})
	}
	chosen, searchMsgs := kit.Switcher(c, &a.switcher, items, &a.colors, func(panel ui.Element) bool {
		return a.workflowKey(switcherShortcut).closes(c, panel)
	})
	switch {
	case chosen != nil && chosen.Kind == kit.KindSpace:
		a.chooseScope(chosen.ID)
		a.tab, a.view, a.phoneTab = 1, viewRoom, 1
	case chosen != nil:
		if r, ok := a.src.Room(chosen.ID); ok {
			a.chooseRoomScope(r.Community)
			a.open(chosen.ID)
		}
	case searchMsgs:
		a.openSearch(a.switcher.Query) // what was typed is what is searched
	}
}

// verifyDialog walks through verifying this session, on the source's
// Verify (the crypto layer's real flow; the mock's fake walks the same
// screens). An incoming request opens it by itself.
func (a *App) verifyDialog(c *ui.Context) {
	v := a.verifier
	if v == nil {
		a.verify.Open = false
		return
	}
	st := v.State()
	// Unverified with messages that cannot be read: the prompt shows once
	// a run (declining it leaves the banner in the room and the settings
	// entry), never nagging.
	if st.Needed && !a.verifyAsked {
		a.verifyAsked = true
		a.openCover(&a.verify.Open)
	}
	if st.Phase == model.VerifyAsked && !a.verify.Open {
		a.openCover(&a.verify.Open)
	}
	if !a.verify.Open {
		return
	}
	err := func() { // one quiet line, on whichever screen says why
		if st.Err != "" {
			ui.Text(c, st.Err).FontSize(kit.SizeSmall).TextColor(kit.Of(c).Danger).TextAlign(ui.Center)
		}
	}
	body := func() {
		// The key entry is a step of its own until submitted.
		if a.verifyStep == 1 {
			if kit.VerifyKey(c, &a.verifyKey, st.Phase == model.VerifyWorking) {
				a.verifyStep = 0
				v.UseKey(a.verifyKey)
				a.verifyKey = ""
			}
			err()
			return
		}
		switch st.Phase {
		case model.VerifyAsked:
			accept, decline := kit.VerifyAsk(c, st.From)
			switch {
			case accept:
				v.Accept()
			case decline:
				v.Decline()
			}
		case model.VerifyWaiting:
			if kit.VerifyWait(c) {
				v.Decline()
			}
		case model.VerifyEmoji:
			switch kit.VerifyEmoji(c, st.From, sasOf(st.Emoji)) {
			case kit.VerifyMatch:
				v.Confirm(true)
			case kit.VerifyMismatch:
				v.Confirm(false)
			}
		case model.VerifyWorking:
			p := kit.Of(c)
			ui.Column(c).AlignItems(ui.Center).Gap(kit.S3).Padding(kit.S4).Children(func() {
				ui.Icon(c, kit.IconShield).Size(40, 40).TextColor(p.Accent)
				ui.Text(c, "Working…").FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold)
				if st.From != "" {
					ui.Text(c, "With "+st.From).FontSize(kit.SizeSmall).TextColor(p.TextMuted)
				}
			})
		case model.VerifyDone:
			p := kit.Of(c)
			ui.Column(c).AlignItems(ui.Center).Gap(kit.S3).Padding(kit.S4).Children(func() {
				ui.Icon(c, kit.IconShield).Size(40, 40).TextColor(p.Success)
				ui.Text(c, "This session is verified").FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold)
				if st.Err != "" { // the backup note: verified, history pending
					ui.Text(c, st.Err).FontSize(kit.SizeSmall).TextColor(p.TextMuted).TextAlign(ui.Center)
				} else {
					ui.Text(c, "Your encrypted messages will appear as the keys arrive.").
						FontSize(kit.SizeSmall).TextColor(p.TextMuted).TextAlign(ui.Center)
				}
				if kit.Button(c, kit.Primary, "Done", nil).Clicked() {
					a.verify.Open = false
				}
			})
		default: // idle: how to verify
			switch kit.VerifyStart(c) {
			case kit.VerifyWithDevice:
				v.BeginWithDevice()
			case kit.VerifyWithKey:
				a.verifyStep = 1
			case kit.VerifyReset:
				a.verify.Open = false
				if _, ok := a.src.(model.IdentityResetter); ok {
					a.openKeys(keysReset)
				} else {
					a.toast = soonMsg
				}
			}
			err()
		}
	}
	if kit.Compact(c) {
		kit.Sheet(c, &a.verify, "Verify this session", body)
	} else {
		kit.Dialog(c, &a.verify.Open, "Verify this session", 460, body)
	}
}

// sasOf maps the model's emoji to the kit's.
func sasOf(emoji []model.SASEmoji) []kit.SASEmoji {
	out := make([]kit.SASEmoji, len(emoji))
	for i, e := range emoji {
		out[i] = kit.SASEmoji{Emoji: e.Emoji, Name: e.Name}
	}
	return out
}

// phoneSheets are the phone's sheets: a room's actions and its info.
// panelSheetView shows the pins or the open thread in a sheet on phones: a
// side panel has no room there. The panel that is set opens it (a thread chip,
// the room sheet's Pinned messages); closing the sheet clears the panel.
func (a *App) panelSheetView(c *ui.Context, r model.Room) {
	want := compactPanelSheet(a.panel)
	if want && a.panelShown != a.panel {
		a.panelSheet.Open, a.panelShown = true, a.panel
	}
	if !want && a.panelShown != panelNone {
		a.panelSheet.Open, a.panelShown = false, panelNone
	}
	title := "Pinned messages"
	if a.panelShown == panelThread {
		title = "Thread"
	}
	// 460 DIPs, but never more than the sheet can show on a short screen
	// (landscape, or the keyboard up): a taller body is cut off, not scrolled.
	_, wh := c.Size()
	_, _, safeBottom, _ := c.SafeArea()
	bodyH := min(460, wh*0.6-safeBottom)
	kit.Sheet(c, &a.panelSheet, title, func() {
		switch a.panelShown {
		case panelThread:
			ui.Column(c.Key("pthread")).Height(bodyH).Children(func() { a.threadPanel(c, r) })
		case panelPins:
			ui.Scroll(c.Key("ppins:" + r.ID)).Height(bodyH).Gap(kit.S3).Children(func() { a.pinsPanel(c, r) })
		}
	})
	if !a.panelSheet.Open && a.panelShown != panelNone && want {
		a.panel, a.panelShown = panelNone, panelNone // closed by the user
	}
}

func (a *App) phoneSheets(c *ui.Context) {
	a.messageMenuView(c)
	if r, ok := a.src.Room(a.roomSheetID); ok {
		kit.Sheet(c, &a.roomSheet, r.Name, func() {
			st := a.menuState(r)
			row := func(icon *ui.SVG, title string, act kit.RoomAction) {
				if kit.ChoiceRow(c, icon, title, "").Clicked() {
					a.roomAction(r.ID, act)
					a.roomSheet.Open = false
				}
			}
			if st.Unread {
				row(kit.IconCheck, "Mark as read", kit.RoomAction{MarkRead: true})
			}
			fav := "Favourite"
			if st.Favourite {
				fav = "Remove from favourites"
			}
			if r.ID == a.room {
				// What wide windows have on the toolbar and in a side panel.
				if _, ok := a.src.(model.Searcher); ok {
					if kit.ChoiceRow(c, kit.IconSearch, "Find in chat", "").Clicked() {
						a.openFind()
						a.roomSheet.Open = false
					}
				}
				if kit.ChoiceRow(c, kit.IconPin, "Pinned messages", "").Clicked() {
					a.setRoomPanel(panelPins)
					a.roomSheet.Open = false
				}
			}
			if _, ok := a.roomManager(); ok && r.Kind != model.KindDM {
				if kit.ChoiceRow(c, kit.IconUser, "Invite people", "").Clicked() {
					a.roomSheet.Open = false
					a.openInvite(r.ID)
					c.Invalidate()
				}
			}
			row(kit.IconStar, fav, kit.RoomAction{ToggleFav: true})
			for i, name := range kit.NotifyLevelNames {
				if st.Level != i {
					row(kit.IconBell, "Notify: "+name, kit.RoomAction{SetLevel: true, Level: i})
				}
			}
			if st.Muted {
				row(kit.IconBell, "Unmute", kit.RoomAction{Unmute: true})
			} else if d := kit.MuteList(c, a.now); d != nil {
				a.roomAction(r.ID, kit.RoomAction{Mute: d})
				a.roomSheet.Open = false
			}
			if st.CanRename {
				row(kit.IconPencil, "Private name…", kit.RoomAction{Rename: true})
			}
			row(kit.IconLink, "Copy link", kit.RoomAction{CopyLink: true})
			row(kit.IconLogOut, "Leave", kit.RoomAction{Leave: true})
		})
	}
	if r, ok := a.src.Room(a.room); ok && kit.Compact(c) {
		kit.Sheet(c, &a.roomInfo, "", func() { a.roomInfoBody(c, r) })
		a.panelSheetView(c, r)
	}
}
