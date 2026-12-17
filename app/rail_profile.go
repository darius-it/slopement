package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func (a *App) editOwnStatus(s kit.Status) {
	if !s.Set(a.now) {
		s = kit.Status{}
	}
	a.statusDraft.Edit(s)
}

// Keep the popover's state with its anchor rather than reopening it when
// the sidebar, layout or account changes.
func (a *App) railProfileButton(c *ui.Context, me model.Person) {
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
	open := ui.Local(b, me.ID, func() bool { return false })
	if b.Clicked() {
		*open = !*open
	}
	ui.PopoverBase(c, b, open, func(panel ui.Element) {
		panel.Label("Your profile and accounts").Width(328).Margin(kit.S3, 0, 0, 0).
			Radius(kit.RadiusLg).Background(p.Raised).Border(1, p.Border).
			Shadow(0, 12, 32, -6, p.Shadow).Transition(kit.PopIn()).AttachedOrigin()
		// Let the whole card scroll in a short window, including its header.
		ui.Scroll(c.Key("rail-profile-card")).MinHeight(0).Padding(kit.S2).Gap(kit.S05).Children(func() {
			ui.Row(c).Padding(kit.S2).Gap(kit.S3).AlignItems(ui.Center).Children(func() {
				picture := ui.ButtonBase(c.Key("view-profile")).Size(44, 44).Shrink(0).Radius(kit.RadiusFull).
					Label("View profile").Tooltip("View profile").HasPopup(ui.PopupDialog).FocusRing(true)
				kit.Pressable(picture)
				picture.Children(func() { kit.Avatar(c, a.avatar(me, 44)).AccessHidden(true) })
				if picture.Clicked() {
					*open = false
					a.profileOpen, a.profileSheet.Open = me.ID, true
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(kit.S05).Children(func() {
					ui.Text(c, me.Name).Role(ui.RoleHeading).FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold).
						SingleLine().Tooltip(me.Name)
					ui.Text(c, me.ID).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Selectable().MinWidth(0)
					if s.Set(a.now) {
						preview := s
						preview.Emoji = kit.StatusMark(s.Emoji)
						kit.StatusLine(c, preview, a.now, true)
					}
				})
			})
			ui.Row(c).Gap(kit.S1).Children(func() {
				if profileAction(c.Key("edit-profile"), kit.IconPencil, "Edit profile").Grow(1).Clicked() {
					*open = false
					a.openProfileSettings()
				}
				label := "Set status…"
				if s.Set(a.now) {
					label = "Edit status…"
				}
				if profileAction(c.Key("edit-status"), kit.IconSmile, label).Grow(1).Clicked() {
					*open = false
					a.editOwnStatus(s)
				}
			})
			if acc := a.accounts; acc != nil && acc.List != nil {
				a.savedAccounts(c, open, acc, me)
			}
		})
	})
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

func (a *App) savedAccounts(c *ui.Context, open *bool, acc *Accounts, me model.Person) {
	p := kit.Of(c)
	ui.Box(c).Height(1).MarginY(kit.S1).Background(p.Border)
	ui.Text(c, "Saved accounts").Role(ui.RoleHeading).PaddingX(kit.S2).
		FontSize(kit.SizeCaption).FontWeight(kit.WeightSemibold).TextColor(p.TextMuted)
	for _, e := range acc.List() {
		ui.Row(c.Key("saved:" + e.User)).MinWidth(0).AlignItems(ui.Center).Children(func() {
			var row ui.Element
			if e.Current {
				row = ui.Row(c).Role(ui.RoleGroup).Label(e.User + ", current account")
			} else {
				row = ui.ButtonBase(c.Key("switch")).Label("Switch to " + e.User).Disabled(acc.Switch == nil).
					FocusRing(true).FocusRingOffset(-2)
				kit.RowFill(c, row, false)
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
			if acc.Remove != nil && kit.IconButton(c.Key("logout"), kit.Ghost, kit.IconLogOut, "Log out of "+e.User).Clicked() {
				*open = false
				a.removing, a.removeAccount.Open = e.User, true
			}
		})
	}
	if acc.Add != nil && profileAction(c.Key("add"), kit.IconPlus, "Add account").Clicked() {
		*open = false
		acc.Add()
	}
}
