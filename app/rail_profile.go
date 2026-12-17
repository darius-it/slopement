package app

import (
	"strings"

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
	var statusInput, nameInput, accountAction ui.Element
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
			acc := a.accounts
			var entries []AccountEntry
			var switchable, jumpToAccounts bool
			if acc != nil && acc.List != nil {
				entries = acc.List()
				for _, e := range entries {
					switchable = switchable || !e.Current && acc.Switch != nil
				}
			}
			nameInput = a.railProfileIdentity(c, me, draft)
			// Keep the primary status actions in view on short windows while
			// the inline name field takes up the header. The same saved
			// account rows remain available below the profile details.
			if !nameInput.Valid() && acc != nil && acc.List != nil && (switchable || acc.Add != nil || acc.Remove != nil && len(entries) > 0) {
				label := "Manage accounts"
				if switchable {
					label = "Switch account"
				}
				jumpToAccounts = profileAction(c.Key("go-to-accounts"), kit.IconUsers, label).Clicked()
			}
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
			a.railProfileDetails(c.Key("details"), me)
			if acc != nil && acc.List != nil {
				target := a.savedAccounts(c, &d.Open, acc, entries, me)
				if jumpToAccounts {
					accountAction = target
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
		case accountAction.Valid():
			accountAction.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter}).Focus()
		case cleared || nameFinished:
			statusInput.Focus()
		case nameInput.Valid():
			nameInput.AutoFocus()
		default:
			statusInput.AutoFocus()
		}
	}
}

func (a *App) railProfileNameEditor(c *ui.Context, me model.Person, edit *railNameEdit) (in ui.Element) {
	ui.Column(c).Gap(kit.S1).Children(func() {
		in = kit.TextField(c.Key("display-name"), &edit.text, "", "Display name").Label("Display name").MinWidth(0)
		ui.Row(c).Gap(kit.S1).Children(func() {
			name := strings.TrimSpace(edit.text)
			canSave := !a.nameSaving && name != "" && name != me.Name
			if (kit.Button(c.Key("save"), kit.Secondary, "Save name", nil).Disabled(!canSave).Clicked() || in.Submitted()) && canSave {
				a.saveName(name, func() {
					// Do not discard newer text typed while this save was pending.
					if strings.TrimSpace(edit.text) == name {
						edit.done = true
					}
				})
			}
			if kit.Button(c.Key("cancel"), kit.Ghost, "Cancel", nil).Clicked() {
				edit.done = true
			}
		})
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
				b := ui.ButtonBase(c.Key("name")).MinWidth(0).Gap(kit.S1).AlignItems(ui.Center).Justify(ui.Start).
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
			ui.Text(c, me.ID).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Selectable().MinWidth(0).SingleLine().Ellipsis("…")
		})
		ui.Row(c.Key("picture-actions")).Shrink(0).Gap(kit.S05).Children(func() {
			if strings.HasPrefix(me.Avatar, "mxc://") && kit.IconButton(c.Key("view-picture"), kit.Ghost, kit.IconEye, "View profile picture").HasPopup(ui.PopupDialog).Clicked() {
				a.openProfilePicture(me.ID)
			}
			if editable && me.Avatar != "" && kit.IconButton(c.Key("remove-picture"), kit.Ghost, kit.IconTrash, "Remove picture").Clicked() {
				a.removeAvatar()
			}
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

func profileAction(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	p := kit.Of(c)
	b := ui.ButtonBase(c).Height(32).Radius(kit.RadiusSm).PaddingX(kit.S2).Gap(kit.S2).
		AlignItems(ui.Center).Justify(ui.Start).Label(label).FocusRing(true).FocusRingOffset(-2)
	kit.RowFill(c, b, false)
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(p.TextMuted)
		ui.Text(c, label).FontSize(kit.SizeBody).TextColor(p.Text).AccessHidden(true)
	})
	return b
}

func (a *App) savedAccounts(c *ui.Context, open *bool, acc *Accounts, entries []AccountEntry, me model.Person) ui.Element {
	p := kit.Of(c)
	var firstSwitch, firstLogout, add ui.Element
	ui.Box(c).Height(1).MarginY(kit.S1).Background(p.Border)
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
			if acc.Remove != nil {
				logout := kit.IconButton(c.Key("logout"), kit.Ghost, kit.IconLogOut, "Log out of "+e.User)
				if !firstLogout.Valid() {
					firstLogout = logout
				}
				if logout.Clicked() {
					*open = false
					a.removing, a.removeAccount.Open = e.User, true
				}
			}
		})
	}
	if acc.Add != nil {
		add = profileAction(c.Key("add"), kit.IconPlus, "Add account")
		if add.Clicked() {
			*open = false
			acc.Add()
		}
	}
	if firstSwitch.Valid() {
		return firstSwitch
	}
	if add.Valid() {
		return add
	}
	return firstLogout
}
