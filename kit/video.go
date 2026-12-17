package kit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// InlineVideo starts playback on request and reports the active tile's player.
type InlineVideo struct {
	Start      func()
	Current    func(visible bool) (active bool, player *ui.VideoPlayer, message string)
	Poster     func() *ui.VideoPlayer // called for visible, revealed tiles without a thumbnail
	Expand     func()
	Expanded   bool
	BrowserURL string // original classified HTTP(S) link, never an attachment
}

const videoControlsMinWidth = 256 // room for touch targets, timeline and timecode

func inlineVideo(c *ui.Context, m MediaSpec, width float32, rv Reveals) {
	w, h := fit(m.W, m.H, width, width*0.8)
	card := ui.Column(c.Key("inline:" + m.ID)).Width(w).MaxWidthPercent(100).
		Radius(RadiusMd).Clip().Background(Of(c).BgInset)
	card.Children(func() {
		visible := card.InView()
		active, player, message := m.Video.Current(visible)
		if !active {
			// mediaTile consumes the first press to reveal a spoiler. Only
			// a press on an already revealed tile should start playback.
			hidden := m.Spoiler && !rv["media:"+m.ID]
			if visible && !hidden && m.Still == nil && m.Video.Poster != nil {
				m.videoPoster = m.Video.Poster()
			}
			tile := mediaTile(c, m, w, h, 0, rv).MaxWidthPercent(100)
			if tile.Clicked() && !hidden {
				m.Video.Start()
				c.Invalidate()
			}
			if !hidden {
				videoBrowserLink(c, m.Video.BrowserURL)
			}
			return
		}
		// A portrait clip can be narrower than its transport controls. Give
		// the controls room, while Contain keeps the picture's aspect ratio.
		card.Width(max(w, min(width, videoControlsMinWidth)))
		if m.Video.Expanded {
			// Keep the message in place, but don't attach this player twice.
			ui.Box(c.Key("video-placeholder")).Height(h).Shrink(0)
			ui.Box(c).Height(controlHeight(c)).Shrink(0)
			videoBrowserLink(c, m.Video.BrowserURL)
			return
		}
		picture := ui.Box(c.Key("video-picture")).Height(h).Shrink(0)
		if player != nil && player.Err() == nil {
			videoPictureInput(c, picture, player, m.Video.Expand)
		}
		message = videoPicture(c, picture, player, message)
		if player != nil && player.Err() == nil {
			videoControls(c, player, false, m.Video.Expand)
		} else if message != "Loading video…" {
			ui.Row(c).Padding(S1).Gap(S1).Children(func() {
				if Button(c, Secondary, "Retry video", nil).Clicked() {
					m.Video.Start()
				}
				if m.Save != nil && Button(c, Ghost, "Download", IconDownload).Clicked() {
					m.Save()
				}
			})
		}
		videoBrowserLink(c, m.Video.BrowserURL)
	})
}

func videoBrowserLink(c *ui.Context, url string) {
	if url == "" {
		return
	}
	services := c.Services()
	Button(c.Key("video-browser:"+url), Ghost, "Open in browser", nil).
		AlignSelf(ui.Start).OnClick(func() { services.OpenURL(url) })
}

// FullscreenVideo presents the same player in a modal that fills the window.
func FullscreenVideo(c *ui.Context, player *ui.VideoPlayer, exit func()) {
	open := true
	ui.DialogBase(c, &open, func(_, panel ui.Element) {
		w, h := c.Size()
		top, right, bottom, left := c.SafeArea()
		bar := c.TitleBar()
		panel.Size(w, h).Label("Fullscreen video").Background(Of(c).BgInset).
			Padding(top+bar.Height, right, bottom+bar.Bottom, left)
		ui.Column(c).Fill().Children(func() {
			picture := ui.Box(c.Key("video-picture")).Grow(1).MinHeight(0)
			if player.Err() == nil {
				videoPictureInput(c, picture, player, exit)
			}
			videoPicture(c, picture, player, "")
			videoControls(c, player, true, exit)
		})
		if panel.OverlayShortcut(0, ui.KeyBack) {
			open = false
		}
	})
	if !open {
		exit()
		c.Invalidate()
	}
}

func videoPicture(c *ui.Context, picture ui.Element, player *ui.VideoPlayer, message string) string {
	picture.Children(func() {
		if player != nil {
			ui.Video(c.Key("video-frame"), player).Fill().Fit(ui.Contain).IgnoreInput(true)
			if player.Err() != nil {
				message = "Could not play this video."
			} else if !player.Ready() || player.Buffering() {
				message = "Loading video…"
			}
		}
		if message != "" {
			ui.Text(c, message).Attach(ui.AnchorCenter, ui.AnchorCenter).MaxWidthPercent(92).
				TextColor(Of(c).Text).FontSize(SizeSmall).IgnoreInput(true)
		}
	})
	return message
}

// MyGo reports a double on the second press but still reports individual
// clicks. Wait out the default double-click interval before toggling playback.
const videoDoubleClickWait = 500 * time.Millisecond

func videoPictureInput(c *ui.Context, picture ui.Element, player *ui.VideoPlayer, expand func()) {
	picture.Label("Video picture").Cursor(ui.CursorPointer)
	pending := ui.Local(picture, "video-click", func() time.Time { return time.Time{} })
	clicked := picture.Clicked()
	if picture.DoubleClicked() && expand != nil {
		*pending = time.Time{}
		expand()
		c.Invalidate()
		return
	}
	now := c.Now()
	if !pending.IsZero() && !now.Before(*pending) {
		*pending = time.Time{}
		toggleVideo(player)
		c.Invalidate()
	}
	if clicked {
		*pending = now.Add(videoDoubleClickWait)
	}
	if !pending.IsZero() {
		c.After(pending.Sub(now))
	}
}

func toggleVideo(player *ui.VideoPlayer) {
	if player.Playing() {
		player.Pause()
	} else {
		player.Play()
	}
}

func videoControls(c *ui.Context, player *ui.VideoPlayer, fullscreen bool, expand func()) {
	ui.Row(c.Key("video-controls")).PaddingX(S2).Gap(S2).AlignItems(ui.Center).
		Background(Of(c).Raised).Children(func() {
		icon, label := IconPause, "Pause video"
		if !player.Playing() {
			icon, label = IconPlay, "Play video"
		}
		if IconButton(c.Key("toggle"), Ghost, icon, label).Clicked() {
			toggleVideo(player)
		}
		position, duration := player.Position(), player.Duration()
		if duration > 0 {
			value := min(position, duration).Seconds()
			if ui.Slider(c.Key("seek"), &value, 0, duration.Seconds()).Grow(1).MinWidth(24).
				Step(1).Label("Video timeline").Changed() {
				player.Seek(time.Duration(value * float64(time.Second)))
			}
			ui.Text(c, videoTime(position)+" / "+videoTime(duration)).SingleLine().
				FontSize(SizeCaption).FontFeatures("tnum").TextColor(Of(c).TextMuted)
		} else {
			ui.Spacer(c)
		}
		speed := Button(c.Key("speed"), Ghost, videoRateLabel(player.Rate()), nil).Label("Playback speed")
		speed.PopoverMenuButton(func(m *ui.Menu) {
			for _, rate := range [...]float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2} {
				if m.Item(videoRateLabel(rate)).Radio(rate == player.Rate()).Chosen() {
					player.SetRate(rate)
				}
			}
		}, ui.PopoverMenuButtonOptions{Panel: MenuStyle(c).Panel})
		if expand != nil {
			icon, label := IconFullscreen, "Enter fullscreen"
			if fullscreen {
				icon, label = IconExitFullscreen, "Exit fullscreen"
			}
			IconButton(c.Key("fullscreen"), Ghost, icon, label).OnClick(expand)
		}
	})
}

func videoRateLabel(rate float64) string { return fmt.Sprintf("%g×", rate) }

func videoTime(d time.Duration) string {
	seconds := int(max(d, 0) / time.Second)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
