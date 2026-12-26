package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

type nameColorEditor struct {
	sheet kit.SheetState
	id    string
	color ui.Color
}

func (a *App) openNameColor(id string) {
	color := kit.Light.Users[a.colors.UserIndex(id)]
	if hex, ok := kit.ParseNameColor(a.colors.Custom[id]); ok {
		color = ui.Hex(hex)
	}
	a.nameColorEd = nameColorEditor{id: id, color: color}
	a.openCover(&a.nameColorEd.sheet.Open)
}

func (a *App) nameColorEditorView(c *ui.Context) {
	d := &a.nameColorEd
	if !d.sheet.Open && !kit.SheetAlive(&d.sheet) {
		return
	}
	p := kit.Of(c)
	body := func() {
		ui.Column(c).Gap(kit.S3).Children(func() {
			person, _ := a.person(d.id)
			name := person.Name
			if name == "" {
				name = d.id
			}
			hex := fmt.Sprintf("#%02X%02X%02X", d.color.R, d.color.G, d.color.B)
			preview := kit.NameColor(p, hex)
			ui.Text(c, name).FontSize(kit.SizeLabel).FontWeight(kit.WeightSemibold).TextColor(preview).SingleLine()
			ui.ColorPicker(c.Key(d.id), &d.color).WidthPercent(100)
			opaque := d.color.A == 255
			info := "Only on this device. The preview adjusts for contrast."
			if !opaque {
				info = "Name colours must be opaque. Set opacity to 100%."
			}
			ui.Text(c, info).FontSize(kit.SizeSmall).TextColor(p.TextMuted)
			ui.Row(c).Gap(kit.S2).Wrap().Justify(ui.End).Children(func() {
				if kit.Button(c, kit.Secondary, "Cancel", nil).Clicked() {
					d.sheet.Open = false
				}
				if kit.Button(c, kit.Primary, "Apply colour", nil).Disabled(!opaque).Clicked() {
					if a.colors.Custom == nil {
						a.colors.Custom = make(map[string]string)
					}
					a.colors.Custom[d.id] = hex
					d.sheet.Open = false
				}
			})
		})
	}
	if kit.Compact(c) {
		kit.Sheet(c, &d.sheet, "Custom name colour", body)
	} else {
		_, height := c.Size()
		top, _, bottom, _ := c.SafeArea()
		kit.Dialog(c, &d.sheet.Open, "Custom name colour", 360, func() {
			// Leave room for the dialog margins, padding, heading and gap.
			// The visual picker keeps its own height; scroll it on short desktops.
			ui.Scroll(c.Key("colour-editor")).MinHeight(0).
				MaxHeight(max(0, height-top-bottom-2*kit.S4-3*kit.S5-kit.S6)).Children(body)
		})
	}
}
