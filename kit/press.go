package kit

import "github.com/egoist/mygo/ui"

// A finger has no hover: whatever can be pressed answers the press itself, as
// the chat rows do. Rows change color; buttons scale (Pressable).

// RowFill gives a row built from a button its background: selected, pressed,
// hovered or none.
func RowFill(c *ui.Context, b ui.Element, selected bool) {
	bg := rowBg(Of(c), RowState{Hovered: b.Hovered(), Pressed: b.Pressed(), Selected: selected})
	b.Background(b.AnimateColor("bg", bg, Color))
}

// PressFill fills b only while it is pressed, for what shows no hover of its
// own (a toolbar's title, a tab).
func PressFill(c *ui.Context, b ui.Element) {
	bg := ui.Transparent
	if b.Pressed() {
		bg = Of(c).Pressed
	}
	b.Background(b.AnimateColor("bg", bg, Color))
}
