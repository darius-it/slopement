package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

const liveCallsUnavailable = "Live calls are unavailable while we review their security and privacy."

// callReturnBar is a way back to the local preview from the phone's tabs.
func (a *App) callReturnBar(c *ui.Context, shown model.Room) {
	if a.inCall == "" || a.inCall == shown.ID || !kit.Compact(c) {
		return
	}
	p := kit.Of(c)
	name := "a call"
	if r, ok := a.roomByID(a.inCall); ok {
		name = r.Name
	}
	ui.Row(c.Key("callreturn")).Shrink(0).Padding(kit.S2, kit.S3).Gap(kit.S2).AlignItems(ui.Center).
		Background(p.AccentSubtle).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Children(func() {
		ui.Box(c).Size(8, 8).Radius(kit.RadiusFull).Background(p.Success)
		ui.Text(c, "In a call · "+name).FontSize(kit.SizeSmall).FontWeight(kit.WeightMedium).Grow(1).SingleLine()
		if kit.Button(c, kit.Secondary, "Return", kit.IconPhone).Clicked() {
			a.open(a.inCall)
		}
		if kit.Button(c, kit.Ghost, "Leave", nil).Clicked() {
			a.inCall = ""
		}
	})
}

// callHeightLimits bounds the preview before it is built, including on the
// first frame after switching from the narrow shell to the wide one.
func callHeightLimits(c *ui.Context) (minH, maxH float32) {
	_, h := c.Size()
	if kit.PhoneOS() {
		top, _, bottom, _ := c.SafeArea()
		return 2 * kit.TouchTarget, max(2*kit.TouchTarget, h-top-bottom-4*kit.TouchTarget)
	}
	return 120, max(160, h-260)
}

func (a *App) callGrip(c *ui.Context, height, minH, maxH float32) {
	p := kit.Of(c)
	grip := ui.ButtonBase(c.Key("callgrip")).Height(10).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorResizeNS).Label("Resize the call")
	if _, dy, ok := grip.Dragged(); ok {
		a.callHeight = min(max(height+dy, minH), maxH)
	}
	if grip.DoubleClicked() {
		a.callHeight = 440
	}
	grip.Children(func() {
		col := p.Border
		if grip.Hovered() || grip.Pressed() {
			col = p.TextFaint
		}
		ui.Box(c).Size(40, 3).Radius(kit.RadiusFull).Background(col)
	})
}
