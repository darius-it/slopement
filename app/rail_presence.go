package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const railPresenceHint = "Passive doesn't advertise presence through sync. You stay connected; it doesn't set you offline or make you invisible. Other devices and actions like sending messages can still affect what others see."

func railPresenceHelpOpen(help ui.Element) *bool {
	return ui.Local(help, "presence-help", func() bool { return false })
}

func (a *App) railPresence(c *ui.Context) (help ui.Element) {
	src, ok := a.src.(model.SyncPresenceControl)
	if !ok {
		return help
	}
	choice := src.SyncPresence()
	p := kit.Of(c)
	const title = "Presence from this session"
	ui.Column(c).PaddingEnd(kit.S1).Gap(kit.S1).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(kit.S1).Children(func() {
			ui.Text(c, title).Role(ui.RoleHeading).FontSize(kit.SizeSmall).FontWeight(kit.WeightSemibold).TextColor(p.Text)
			ui.Spacer(c)
			help = ui.ButtonBase(c.Key("help")).Size(24, 24).Radius(kit.RadiusSm).
				AlignItems(ui.Center).Justify(ui.Center).Label("About presence").Description(railPresenceHint).
				FocusRing(true).FocusRingOffset(-2).HasPopup(ui.PopupDialog)
			kit.RowFill(c, help, false)
			help.Children(func() { ui.Icon(c, kit.IconHelp).Size(14, 14).TextColor(p.TextMuted).AccessHidden(true) })
			// Claim Escape on the focused anchor before the parent panel's
			// overlay shortcut. The child popover handles unfocused Escape.
			if open := railPresenceHelpOpen(help); *open && help.Shortcut(0, ui.KeyEscape) {
				*open = false
			}
		})
		ui.Row(c).Gap(kit.S1).Role(ui.RoleGroup).Label(title).Children(func() {
			for _, item := range [...]struct {
				label string
				mode  model.SyncPresence
				icon  *ui.SVG
				color ui.Color
			}{
				{"Active", model.SyncPresenceActive, kit.IconPresenceActive, p.Success},
				{"Unavailable", model.SyncPresenceIdle, kit.IconPresenceUnavailable, p.Warning},
				{"Passive", model.SyncPresencePassive, kit.IconPresencePassive, p.TextMuted},
			} {
				selected := choice == item.mode
				// Keep focus in the status editor on pointer activation. Tab
				// and Enter still reach and activate each mode.
				b := ui.ButtonBase(c.Key(item.mode)).Height(kit.RowCompact).Grow(1).PaddingX(kit.S1).Gap(kit.S1).
					AlignItems(ui.Center).Justify(ui.Center).Radius(kit.RadiusSm).KeepFocus().FocusRing(true).FocusRingOffset(-2).
					Label(item.label).Role(ui.RoleToggleButton).Checked(selected)
				kit.RowFill(c, b, selected)
				if selected {
					b.Border(1, p.AccentStrong)
				}
				b.Children(func() {
					ui.Icon(c, item.icon).Size(14, 14).Shrink(0).TextColor(item.color).AccessHidden(true)
					ui.Text(c, item.label).FontSize(kit.SizeSmall).TextColor(p.Text).SingleLine().AccessHidden(true)
				})
				b.OnClick(func() {
					if src.SyncPresence() != item.mode && src.SetSyncPresence(item.mode) {
						c.Invalidate()
					}
				})
			}
		})
	})
	return help
}

func railPresenceHelp(c *ui.Context, help ui.Element) {
	open := railPresenceHelpOpen(help)
	help.OnClick(func() {
		*open = !*open
		c.Invalidate()
	})
	help.Expanded(*open)
	p := kit.Of(c)
	body := func(panel ui.Element) {
		panel.AttachTo(help, ui.AnchorTopRight, ui.AnchorTopLeft).Margin(0, 0, 0, kit.S4).
			Width(240).Padding(kit.S2, kit.S3).Radius(kit.RadiusSm).
			Background(p.Raised).Border(1, p.Border).Shadow(0, 8, 24, -4, p.Shadow)
		panel.Children(func() {
			ui.Text(c, railPresenceHint).FontSize(kit.SizeSmall).TextColor(p.Text)
		})
	}
	panel := ui.PopoverBase(c, help, open, func(panel ui.Element) {
		panel.Label("Presence help")
		body(panel)
	})
	if panel.Valid() {
		help.Controls(panel)
	}
	if !*open {
		ui.TooltipBase(c, help, body)
	}
}
