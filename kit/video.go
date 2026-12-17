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
		picture := ui.Box(c.Key(videoPictureKey{player})).Height(h).Shrink(0)
		var click *videoPictureClick
		if player != nil && player.Err() == nil {
			click = bindVideoPictureInput(picture)
		}
		message = videoPicture(c, picture, player, message)
		if click != nil {
			videoControls(c, player, false, m.Video.Expand, click)
			click.apply(c, picture, player, m.Video.Expand)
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
			picture := ui.Box(c.Key(videoPictureKey{player})).Grow(1).MinHeight(0)
			var click *videoPictureClick
			if player.Err() == nil {
				click = bindVideoPictureInput(picture)
			}
			videoPicture(c, picture, player, "")
			videoControls(c, player, true, exit, click)
			if click != nil {
				click.apply(c, picture, player, exit)
			}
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

// Key input to the player and its presentation, not the timeline row alone.
// A release belongs to the picture where it started, even if that picture
// went away before the release (MyGo cancels the old press).
type videoPictureKey struct{ player *ui.VideoPlayer }

type videoPictureClick struct {
	first, wasPlaying bool
	releaseCount      int
	interrupted       bool
}

func bindVideoPictureInput(picture ui.Element) *videoPictureClick {
	click := ui.Local(picture, "video-click", func() videoPictureClick { return videoPictureClick{} })
	picture.Label("Video picture").Cursor(ui.CursorPointer).HandleInput(func(ev ui.InputEvent) bool {
		if ev.Button == 0 {
			switch ev.Kind {
			case ui.InputPointerDown:
				click.interrupted = false
				if ev.Clicks != 2 {
					click.first = false
				}
			case ui.InputPointerUp:
				if ev.Canceled {
					click.first, click.releaseCount = false, 0
				} else {
					click.releaseCount = ev.Clicks
				}
			}
		}
		// Leave the events to MyGo: Clicks confirms a release inside the
		// picture and still supports activation by assistive technology.
		return false
	})
	return click
}

// Apply after the transport controls: a keyboard Pause or seek and a
// picture release can be delivered in the same build, and the explicit
// transport action must be able to interrupt that release.
func (click *videoPictureClick) apply(c *ui.Context, picture ui.Element, player *ui.VideoPlayer, expand func()) {
	// DoubleClicked fires on the second press, even if the press is later
	// canceled. Use MyGo's target-relative release count instead and move
	// the player only after both clicks complete.
	if n := picture.Clicks(); n > 0 {
		count := click.releaseCount
		click.releaseCount = 0
		switch {
		case click.interrupted && count != 0:
			// An explicit transport action superseded this press.
		case count == 2 && expand != nil && (click.first || n == 2):
			if click.first && player.Playing() != click.wasPlaying {
				toggleVideo(player)
			}
			click.first = false
			expand()
		default:
			click.first, click.wasPlaying = count == 1, player.Playing()
			if n%2 != 0 {
				toggleVideo(player)
			}
		}
		c.Invalidate()
	} else if _, held := picture.PressedButton(); !held {
		// A release outside the picture didn't produce a click. Don't let
		// its count label a later non-pointer activation as a double.
		click.releaseCount = 0
	}
}

func toggleVideo(player *ui.VideoPlayer) {
	if player.Playing() {
		player.Pause()
	} else {
		player.Play()
	}
}

func (click *videoPictureClick) interrupt() {
	if click != nil {
		click.first, click.interrupted = false, true
	}
}

func videoControls(c *ui.Context, player *ui.VideoPlayer, fullscreen bool, expand func(), click *videoPictureClick) {
	ui.Row(c.Key("video-controls")).PaddingX(S2).Gap(S2).AlignItems(ui.Center).
		Background(Of(c).Raised).Children(func() {
		icon, label := IconPause, "Pause video"
		if !player.Playing() {
			icon, label = IconPlay, "Play video"
		}
		if IconButton(c.Key("toggle"), Ghost, icon, label).Clicked() {
			click.interrupt()
			toggleVideo(player)
		}
		position, duration := player.Position(), player.Duration()
		if duration > 0 {
			value := min(position, duration).Seconds()
			if ui.Slider(c.Key("seek"), &value, 0, duration.Seconds()).Grow(1).MinWidth(24).
				Step(1).Label("Video timeline").Changed() {
				click.interrupt()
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
					click.interrupt()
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
