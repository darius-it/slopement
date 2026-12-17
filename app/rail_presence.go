package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func (a *App) railPresence(c *ui.Context) {
	src, ok := a.src.(model.SyncPresenceControl)
	if !ok {
		return
	}
	choice := src.SyncPresence()
	p := kit.Of(c)
	const title = "Presence from this session"
	const hint = "Passive stops sync polls from advertising presence. You stay connected. " +
		"It doesn't set you offline or make you invisible. Other devices and actions like sending messages can still affect what others see."
	ui.Column(c).PaddingEnd(kit.S1).Gap(kit.S1).Children(func() {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(kit.SizeSmall).FontWeight(kit.WeightSemibold).TextColor(p.Text)
		ui.Row(c).Gap(kit.S1).Role(ui.RoleGroup).Label(title).Description(hint).Children(func() {
			for _, item := range [...]struct {
				label string
				mode  model.SyncPresence
			}{{"Active", model.SyncPresenceActive}, {"Idle", model.SyncPresenceIdle}, {"Passive", model.SyncPresencePassive}} {
				selected := choice == item.mode
				var icon *ui.SVG
				if selected {
					icon = kit.IconCheck
				}
				// Mouse clicks preserve the editor's focus; Tab and Enter
				// still reach and activate each mode.
				b := kit.Button(c.Key(item.mode), kit.Secondary, item.label, icon).
					PaddingX(kit.S2).Grow(1).Basis(0).KeepFocus().Role(ui.RoleToggleButton).Checked(selected)
				if selected {
					b.Border(1, p.AccentStrong)
				}
				b.OnClick(func() {
					if src.SyncPresence() != item.mode && src.SetSyncPresence(item.mode) {
						c.Invalidate()
					}
				})
			}
		})
		ui.Text(c, hint).FontSize(kit.SizeSmall).TextColor(p.TextMuted)
	})
}
