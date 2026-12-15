package kit

import "github.com/egoist/mygo/ui"

// ExternalRoomBar explains the hand-off before offering the browser action.
func ExternalRoomBar(c *ui.Context, icon *ui.SVG, action, host, dataWarning string) (open bool) {
	p := Of(c)
	ui.Column(c).Shrink(0).Padding(S3).Gap(S2).Background(p.BgInset).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Children(func() {
		ui.Row(c).Gap(S2).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Icon(c, icon).Size(S4, S4).Shrink(0).TextColor(p.TextMuted)
			ui.Text(c, host+" · Opens in browser").FontSize(SizeSmall).FontWeight(WeightMedium).MinWidth(0).TextColor(p.Text)
		})
		ui.Column(c).Gap(S05).Children(func() {
			ui.Text(c, "Leaving this Matrix room does not revoke access to the link.").FontSize(SizeSmall).TextColor(p.Text)
			if dataWarning != "" {
				ui.Text(c, dataWarning).FontSize(SizeSmall).TextColor(p.Text)
			}
		})
		b := Button(c.Key("open"), Secondary, action, IconLink).AlignSelf(ui.Start)
		if Compact(c) {
			b.Height(TouchTarget)
		}
		open = b.Clicked()
	})
	return
}
