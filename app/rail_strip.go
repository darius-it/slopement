package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func (a *App) railSidebar(c *ui.Context, listWidth float32) {
	if listWidth == 0 {
		a.rail(c, true, true)
		return
	}
	ui.Column(c.Key("rail-sidebar")).Width(kit.RailWidth + listWidth).Shrink(0).MinHeight(0).
		Background(a.sideBg(c)).Children(func() {
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				a.rail(c, false, a.prefs.classicRailAccount)
				a.railColumn(c, listWidth)
			})
			if !a.prefs.classicRailAccount {
				a.railAccountStrip(c)
			}
		})
}

func (a *App) railSearchRow(c *ui.Context) {
	ui.Row(c.Key("rail-tools")).Shrink(0).PaddingX(kit.S2).PaddingY(kit.S1).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
		if kit.SearchButton(c.Key("search"), "Search", kit.CmdK()).Grow(1).MinWidth(0).Clicked() {
			a.switcher.Toggle()
		}
		a.badgedInboxButton(c)
	})
}

func (a *App) badgedInboxButton(c *ui.Context) {
	count := a.inboxCount()
	b := kit.IconButton(c.Key("rail-inbox"), kit.Ghost, kit.IconInbox, "Open unread inbox").
		Label(inboxRailLabel(count)).AccessSelected(a.view == viewUnreadInbox)
	if a.view == viewUnreadInbox {
		b.Background(kit.Of(c).AccentSubtle)
	}
	if count.unread > 0 || count.mentions > 0 {
		b.Children(func() {
			ui.Box(c).Attach(ui.AnchorTopRight, ui.AnchorTopRight).Top(-1).Left(2).PassThrough().AccessHidden(true).Children(func() {
				if count.mentions > 0 {
					kit.Pill(c, strconv.Itoa(count.mentions))
				} else {
					kit.Dot(c, false)
				}
			})
		})
	}
	if b.Clicked() {
		a.openUnreadInbox()
	}
}

func (a *App) railSettings(c *ui.Context, side bool) {
	button := kit.IconButton
	if side {
		button = kit.IconButtonSide
	}
	set := button(c.Key("rail-settings"), kit.Ghost, kit.IconSettings, "Settings").Size(36, 36).
		AccessSelected(a.view == viewSettings)
	if a.view == viewSettings {
		set.Background(kit.Of(c).AccentSubtle)
	}
	if set.Clicked() {
		if a.view == viewSettings {
			a.view = viewRoom
		} else {
			a.view = viewSettings
		}
	}
}

func (a *App) railAccountStrip(c *ui.Context) {
	p := kit.Of(c)
	person := a.src.Me()
	// Let the two 24-DIP actions set the height. Use the composer's bottom
	// inset so the two surfaces share a baseline.
	ui.Row(c.Key("rail-account")).Shrink(0).AlignItems(ui.Center).PaddingX(kit.S15).Gap(kit.S2).
		Margin(0, kit.S3, kit.S4, kit.S3).Radius(kit.RadiusMd).Border(1, p.Border).Background(p.BgInset).Children(func() {
		a.railProfileButton(c, person)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			name := ui.ButtonBase(c.Key("rail-profile")).Height(24).MinWidth(0).Radius(kit.RadiusSm).
				AlignItems(ui.Center).Justify(ui.Start).Label("Edit profile: " + person.Name).
				Tooltip(person.Name).FocusRing(true).FocusRingOffset(-2)
			kit.RowFill(c, name, false)
			name.Children(func() {
				ui.Text(c, person.Name).Grow(1).MinWidth(0).FontSize(kit.SizeBody).FontWeight(kit.WeightSemibold).
					TextColor(p.Text).SingleLine().Ellipsis("…").AccessHidden(true)
			})
			if name.Clicked() {
				a.openProfileSettings()
			}
			me := status(person.Status)
			if kit.StatusFooter(c, me, a.now).Clicked() {
				a.editOwnStatus(me)
			}
		})
		a.railSettings(c, false)
	})
}
