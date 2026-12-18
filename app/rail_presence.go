package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const railPresenceHint = "Passive doesn't advertise presence through sync. You stay connected; it doesn't set you offline or make you invisible. Other devices and actions like sending messages can still affect what others see."

type railPresenceMode struct {
	label string
	mode  model.SyncPresence
	icon  *ui.SVG
}

var railPresenceModes = [...]railPresenceMode{
	{"Active", model.SyncPresenceActive, kit.IconPresenceActive},
	{"Unavailable", model.SyncPresenceIdle, kit.IconPresenceUnavailable},
	{"Passive", model.SyncPresencePassive, kit.IconPresencePassive},
}

// railPresenceLabel names the mode this session advertises, shown on the
// profile popup's Presence row.
func (a *App) railPresenceLabel() string {
	src, ok := a.src.(model.SyncPresenceControl)
	if !ok {
		return ""
	}
	for _, m := range railPresenceModes {
		if m.mode == src.SyncPresence() {
			return m.label
		}
	}
	return ""
}

// railPresenceRows is the Presence submenu: one row per mode and the note on
// what Passive does. It returns the first row, for the keyboard.
func (a *App) railPresenceRows(c *ui.Context) (first ui.Element) {
	src, ok := a.src.(model.SyncPresenceControl)
	if !ok {
		return first
	}
	choice := src.SyncPresence()
	p := kit.Of(c)
	colors := map[model.SyncPresence]ui.Color{
		model.SyncPresenceActive:  p.Success,
		model.SyncPresenceIdle:    p.Warning,
		model.SyncPresencePassive: p.TextMuted,
	}
	for _, item := range railPresenceModes {
		selected := choice == item.mode
		b := ui.ButtonBase(c.Key(item.mode)).Height(32).PaddingX(kit.S2).Gap(kit.S2).AlignItems(ui.Center).Justify(ui.Start).
			Radius(kit.RadiusSm).FocusRing(true).FocusRingOffset(-2).
			KeepFocus().Label(item.label).Role(ui.RoleToggleButton).Checked(selected)
		kit.RowFill(c, b, selected)
		b.Children(func() {
			ui.Icon(c, item.icon).Size(14, 14).Shrink(0).TextColor(colors[item.mode]).AccessHidden(true)
			ui.Text(c, item.label).Grow(1).FontSize(kit.SizeBody).TextColor(p.Text).SingleLine().AccessHidden(true)
			if selected {
				ui.Icon(c, kit.IconCheck).Size(14, 14).TextColor(p.AccentStrong).AccessHidden(true)
			}
		})
		b.OnClick(func() {
			if src.SyncPresence() != item.mode && src.SetSyncPresence(item.mode) {
				c.Invalidate()
			}
		})
		if !first.Valid() {
			first = b
		}
	}
	ui.Text(c, railPresenceHint).FontSize(kit.SizeCaption).TextColor(p.TextMuted).Padding(kit.S1, kit.S2, kit.S1, kit.S2)
	return first
}

// railColourRows is the Name colour submenu: the preset dots and the custom
// colour editor. It returns the first dot.
func (a *App) railColourRows(c *ui.Context, me model.Person) (first ui.Element) {
	spec := a.profile(me.ID)
	label, selected := "Custom…", spec.ColorIndex
	if spec.NameColor != "" {
		label, selected = spec.NameColor, -2 // a custom colour is not a preset
	}
	var act kit.ProfileAction
	ui.Column(c).Gap(kit.S2).Padding(kit.S1, kit.S2).Children(func() {
		if i, ok := kit.ColorDots(c, selected, spec.MXID); ok {
			act.SetColor, act.Color = true, i
		}
		act.EditColor = kit.Button(c.Key("custom-colour"), kit.Ghost, label, nil).Label("Custom name colour").Clicked()
	})
	a.profileActs(me.ID, act)
	return first
}
