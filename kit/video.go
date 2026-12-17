package kit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// InlineVideo starts playback on request and reports the active tile's player.
type InlineVideo struct {
	Start   func()
	Current func(visible bool) (active bool, player *ui.VideoPlayer, message string)
	Poster  func() *ui.VideoPlayer // called for visible, revealed tiles without a thumbnail
}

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
			return
		}
		ui.Box(c.Key("video-picture")).Height(h).Shrink(0).Children(func() {
			if player != nil {
				ui.Video(c.Key("video-frame"), player).Fill().Fit(ui.Contain)
				if player.Err() != nil {
					message = "Could not play this video."
				} else if !player.Ready() || player.Buffering() {
					message = "Loading video…"
				}
			}
			if message != "" {
				ui.Text(c, message).Attach(ui.AnchorCenter, ui.AnchorCenter).MaxWidthPercent(92).
					TextColor(Of(c).Text).FontSize(SizeSmall)
			}
		})
		if player != nil && player.Err() == nil {
			videoControls(c, player)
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
	})
}

func videoControls(c *ui.Context, player *ui.VideoPlayer) {
	ui.Row(c.Key("video-controls")).PaddingX(S2).Gap(S2).AlignItems(ui.Center).
		Background(Of(c).Raised).Children(func() {
		icon, label := IconPause, "Pause video"
		if !player.Playing() {
			icon, label = IconPlay, "Play video"
		}
		if IconButton(c.Key("toggle"), Ghost, icon, label).Clicked() {
			if player.Playing() {
				player.Pause()
			} else {
				player.Play()
			}
		}
		position, duration := player.Position(), player.Duration()
		if duration > 0 {
			value := min(position, duration).Seconds()
			if ui.Slider(c.Key("seek"), &value, 0, duration.Seconds()).Grow(1).MinWidth(24).
				Step(1).Label("Video timeline").Changed() {
				player.Seek(time.Duration(value * float64(time.Second)))
			}
			ui.Text(c, videoTime(position)+" / "+videoTime(duration)).Shrink(0).SingleLine().
				FontSize(SizeCaption).FontFeatures("tnum").TextColor(Of(c).TextMuted)
		} else {
			ui.Spacer(c)
		}
	})
}

func videoTime(d time.Duration) string {
	seconds := int(max(d, 0) / time.Second)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
