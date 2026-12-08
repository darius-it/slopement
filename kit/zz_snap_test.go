package kit

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/format"
)

func TestSnapBubbleOut(t *testing.T) {
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		t.Skip()
	}
	tt := ui.NewTester(func(c *ui.Context) {
		Apply(c)
		ui.Column(c).Padding(20).Gap(10).Children(func() {
			Bubble(c, BubbleData{ID: "1", Out: true, Last: true, Time: "11:56", Sent: true, Doc: format.ParsePlain("Mein reasoning ist aus")}, nil, nil)
			Bubble(c, BubbleData{ID: "2", Out: true, Last: true, Time: "11:57", ReadBy: []AvatarSpec{{Name: "Al", ID: "@a:x", Size: 16}}, Doc: format.ParsePlain("Read one")}, nil, nil)
		})
	}, 390, 260)
	tt.Frame()
	f, _ := os.Create(dir + "/bubble-out.png")
	defer f.Close()
	_ = png.Encode(f, tt.Image())
}
