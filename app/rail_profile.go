package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

type railProfileDraft struct {
	status kit.StatusDraft
	name   *railNameEdit
}

type railNameEdit struct {
	text string
	done bool
}

// The native chooser can take the keyboard away and return it before or
// after Dialog.Open completes. Only a blur during this chooser can outlive
// that completion, until the parent window regains focus.
type railPictureChooser struct{ open, lostFocus bool }

func (p *railPictureChooser) protectsFocus() bool {
	return p != nil && (p.open || p.lostFocus)
}

// requestRailProfile routes an in-room click only when the unified footer
// was actually built. Otherwise the caller keeps its original profile route.
func (a *App) requestRailProfile(c *ui.Context, person string) bool {
	if !a.railProfileMounted || person == "" || person != a.src.Me().ID {
		return false
	}
	a.profileOpen, a.profileMsg, a.profileSheet.Open = "", "", false
	a.railProfileRequest = person
	c.Invalidate() // the footer is built before the room that requested it
	return true
}

// Keep the popover's state with its anchor rather than reopening it when
// the sidebar, layout or account changes.
func (a *App) railProfileButton(c *ui.Context, me model.Person) {
	a.railProfileMounted = true
	requested := a.railProfileRequest == me.ID && me.ID != ""
	a.railProfileRequest = ""
	const avatarSize = 36
	p := kit.Of(c)
	s := status(me.Status)
	details := me.Name + " · " + kit.StatusFooterDetails(s, a.now)
	b := ui.ButtonBase(c.Key("rail-profile")).Grow(1).MinWidth(0).Height(avatarSize + kit.S3).
		Gap(kit.S2).Radius(kit.RadiusSm).AlignItems(ui.Center).Justify(ui.Start).
		Label("Account menu").Description(details).Tooltip(details).HasPopup(ui.PopupDialog).
		FocusRing(true).FocusRingOffset(-2)
	kit.RowFill(c, b, false)
	b.Children(func() {
		kit.Avatar(c, a.avatar(me, avatarSize)).AccessHidden(true)
		// Centered on the picture, as Discord's footer: no extra top padding.
		ui.Column(c).Grow(1).MinWidth(0).Justify(ui.Center).AccessHidden(true).Children(func() {
			ui.Text(c, me.Name).MinWidth(0).FontSize(kit.SizeBody).FontWeight(kit.WeightSemibold).
				TextColor(p.Text).SingleLine().Ellipsis("…")
			kit.StatusFooter(c, s, a.now)
		})
	})
	draft := ui.Local(b, me.ID, func() railProfileDraft { return railProfileDraft{} })
	d := &draft.status
	clicked := b.Clicked()
	switch {
	case !d.Open && (requested || clicked):
		a.railPicture = nil
		if requested {
			// A timeline label may not take focus and an overlaid
			// Members row disappears. Use the persistent footer as opener.
			b.Focus()
		}
		if !s.Set(a.now) {
			s = kit.Status{}
		}
		*draft = railProfileDraft{}
		d.Edit(s)
	case clicked && !requested:
		d.Open = false
	}
	var statusInput, nameInput, presenceTrigger, colourTrigger, accountTrigger ui.Element
	var entries []AccountEntry
	acc := a.accounts
	var cleared bool
	nameFinished := draft.name != nil && draft.name.done
	// A centered child dialog is not attached to an element in the popup.
	// Its mouse presses must not count as a click away from the status draft.
	modal := a.viewer || a.nameColorEd.sheet.Open || a.verify.Open
	popup := ui.PopoverBase(c, b, &d.Open, func(panel ui.Element) {
		// Give presses on captions or padding a focus target without adding
		// a Tab stop. The next focus departure still has an origin.
		panel.Label("Your profile and accounts").Width(328).Margin(kit.S3, 0, 0, 0).
			Radius(kit.RadiusMd).Background(p.Raised).Border(1, p.Border).
			Shadow(0, 12, 32, -6, p.Shadow).Transition(kit.PopIn()).AttachedOrigin().TabStop(false)
		// Let the whole card scroll in a short window, including its header.
		ui.Scroll(c.Key("rail-profile-card")).MinHeight(0).Padding(kit.S2).Gap(kit.S2).Children(func() {
			// As Discord's profile card: who you are, the status on its own,
			// then two quiet groups of rows (yours, then accounts).
			nameInput = a.railProfileIdentity(c, me, draft)
			a.railProfileDetails(c.Key("details"), me)
			var act kit.StatusAction
			ui.Column(c.Key("status-card")).Gap(kit.S2).Padding(kit.S2).MarginY(kit.S1).
				Radius(kit.RadiusMd).Background(p.BgInset).Border(1, p.Border).Children(func() {
				act, statusInput = kit.StatusFields(c, d, a.now, true)
			})
			switch {
			case act.Save:
				s := d.Status(a.now)
				a.src.SetStatus(model.Status{Emoji: s.Emoji, Text: s.Text, Until: s.Until})
				d.Open = false
			case act.Clear:
				a.src.SetStatus(model.Status{})
				d.Edit(kit.Status{})
				cleared = true
			}
			_, hasPresence := a.src.(model.SyncPresenceControl)
			hasColour := a.profile(me.ID).Recolor
			if hasPresence || hasColour {
				profileGroup(c.Key("group-you"), func(divide func()) {
					if hasPresence {
						divide()
						presenceTrigger = profileValueAction(c.Key("presence"), kit.IconPresenceActive, "Presence", a.railPresenceLabel(), true)
					}
					if hasColour {
						divide()
						colourTrigger = profileAction(c.Key("colour"), kit.IconPalette, "Name colour", true)
					}
				})
			}
			canLogout := acc != nil && acc.Remove != nil && me.ID != ""
			var label string
			if acc != nil && acc.List != nil {
				entries = acc.List()
				var switchable bool
				for _, e := range entries {
					switchable = switchable || !e.Current && acc.Switch != nil
				}
				if switchable || acc.Add != nil {
					label = "Manage accounts"
					if switchable {
						label = "Switch account"
					}
				}
			}
			if canLogout || label != "" {
				profileGroup(c.Key("group-accounts"), func(divide func()) {
					if label != "" {
						divide()
						accountTrigger = profileAction(c.Key("switch-accounts"), kit.IconUsers, label, true)
					}
					if canLogout {
						divide()
						if profileDangerAction(c.Key("logout"), kit.IconLogOut, "Log out").HasPopup(ui.PopupDialog).Clicked() {
							d.Open = false
							a.removing, a.removeAccount.Open = me.ID, true
						}
					}
				})
			}
		})
	})
	if modal && popup.Valid() && popup.Dismissed() {
		d.Open = true
	}
	// Record the popover's opener before focusing a field, so Escape can
	// return focus to the identity after opening with either mouse or keyboard.
	if d.Open {
		switch {
		case cleared || nameFinished:
			statusInput.Focus()
		case nameInput.Valid():
			nameInput.AutoFocus()
		default:
			statusInput.AutoFocus()
		}
		// Build after the profile panel registers Escape, so the child gets
		// the first Escape even when hover left focus in the status field.
		var sideMenuOpen bool
		if presenceTrigger.Valid() && !modal {
			sideMenuOpen = railSideMenu(c, presenceTrigger, popup, me.ID+":presence", "Presence from this session", "presence-rows", 248,
				func() ui.Element { return a.railPresenceRows(c) })
		}
		if colourTrigger.Valid() && !modal {
			sideMenuOpen = railSideMenu(c, colourTrigger, popup, me.ID+":colour", "Name colour", "colour-rows", 248,
				func() ui.Element { return a.railColourRows(c, me) }) || sideMenuOpen
		}
		if accountTrigger.Valid() && !modal {
			sideMenuOpen = a.railAccountsPopover(c, accountTrigger, popup, &d.Open, acc, entries, me) || sideMenuOpen
		}
		// Only Find can take focus from the profile itself. Keep the other
		// shell shortcuts out of detached overlays, and leave buttons and
		// their menus alone (a Select can keep focus on its trigger).
		if !modal && !sideMenuOpen && !a.railPicture.protectsFocus() && a.view == viewRoom && a.room != "" {
			if _, ok := a.src.(model.Searcher); ok {
				keys := a.workflowKey(findShortcut)
				popup.OnShortcut(keys.mods, keys.key, func() {
					if !d.Open || c.ShortcutRepeated() || !a.allowWorkflowShortcut(c) {
						return
					}
					if popup.Focused() || (statusInput.Focused() && !statusInput.Composing()) || (nameInput.Focused() && !nameInput.Composing()) {
						a.openFind() // the new field takes focus; FocusLeft then closes the profile
					}
				})
			}
		}
		// FocusLeft includes attached popovers, unlike FocusWithin. Check
		// after the editors and submenus have had a chance to take focus.
		// A press on a non-focusable part (e.g. an expiry option) may clear
		// keyboard focus without leaving the popup.
		if !modal && popup.FocusLeft() && !popup.PressedInside() {
			// A surface blur leaves MyGo's saved focus in the profile. A
			// move to another control isn't part of the chooser handoff.
			chooserBlur := a.railPicture.protectsFocus() && (popup.FocusWithin() || b.FocusWithin())
			if !chooserBlur {
				d.Open = false
			}
		}
	}
	if !d.Open {
		a.railPicture = nil
	}
}

// railNameRowHeight is the profile name's row, as a button and as an editor:
// only as tall as the name, so the handle sits right under it.
const railNameRowHeight = 26

func (a *App) railProfileNameEditor(c *ui.Context, me model.Person, edit *railNameEdit) (in ui.Element) {
	// The same height as the name button, so starting to edit moves nothing.
	ui.Row(c).Height(railNameRowHeight).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			in = kit.TextField(c.Key("display-name"), &edit.text, "", "Display name").Label("Display name").MinWidth(0).Height(railNameRowHeight)
		})
		name := strings.TrimSpace(edit.text)
		canSave := !a.nameSaving && name != "" && name != me.Name
		save := kit.IconButton(c.Key("save"), kit.Secondary, kit.IconCheck, "Save name").Size(railNameRowHeight, railNameRowHeight).Disabled(!canSave).FocusRing(true)
		cancel := kit.IconButton(c.Key("cancel"), kit.Ghost, kit.IconX, "Cancel").Size(railNameRowHeight, railNameRowHeight).FocusRing(true)
		if cancel.Clicked() {
			edit.done = true
		} else if (save.Clicked() || in.Submitted()) && canSave {
			a.saveName(name, func() {
				// Do not discard newer text typed while this save was pending.
				if strings.TrimSpace(edit.text) == name {
					edit.done = true
				}
			})
		}
	})
	return in
}

func (a *App) railProfileIdentity(c *ui.Context, me model.Person, draft *railProfileDraft) (nameInput ui.Element) {
	p := kit.Of(c)
	_, editable := a.src.(model.Profile)
	ui.Row(c.Key("identity")).Gap(kit.S3).AlignItems(ui.Center).Children(func() {
		avatar := a.avatar(me, kit.TouchTarget)
		avatar.Animate, avatar.Trust = true, trust(me.Trust)
		if editable {
			// The chooser should return to the same field and caret (or to
			// this button when invoked with the keyboard).
			if kit.AvatarEditor(c.Key("picture"), avatar).Shrink(0).KeepFocus().FocusRing(true).Clicked() &&
				(a.railPicture == nil || !a.railPicture.open) {
				chooser := &railPictureChooser{open: true}
				a.railPicture = chooser
				a.pickAvatar(func() { chooser.open = false })
			}
		} else {
			kit.Avatar(c, avatar).AccessHidden(true)
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			if edit := draft.name; editable && edit != nil && !edit.done {
				nameInput = a.railProfileNameEditor(c.Key("name-editor"), me, edit)
			} else if editable {
				draft.name = nil
				b := ui.ButtonBase(c.Key("name")).Height(railNameRowHeight).MinWidth(0).Gap(kit.S1).AlignItems(ui.Center).Justify(ui.Start).
					Radius(kit.RadiusSm).Label("Change display name").Description(me.Name).
					Tooltip("Change display name").FocusRing(true).FocusRingOffset(-2)
				kit.RowFill(c, b, false)
				b.Children(func() {
					railProfileName(c, me.Name).TextColor(a.colors.Color(p, me.ID)).AccessHidden(true)
					ui.Icon(c, kit.IconPencil).Size(14, 14).Shrink(0).TextColor(p.TextMuted).AccessHidden(true)
				})
				if b.Clicked() {
					draft.name = &railNameEdit{text: me.Name}
				}
			} else {
				railProfileName(c, me.Name).TextColor(a.colors.Color(p, me.ID)).Role(ui.RoleHeading).Tooltip(me.Name)
			}
			// Keep picture actions off the name row so they cannot squeeze
			// the field or look like additional name editing actions.
			ui.Row(c.Key("identity-details")).Gap(kit.S05).AlignItems(ui.Center).Children(func() {
				ui.Text(c, me.ID).Grow(1).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Selectable().MinWidth(0).SingleLine().Ellipsis("…")
				if strings.HasPrefix(me.Avatar, "mxc://") && kit.IconButton(c.Key("view-picture"), kit.Ghost, kit.IconEye, "View profile picture").
					Size(24, 24).FocusRing(true).HasPopup(ui.PopupDialog).Clicked() {
					a.openProfilePicture(me.ID)
				}
				if editable && me.Avatar != "" && kit.IconButton(c.Key("remove-picture"), kit.Ghost, kit.IconTrash, "Remove picture").
					Size(24, 24).FocusRing(true).Clicked() {
					a.removeAvatar()
				}
			})
		})
	})
	return nameInput
}

func (a *App) railProfileDetails(c *ui.Context, me model.Person) {
	p := kit.Of(c)
	spec := a.profile(me.ID)
	ui.Column(c.Key("fields")).Gap(kit.S2).PaddingX(kit.S2).Children(func() {
		if spec.Pronouns != "" {
			ui.Text(c, "Pronouns: "+spec.Pronouns).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Selectable()
		}
		if spec.Nickname != "" && spec.Nickname != me.Name {
			ui.Text(c, "Your nickname: "+spec.Nickname).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Selectable()
		}
		var act kit.ProfileAction
		rest := *spec
		rest.Recolor = false // the name colour lives in its own submenu
		kit.ProfileDetails(c, rest, &act)
		a.profileActs(me.ID, act)
	})
}

func railProfileName(c *ui.Context, name string) ui.Element {
	return ui.Text(c, name).MinWidth(0).FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold).SingleLine().Ellipsis("…")
}

// profileGroup is a quiet inset card of rows with a hairline between them;
// rows calls divide before each row, which draws it from the second on.
func profileGroup(c *ui.Context, rows func(divide func())) {
	p := kit.Of(c)
	ui.Column(c).Padding(kit.S1).Radius(kit.RadiusMd).Background(p.BgInset).Border(1, p.Border).Children(func() {
		n := 0
		rows(func() {
			if n > 0 {
				ui.Box(c).Height(1).Background(p.Border).MarginX(kit.S2).MarginY(kit.S05)
			}
			n++
		})
	})
}

func profileAction(c *ui.Context, icon *ui.SVG, label string, submenu bool) ui.Element {
	return profileValueAction(c, icon, label, "", submenu)
}

// profileValueAction is a profile popup row; value is the current choice,
// shown muted before the chevron of a submenu row ("Presence   Active ›").
func profileValueAction(c *ui.Context, icon *ui.SVG, label, value string, submenu bool) ui.Element {
	return profileRow(c, icon, label, value, submenu, false)
}

// profileDangerAction is a row that ends something (Log out), in the danger colour.
func profileDangerAction(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return profileRow(c, icon, label, "", false, true)
}

func profileRow(c *ui.Context, icon *ui.SVG, label, value string, submenu, danger bool) ui.Element {
	p := kit.Of(c)
	iconColor, textColor := p.TextMuted, p.Text
	if danger {
		iconColor, textColor = p.Danger, p.Danger
	}
	b := ui.ButtonBase(c).Height(32).Radius(kit.RadiusSm).PaddingX(kit.S2).Gap(kit.S2).
		AlignItems(ui.Center).Justify(ui.Start).Label(label).FocusRing(true).FocusRingOffset(-2)
	if value != "" {
		b.Description(value)
	}
	kit.RowFill(c, b, false)
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(iconColor)
		ui.Text(c, label).Grow(1).FontSize(kit.SizeBody).TextColor(textColor).AccessHidden(true)
		if value != "" {
			ui.Text(c, value).FontSize(kit.SizeSmall).TextColor(p.TextMuted).SingleLine().AccessHidden(true)
		}
		if submenu {
			ui.Icon(c, kit.IconChevronR).Size(16, 16).TextColor(p.TextMuted).AccessHidden(true)
		}
	})
	return b
}

type railAccountsMenu struct {
	open, explicit, suppressHover bool
	leaveAt                       time.Time
}

func (a *App) railAccountsPopover(c *ui.Context, trigger, profile ui.Element, open *bool, acc *Accounts, entries []AccountEntry, me model.Person) bool {
	return railSideMenu(c, trigger, profile, me.ID, "Saved accounts", "account-rows", 288, func() ui.Element {
		return a.savedAccounts(c, open, acc, entries, me)
	})
}

// railSideMenu opens a submenu beside the profile popup on hover, click or
// Right/Down, as the saved accounts do; body returns the element to focus first.
func railSideMenu(c *ui.Context, trigger, profile ui.Element, id, label, scroll string, width float32, body func() ui.Element) bool {
	state := ui.Local(trigger, id, func() railAccountsMenu { return railAccountsMenu{} })
	// A trigger scrolled out of the profile must not leave a floating menu.
	r, p := trigger.Bounds(), profile.Bounds()
	if r.H > 0 && (r.Y < p.Y || r.Y+r.H > p.Y+p.H) {
		*state = railAccountsMenu{}
	}
	hover := trigger.Hovered()
	if !hover {
		state.suppressHover = false
	}
	activate := trigger.Clicked() || trigger.Shortcut(0, ui.KeyRight) || trigger.Shortcut(0, ui.KeyDown)
	if activate {
		if state.open && state.explicit {
			*state = railAccountsMenu{suppressHover: hover}
		} else {
			*state = railAccountsMenu{open: true, explicit: true}
		}
	} else if hover && !state.suppressHover {
		state.open = true
	}
	// One side menu at a time: the one the pointer or keys reached last owns
	// the slot, and any other still lingering (its leave delay) closes now,
	// so quick passes over Presence and Name colour never leave two open.
	owner := ui.Local(profile, "side-menu-owner", func() string { return "" })
	switch {
	case state.open && (hover || activate || *owner == ""):
		*owner = id
	case state.open && *owner != id:
		*state = railAccountsMenu{suppressHover: hover}
		c.Invalidate()
	case !state.open && *owner == id:
		*owner = ""
	}
	trigger.HasPopup(ui.PopupDialog).Expanded(state.open)
	var first ui.Element
	colors := kit.Of(c)
	menu := ui.PopoverBase(c, trigger, &state.open, func(panel ui.Element) {
		panel.Label(label).Width(width).
			AttachTo(trigger, ui.AnchorTopRight, ui.AnchorTopLeft).Margin(0, 0, 0, kit.S3+kit.S3).
			Radius(kit.RadiusMd).Background(colors.Raised).Border(1, colors.Border).
			Shadow(0, 12, 32, -6, colors.Shadow)
		ui.Scroll(c.Key(scroll)).MinHeight(0).Padding(kit.S2).Gap(kit.S1).Children(func() {
			first = body()
		})
	})
	if !menu.Valid() {
		return false
	}
	if menu.Shortcut(0, ui.KeyEscape) || menu.Shortcut(0, ui.KeyLeft) || menu.Dismissed() {
		if menu.FocusWithin() && !menu.PressedOutside() {
			trigger.Focus()
		}
		*state = railAccountsMenu{suppressHover: hover}
		c.Invalidate()
		return false
	}
	if activate && state.open && first.Valid() {
		first.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest}).Focus()
	}
	// Match a submenu's pointer travel: keep the small gap traversable,
	// without repeatedly scheduling frames while the pointer is stationary.
	if hover || menu.Hovered() || menu.FocusWithin() || state.explicit {
		state.leaveAt = time.Time{}
	} else {
		const travel = 300 * time.Millisecond
		if state.leaveAt.IsZero() {
			state.leaveAt = c.Now().Add(travel)
		}
		if delay := state.leaveAt.Sub(c.Now()); delay > 0 {
			c.After(delay)
		} else {
			*state = railAccountsMenu{}
			c.Invalidate()
		}
	}
	return state.open
}

func (a *App) savedAccounts(c *ui.Context, open *bool, acc *Accounts, entries []AccountEntry, me model.Person) ui.Element {
	p := kit.Of(c)
	var firstSwitch, add ui.Element
	ui.Text(c, "Saved accounts").Role(ui.RoleHeading).PaddingX(kit.S2).
		FontSize(kit.SizeCaption).FontWeight(kit.WeightSemibold).TextColor(p.TextMuted)
	for _, e := range entries {
		ui.Row(c.Key("saved:" + e.User)).MinWidth(0).AlignItems(ui.Center).Children(func() {
			var row ui.Element
			if e.Current {
				row = ui.Row(c).Role(ui.RoleGroup).Label(e.User + ", current account")
			} else {
				row = ui.ButtonBase(c.Key("switch")).Label("Switch to " + e.User).Disabled(acc.Switch == nil).
					FocusRing(true).FocusRingOffset(-2)
				kit.RowFill(c, row, false)
				if acc.Switch != nil && !firstSwitch.Valid() {
					firstSwitch = row
				}
			}
			row.Grow(1).MinWidth(0).MinHeight(36).Radius(kit.RadiusSm).Tooltip(e.User).
				Padding(kit.S1, kit.S2).Gap(kit.S2).AlignItems(ui.Center).Justify(ui.Start).Children(func() {
				name, _, _ := strings.Cut(strings.TrimPrefix(e.User, "@"), ":")
				spec := kit.AvatarSpec{Name: name, ID: e.User, Size: 24, Colors: &a.colors}
				if e.Current {
					spec = a.avatar(me, 24)
				}
				kit.Avatar(c, spec).AccessHidden(true)
				ui.Text(c, e.User).Grow(1).MinWidth(0).FontSize(kit.SizeSmall).TextColor(p.Text).AccessHidden(true)
				if e.Current {
					ui.Row(c).Shrink(0).Gap(kit.S1).AlignItems(ui.Center).AccessHidden(true).Children(func() {
						ui.Icon(c, kit.IconCheck).Size(12, 12).TextColor(p.AccentStrong)
						ui.Text(c, "Current").FontSize(kit.SizeCaption).TextColor(p.AccentStrong)
					})
				}
			})
			if !e.Current && acc.Switch != nil && row.Clicked() {
				*open = false
				acc.Switch(e.User)
			}
		})
	}
	if acc.Add != nil {
		add = profileAction(c.Key("add"), kit.IconPlus, "Add account", false)
		if add.Clicked() {
			*open = false
			acc.Add()
		}
	}
	if firstSwitch.Valid() {
		return firstSwitch
	}
	return add
}
