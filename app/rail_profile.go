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
		ui.Column(c).Grow(1).MinWidth(0).Padding(kit.S05, 0, 0, 0).AccessHidden(true).Children(func() {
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
	var statusInput, nameInput, presenceHelp, accountTrigger ui.Element
	var entries []AccountEntry
	acc := a.accounts
	var cleared bool
	nameFinished := draft.name != nil && draft.name.done
	// A centered child dialog is not attached to an element in the popup.
	// Its mouse presses must not count as a click away from the status draft.
	modal := a.viewer || a.nameColorEd.sheet.Open || a.verify.Open
	popup := ui.PopoverBase(c, b, &d.Open, func(panel ui.Element) {
		panel.Label("Your profile and accounts").Width(328).Margin(kit.S3, 0, 0, 0).
			Radius(kit.RadiusMd).Background(p.Raised).Border(1, p.Border).
			Shadow(0, 12, 32, -6, p.Shadow).Transition(kit.PopIn()).AttachedOrigin()
		// Let the whole card scroll in a short window, including its header.
		ui.Scroll(c.Key("rail-profile-card")).MinHeight(0).Padding(kit.S2).Gap(kit.S2).Children(func() {
			nameInput = a.railProfileIdentity(c, me, draft)
			var act kit.StatusAction
			act, statusInput = kit.StatusFields(c, d, a.now, true)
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
			presenceHelp = a.railPresence(c.Key("sync-presence"))
			a.railProfileDetails(c.Key("details"), me)
			if acc != nil && acc.Remove != nil && me.ID != "" {
				if profileAction(c.Key("logout"), kit.IconLogOut, "Log out", false).HasPopup(ui.PopupDialog).Clicked() {
					d.Open = false
					a.removing, a.removeAccount.Open = me.ID, true
				}
			}
			if acc != nil && acc.List != nil {
				entries = acc.List()
				var switchable bool
				for _, e := range entries {
					switchable = switchable || !e.Current && acc.Switch != nil
				}
				if switchable || acc.Add != nil {
					label := "Manage accounts"
					if switchable {
						label = "Switch account"
					}
					accountTrigger = profileAction(c.Key("switch-accounts"), kit.IconUsers, label, true)
				}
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
		if presenceHelp.Valid() && !modal {
			railPresenceHelp(c, presenceHelp)
		}
		if accountTrigger.Valid() && !modal {
			a.railAccountsPopover(c, accountTrigger, popup, &d.Open, acc, entries, me)
		}
	}
}

func (a *App) railProfileNameEditor(c *ui.Context, me model.Person, edit *railNameEdit) (in ui.Element) {
	ui.Row(c).Height(kit.RowCompact).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			in = kit.TextField(c.Key("display-name"), &edit.text, "", "Display name").Label("Display name").MinWidth(0)
		})
		name := strings.TrimSpace(edit.text)
		canSave := !a.nameSaving && name != "" && name != me.Name
		save := kit.IconButton(c.Key("save"), kit.Secondary, kit.IconCheck, "Save name").Disabled(!canSave).FocusRing(true)
		cancel := kit.IconButton(c.Key("cancel"), kit.Ghost, kit.IconX, "Cancel").FocusRing(true)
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
			if kit.AvatarEditor(c.Key("picture"), avatar).Shrink(0).FocusRing(true).Clicked() {
				a.pickAvatar()
			}
		} else {
			kit.Avatar(c, avatar).AccessHidden(true)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(kit.S05).Children(func() {
			if edit := draft.name; editable && edit != nil && !edit.done {
				nameInput = a.railProfileNameEditor(c.Key("name-editor"), me, edit)
			} else if editable {
				draft.name = nil
				b := ui.ButtonBase(c.Key("name")).Height(kit.RowCompact).MinWidth(0).Gap(kit.S1).AlignItems(ui.Center).Justify(ui.Start).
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
		kit.ProfileDetails(c, *spec, &act)
		a.profileActs(me.ID, act)
	})
}

func railProfileName(c *ui.Context, name string) ui.Element {
	return ui.Text(c, name).MinWidth(0).FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold).SingleLine().Ellipsis("…")
}

func profileAction(c *ui.Context, icon *ui.SVG, label string, submenu bool) ui.Element {
	p := kit.Of(c)
	b := ui.ButtonBase(c).Height(32).Radius(kit.RadiusSm).PaddingX(kit.S2).Gap(kit.S2).
		AlignItems(ui.Center).Justify(ui.Start).Label(label).FocusRing(true).FocusRingOffset(-2)
	kit.RowFill(c, b, false)
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(p.TextMuted)
		ui.Text(c, label).Grow(1).FontSize(kit.SizeBody).TextColor(p.Text).AccessHidden(true)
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

func (a *App) railAccountsPopover(c *ui.Context, trigger, profile ui.Element, open *bool, acc *Accounts, entries []AccountEntry, me model.Person) {
	state := ui.Local(trigger, me.ID, func() railAccountsMenu { return railAccountsMenu{} })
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
	trigger.HasPopup(ui.PopupDialog).Expanded(state.open)
	var first ui.Element
	colors := kit.Of(c)
	menu := ui.PopoverBase(c, trigger, &state.open, func(panel ui.Element) {
		panel.Label("Saved accounts").Width(288).
			AttachTo(trigger, ui.AnchorTopRight, ui.AnchorTopLeft).Margin(0, 0, 0, kit.S3).
			Radius(kit.RadiusMd).Background(colors.Raised).Border(1, colors.Border).
			Shadow(0, 12, 32, -6, colors.Shadow)
		ui.Scroll(c.Key("account-rows")).MinHeight(0).Padding(kit.S2).Gap(kit.S1).Children(func() {
			first = a.savedAccounts(c, open, acc, entries, me)
		})
	})
	if !menu.Valid() {
		return
	}
	if menu.Shortcut(0, ui.KeyEscape) || menu.Shortcut(0, ui.KeyLeft) || menu.Dismissed() {
		if menu.FocusWithin() && !menu.PressedOutside() {
			trigger.Focus()
		}
		*state = railAccountsMenu{suppressHover: hover}
		c.Invalidate()
		return
	}
	if activate && state.open && *open && first.Valid() {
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
