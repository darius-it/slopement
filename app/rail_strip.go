package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func (a *App) railHasAccountStrip(compact bool) bool {
	return a.nav.Resolve(compact) == kit.NavRail && a.sidebar && !a.prefs.classicRailAccount
}

func (a *App) railSidebar(c *ui.Context, listWidth float32) {
	if listWidth == 0 {
		a.rail(c, true, true)
		return
	}
	accountStrip := a.railHasAccountStrip(false)
	ui.Column(c.Key("rail-sidebar")).Width(kit.RailWidth + listWidth).Shrink(0).MinHeight(0).
		Background(a.sideBg(c)).Children(func() {
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.rail(c, false, !accountStrip)
			a.railColumn(c, listWidth)
		})
		if accountStrip {
			a.railAccountStrip(c)
		}
	})
}

func (a *App) railSearchRow(c *ui.Context, width float32) {
	// At the narrow desktop breakpoint, leave room for the Search label.
	// Keep the shortcut in the tooltip when its keycap would crowd the row.
	keys := a.workflowKey(switcherShortcut)
	hint := keys.label()
	const searchKeycapMinSidebarWidth = 260
	if width < searchKeycapMinSidebarWidth || keys.mods == workflowMods {
		hint = ""
	}
	// The box is as compact as the icon buttons beside it, and starts where
	// the chat rows' content does (Substack, Threads: https://mobbin.com/screens/6f927b6f-94f0-4c33-a93f-7f0c5d50ea5f).
	ui.Row(c.Key("rail-tools")).Shrink(0).PaddingX(kit.S3).PaddingY(kit.S2).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
		if keys.access(kit.SearchButton(c.Key("search"), "Search", hint)).Height(32).Grow(1).MinWidth(0).
			Tooltip("Search (" + keys.label() + ")").Clicked() {
			a.switcher.Toggle()
		}
		a.badgedInboxButton(c)
		peopleKeys := a.workflowKey(peopleShortcut)
		people := kit.IconButton(c.Key("rail-people"), kit.Ghost, kit.IconUsers, "People ("+peopleKeys.label()+")").
			Label("People").AccessSelected(a.view == viewPeople)
		peopleKeys.access(people)
		peopleAlias.access(people)
		if a.view == viewPeople {
			people.Background(kit.Of(c).AccentSubtle)
		}
		people.OnClick(a.openPeople)
	})
}

func (a *App) badgedInboxButton(c *ui.Context) {
	count := a.inboxCount()
	b := kit.IconButton(c.Key("rail-inbox"), kit.Ghost, kit.IconInbox, a.unreadInboxHint()).
		Label(inboxRailLabel(count)).Description(count.markerDescription())
	a.workflowKey(inboxShortcut).access(b)
	inboxAlias.access(b)
	if count.unread > 0 || count.mentions > 0 || count.marked {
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
		a.openUnreadInbox(c)
	}
}

func (a *App) railSettings(c *ui.Context, side bool) {
	button := kit.IconButton
	if side {
		button = kit.IconButtonSide
	}
	set := button(c.Key("rail-settings"), kit.Ghost, kit.IconSettings, "Settings").Size(36, 36).
		AccessSelected(a.view == viewSettings)
	a.workflowKey(settingsShortcut).access(set)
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
	// Use the composer's bottom inset so the two surfaces share a baseline.
	ui.Row(c.Key("rail-account")).Shrink(0).AlignItems(ui.Center).PaddingX(kit.S15).Gap(kit.S2).
		Margin(0, kit.S3, kit.S4, kit.S3).Radius(kit.RadiusMd).Border(1, p.Border).Background(p.BgInset).Children(func() {
		a.railProfileButton(c, a.src.Me())
		a.railSettings(c, false)
	})
}
