package app

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func TestCommunityRoomUsesSharedRow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r := model.Room{ID: "!test", Kind: model.KindRoom, Name: "Channel preview test", Preview: "A message from the channel", Unread: 7, Mentions: 2}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Width(280).Children(func() { a.roomLine(c, r, true) })
	}, 920, 240, ui.TesterOptions{Dark: true})
	row, ok := tt.AccessByRole(ui.RoleButton, r.Name)
	if !ok || row.Bounds.H != kit.RowCompact || !row.Checked {
		t.Fatalf("desktop channel needs a selected compact row: %+v, found %v", row, ok)
	}
	if tt.HasText(r.Preview) || !tt.HasText("2") || tt.HasText("7") {
		t.Fatalf("compact row must hide the preview and prioritize mentions: %v", tt.Texts())
	}
	r.Mentions = 0
	settle(tt)
	if !tt.HasText("7") {
		t.Fatalf("compact row lost its unread count: %v", tt.Texts())
	}
	r.Muted = true
	settle(tt)
	row, _ = tt.AccessByRole(ui.RoleButton, r.Name)
	if !strings.Contains(row.Description, "Muted") || tt.HasText("7") {
		t.Fatal("the mute marker should replace the unread count")
	}
	r.Call = true
	settle(tt)
	row, _ = tt.AccessByRole(ui.RoleButton, r.Name)
	if !strings.Contains(row.Description, "Call in progress") {
		t.Fatal("compact row lost its call marker")
	}

	phone := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(280).Children(func() { a.phoneRoomRow(c, r) })
	}, 390, 240)
	row, ok = phone.AccessByRole(ui.RoleButton, r.Name)
	if !ok || row.Bounds.H < kit.TouchTarget || !phone.HasText(r.Preview) {
		t.Fatalf("phone channel lost its touch target or preview: %+v, texts %v", row, phone.Texts())
	}
	if !strings.Contains(row.Description, "Muted") {
		t.Fatal("phone preview row should show mute alongside a call")
	}
}

func TestRoomRowIdentityDistinguishesDMsAndChannels(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	dm, _ := a.src.Room("!dm-alex")
	channel, _ := a.src.Room("!sync")
	if avatar := a.row(dm).Avatar; avatar.Square || avatar.ID != dm.Partner {
		t.Fatalf("DM identity: %+v", avatar)
	}
	if avatar := a.row(channel).Avatar; !avatar.Square || avatar.ID != channel.ID {
		t.Fatalf("channel identity: %+v", avatar)
	}
	// A cached Matrix room picture should replace the hash, including in
	// the compact variant. Give the mock source a synthetic thumbnail.
	channel.Avatar = "mxc://example.com/channel"
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	fill := color.RGBA{R: 21, G: 195, B: 78, A: 255}
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	a.avatars[channel.Avatar] = ui.NewBitmap(img)
	probe := ui.NewTester(func(c *ui.Context) { a.roomLine(c, channel, true) }, 280, kit.RowCompact)
	if got := color.RGBAModel.Convert(probe.Image().At(20, 18)); got != fill {
		t.Fatalf("compact channel is not painting its picture: got %v, want %v", got, fill)
	}
	header := ui.NewTester(func(c *ui.Context) { a.roomHeader(c, channel, false) }, 920, 52)
	if got := color.RGBAModel.Convert(header.Image().At(int(kit.S3+14), 26)); got != fill {
		t.Fatalf("channel header is not painting the same picture: got %v, want %v", got, fill)
	}
	a.nav = kit.NavRail
	a.community = "!design"
	a.open("!sync")
	tt := ui.NewTesterWith(a.View, 1130, 760, ui.TesterOptions{Dark: true})
	settle(tt)
	snap(t, "app-shared-room-rows-desktop", tt)
}

func TestChannelRowsDeferPicturesUntilVisible(t *testing.T) {
	requested := map[string]bool{}
	row := func(c *ui.Context, id string) {
		kit.CompactRoomRow(c, kit.RoomRowData{ID: id, Name: id, Channel: true,
			Avatar: kit.AvatarSpec{Square: true}, LoadAvatar: func() *ui.Bitmap {
				requested[id] = true
				return nil
			}}, false, nil)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Width(280).Height(80).Children(func() {
			row(c, "first room")
			ui.Box(c).Height(180).Shrink(0)
			row(c, "last room")
		})
	}, 920, 270)
	settle(tt)
	if !requested["first room"] || requested["last room"] {
		t.Fatalf("fetched offscreen picture or skipped visible picture: %v", requested)
	}
	tt.Scroll(100, 40, 0, 250)
	settle(tt)
	if !requested["last room"] {
		t.Fatal("the last room didn't request its picture after scrolling into view")
	}
}

func TestSmallSpaceRoomShowsChannelFallback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r := model.Room{ID: "!small", Name: "Reading room", Kind: model.KindGroup, Members: 5, Community: "!design"}
	for _, view := range []struct {
		name string
		draw func(*ui.Context)
	}{
		{"desktop", func(c *ui.Context) { a.roomLine(c, r, false) }},
		{"phone", func(c *ui.Context) { a.phoneRoomRow(c, r) }},
		{"room header", func(c *ui.Context) { a.roomHeader(c, r, false) }},
	} {
		t.Run(view.name, func(t *testing.T) {
			tt := ui.NewTester(view.draw, 390, 150)
			if !tt.HasText(r.Name) {
				t.Fatal("room is missing")
			}
			if _, initials := tt.Find("RR"); initials {
				t.Fatal("a small space channel shows initials instead of the hash fallback")
			}
		})
	}
	r.Community = ""
	standalone := ui.NewTester(func(c *ui.Context) { kit.RoomRow(c, a.row(r), false, nil) }, 390, 150)
	if _, initials := standalone.Find("RR"); !initials {
		t.Fatal("a standalone group chat should keep its initials")
	}
}

func TestOffscreenSpaceDMDefersAvatar(t *testing.T) {
	for _, phone := range []bool{false, true} {
		name := "desktop"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(phone))
			a := testApp()
			src := &avatarSource{Source: a.src}
			a.src = src
			a.runUI = func(f func()) { f() }
			dm, _ := a.src.Room("!dm-alex")
			dm.Community = "!design"
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Scroll(c).Width(280).Height(80).Children(func() {
					ui.Box(c).Height(180).Shrink(0)
					if phone {
						a.phoneRoomRow(c, dm)
					} else {
						a.roomLine(c, dm, false)
					}
				})
			}, 390, 240)
			settle(tt)
			if src.calls != 0 {
				t.Fatalf("requested %d pictures while the DM was offscreen", src.calls)
			}
			tt.Scroll(100, 40, 0, 250)
			settle(tt)
			if src.calls != 1 {
				t.Fatalf("requested %d pictures after scrolling to the DM, want one", src.calls)
			}
		})
	}
}
