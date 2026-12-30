package kit

import "github.com/egoist/mygo/ui"

// EtherpadBar explains the handoff before offering the browser action.
func EtherpadBar(c *ui.Context, host string) (open bool) {
	p := Of(c)
	ui.Column(c).Shrink(0).Padding(S3).Gap(S2).Background(p.BgInset).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Children(func() {
		ui.Row(c).Gap(S2).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Icon(c, IconNotebook).Size(S4, S4).Shrink(0).TextColor(p.TextMuted)
			ui.Text(c, host+" · Opens in browser").FontSize(SizeSmall).FontWeight(WeightMedium).MinWidth(0).TextColor(p.Text)
		})
		ui.Column(c).Gap(S05).Children(func() {
			ui.Text(c, "Matrix membership does not control access to the pad. Anyone with the link may be able to open it.").FontSize(SizeSmall).TextColor(p.Text)
			ui.Text(c, "Etherpad stores this pad. Matrix encryption does not protect it.").FontSize(SizeSmall).TextColor(p.Text)
		})
		b := Button(c.Key("open"), Secondary, "Open Etherpad", IconLink).AlignSelf(ui.Start)
		if Compact(c) {
			b.Height(TouchTarget)
		}
		open = b.Clicked()
	})
	return
}
