package kit

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/format"
)

// The phone chat: bubbles on a soft wallpaper, after KakaoTalk, LINE and
// Signal (Mobbin), in the kit's purple. Incoming bubbles are white with
// the sender's avatar and name over the first of a run; outgoing ones are
// light purple on the right. The first bubble of a run has a sharp corner
// toward its sender, the tail. Times and "Read" sit beside the bubble,
// not in it.

// BubbleData is one message as a bubble.
type BubbleData struct {
	ID        string
	Sender    string
	SenderID  string
	Avatar    AvatarSpec
	Out       bool // sent by the user
	Time      string
	Doc       *format.Node
	Reply     *Quote
	Reactions []Reaction

	LinkAction func(url string) (key string, action func())
	// Media are attachments (shown at the bubble's top, or alone);
	// Sticker is a sticker or GIF-sticker, shown without a bubble.
	Media   []MediaSpec
	Sticker *MediaSpec
	File    *FileSpec
	// Location is a shared place, a card.
	Location *LocationSpec
	// Notice (m.notice, from bots) is shown in the quiet color.
	Notice bool
	// Embed is a link's preview under the text.
	Embed *LinkCard
	// First and Last place it in a run of one sender's messages.
	First, Last bool
	// Direct: a chat with one person, whose name and picture the header
	// already shows — the bubbles go without them, as WhatsApp's, Signal's and
	// Element X's do.
	Direct bool
	// ReadBy are the people who have read up to this message: their small
	// round avatars on the bubble's side, as on desktop and in Element X. Only
	// with the Read receipts setting on.
	ReadBy []AvatarSpec
	// Sent: the user's last message, sent and not read yet: a hollow circle
	// with a check on the bubble's side, as on desktop. It says nothing of
	// anyone else, so it shows whatever the Read receipts setting is.
	Sent bool
	// Menu says what the message's menu (a long press) offers.
	Menu MessageMenuState
	// Pending shows as any sent message does; only a failure is marked.
	Pending bool
	Failed  bool
	// Plain draws it again without gestures or menu: the message lifted in a
	// phone's menu, where it is only to be seen.
	Plain bool
	// CanRetry says a failed message can be sent again ("Try again" shows).
	CanRetry bool
	Error    string
	Edited   bool
	// Live is set on messages that arrive while the room is open: they
	// pop in. History never animates.
	Live bool
	// MaxWidth caps the bubble; zero is 74% of the window (phones).
	MaxWidth float32
	// Poll is a poll, shown as its card in place of a bubble.
	Poll *PollData
	// Profile is the sender's card, opened from their name and avatar.
	Profile     *ProfileSpec
	ProfileOpen bool
}

const (
	bubbleRadius = 18
	tailRadius   = 4
	bubbleAvatar = 32
)

// bubbleRadii returns the corners of a bubble: the tail on the first of a
// run, toward the sender.
func bubbleRadii(out, first bool) (tl, tr, br, bl float32) {
	tl, tr, br, bl = bubbleRadius, bubbleRadius, bubbleRadius, bubbleRadius
	if first {
		if out {
			tr = tailRadius
		} else {
			tl = tailRadius
		}
	}
	return
}

// popIn is a live message's entrance: a little spring from its sender's
// side. Playful, but small, and quick to settle.
func popIn(out bool) ui.ElementTransition {
	x := float32(-10)
	if out {
		x = 10
	}
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.18}}
	return ui.ElementTransition{Animation: &spring, Enter: &ui.Motion{X: x, Y: 6, Scale: 0.94}}
}

// Bubble is a message as a bubble, with its sender, time, receipts and
// reactions around it. A long press (or right click) asks for its actions.
func Bubble(c *ui.Context, b BubbleData, colors *UserColors, rv Reveals) (a MessageAction) {
	a.OpenMedia, a.Vote = -1, -1
	w, _ := c.Size()
	maxW := min(w*0.74, 520)
	if b.MaxWidth > 0 {
		maxW = b.MaxWidth
	}
	top := float32(2)
	if b.First {
		top = S3
	}
	row := ui.Row(c.Key(b.ID)).Padding(top, S3, 0, S3).Gap(S2).AlignItems(ui.End)
	if b.Out {
		row.Justify(ui.End)
	}
	if b.Live {
		row.Transition(popIn(b.Out))
		if b.Out {
			row.TransformOrigin(1, 1)
		} else {
			row.TransformOrigin(0, 1)
		}
	}
	a.At = row.Bounds()
	if !b.Plain && !b.Menu.Off && (row.LongPressed() || row.RightClicked()) {
		a.Menu = MsgOpenSheet // the app shows what can be done, over the message
	}
	// On a phone: a message held for the menu sinks a little under the
	// finger as it is held (iOS's Haptic Touch does, before its menu comes,
	// which mygo's long press goes with a tick of its own), and a finger
	// pulling it sideways replies (swipereply.go).
	swipe := Touch(c) && !b.Menu.Off && !b.Plain
	if swipe {
		s := float32(1)
		if row.Pressed() && !swipeState(row).dragging {
			s = 0.97
		}
		s = row.AnimateWith("lift", s, DurPress, EaseOut)
		row.Scale(s, s)
		if !b.Live {
			if b.Out {
				row.TransformOrigin(1, 0.5)
			} else {
				row.TransformOrigin(0, 0.5)
			}
		}
	}
	row.Children(func() {
		// In a short chat, an incoming message's readers can share the
		// timestamp column instead of pushing its body above the viewport.
		readBeside := !b.Out && ShortChat(c)
		if !b.Out && !b.Direct {
			// The avatar column: the avatar on the run's first message,
			// room on the others so the bubbles line up.
			ui.Box(c).Width(bubbleAvatar).Shrink(0).AlignSelf(ui.Start).Children(func() {
				if b.First {
					av := b.Avatar
					av.Size, av.Colors = bubbleAvatar, colors
					if av.Name == "" {
						av.Name, av.ID = b.Sender, b.SenderID
					}
					if Avatar(c, av).Clicked() && b.Profile != nil {
						a.Profile = true
					}
				}
			})
		}
		if b.Out {
			bubbleMeta(c, b, false, &a)
		}
		col := ui.Column(c.Key("body:" + b.ID)).Gap(S1).MinWidth(0).Shrink(1).AlignItems(alignFor(b.Out))
		pulled := float32(0)
		if swipe {
			pulled = swipeToReply(row, col, b.Out, &a)
		}
		col.Children(func() {
			if swipe {
				replyCue(c, row, b.Out, pulled)
			}
			if b.First && !b.Out && !b.Direct {
				md := MessageData{Sender: b.Sender, SenderID: b.SenderID, Profile: b.Profile, ProfileOpen: b.ProfileOpen}
				name := senderName(c, md, colors, SizeSmall).PaddingX(S1)
				if b.Profile != nil && name.Clicked() {
					a.Profile = true
				}
				profilePopover(c, name, md, colors, &a)
			}
			if b.Sticker != nil {
				MediaPreview(c, *b.Sticker, 148, 148, rv).Background(ui.Transparent)
			} else if b.Poll != nil {
				pd := *b.Poll
				if pd.Colors == nil {
					pd.Colors = colors
				}
				pa := PollCard(c, pd, time.Now(), maxW)
				a.Vote, a.EndPoll = pa.Vote, pa.End
			} else {
				bubbleBox(c, b, maxW, colors, rv, &a)
			}
			if len(b.Reactions) > 0 {
				ui.Row(c).Gap(S1).Wrap().Margin(-S2, S2, 0, S2).Children(func() {
					for _, r := range b.Reactions {
						if bubbleReaction(c, r).Clicked() {
							a.React = r.Key
						}
					}
				})
			}
			// Under the bubble, at its end: the circles of who has read up to
			// it, or the hollow circle of a message that is sent (a clock
			// while it is still going), as in Element X.
			if !readBeside {
				ReadStackOn(c, b.ReadBy, Of(c).Wallpaper)
			}
			if b.Out && !b.Failed {
				statusMark(c, b)
			}
		})
		if !b.Out {
			bubbleMeta(c, b, readBeside, &a)
		}
	})
	return a
}

func alignFor(out bool) ui.Align {
	if out {
		return ui.End
	}
	return ui.Start
}

// bubbleBox is the bubble itself: media (below its caption), a reply quote, the
// text, a link preview.
func bubbleBox(c *ui.Context, b BubbleData, maxW float32, colors *UserColors, rv Reveals, a *MessageAction) {
	p := Of(c)
	bg, fg := p.BubbleIn, p.Text
	if b.Out {
		bg, fg = p.BubbleOut, p.OnBubbleOut
	}
	tl, tr, br, bl := bubbleRadii(b.Out, b.First)
	hasText := b.Doc != nil && len(b.Doc.Children) > 0
	box := ui.Column(c).MaxWidth(maxW).Radius(tl, tr, br, bl).Background(bg).Clip()
	if !b.Out && !p.Dark {
		// A whisper of an edge, so white reads on the light wallpaper.
		box.Shadow(0, 1, 1, 0, ui.RGBA(40, 20, 90, 0.06))
	}
	if b.Failed {
		box.Background(p.Danger) // the one state that is marked
	}
	// The words of a picture stand above it, as in the desktop's timeline.
	captioned := hasText && len(b.Media) > 0
	box.Children(func() {
		media := func() {
			pad := float32(3)
			if !hasText && b.Reply == nil {
				pad = 0
			}
			ui.Box(c).Padding(pad).Children(func() {
				if i := MediaGrid(c, b.Media, maxW-pad*2, rv); i >= 0 {
					a.OpenMedia = i
				}
			})
		}
		if len(b.Media) > 0 && !captioned {
			media()
		}
		if b.File != nil {
			ui.Box(c).Padding(S1).Children(func() {
				if FileCard(c, *b.File).Clicked() {
					a.Download = true
				}
			})
		}
		if b.Location != nil {
			ui.Box(c).Padding(S1).Children(func() { LocationCard(c, *b.Location) })
		}
		if b.Reply != nil || hasText || b.Embed != nil {
			ui.Column(c).Padding(S2, S3, S2+1, S3).Gap(S15).Children(func() {
				if q := b.Reply; q != nil {
					qbg := p.BgInset
					if b.Out {
						qbg = ui.RGBA(30, 10, 80, 0.08)
						if p.Dark {
							qbg = ui.RGBA(0, 0, 0, 0.2)
						}
					}
					// A press goes to the message that was replied to.
					qb := ui.ButtonBase(c.Key("reply")).Gap(S2).Padding(S15, S2).Radius(RadiusSm + 2).Background(qbg).
						Justify(ui.Start).Label("Go to the message " + q.Sender + " wrote")
					qb.Children(func() {
						ui.Box(c).Width(2).Radius(1).Background(colors.Color(p, q.SenderID)).AlignSelf(ui.Stretch)
						quoteThumbnail(c, q)
						ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
							ui.Row(c).Gap(S1).AlignItems(ui.Center).Children(func() {
								quoteAvatar(c, q, 14, colors)
								ui.Text(c, q.Sender).FontSize(SizeSmall).FontWeight(WeightSemibold).TextColor(colors.Color(p, q.SenderID)).SingleLine()
							})
							ui.Text(c, q.Body).FontSize(SizeSmall).TextColor(fg.Alpha(0.75)).MaxLines(2)
						})
					})
					if qb.Clicked() {
						a.JumpTo = q.ID
					}
				}
				if hasText {
					if b.Notice {
						fg = fg.Alpha(0.7)
					}
					MessageBody(c, b.ID, b.Doc, rv, BodyStyle{Size: SizeBodyTouch - 0.5, Color: fg, OnAccent: b.Out, LinkAction: b.LinkAction})
				}
				if b.Embed != nil && !captioned {
					LinkPreview(c, *b.Embed, maxW-S6)
				}
			})
		}
		if captioned {
			media()
			if b.Embed != nil {
				ui.Box(c).Padding(S2, S3, S2+1, S3).Children(func() { LinkPreview(c, *b.Embed, maxW-S6) })
			}
		}
	})
}

// bubbleMeta puts the time, compact incoming readers, or a send failure
// beside the bubble at its foot.
func bubbleMeta(c *ui.Context, b BubbleData, readBeside bool, a *MessageAction) {
	p := Of(c)
	ui.Column(c).Gap(0).AlignItems(alignFor(!b.Out)).Shrink(0).Padding(0, 0, 2, 0).Children(func() {
		switch {
		case b.Failed:
			why := "Not sent"
			if b.Error != "" {
				why = b.Error // "Not sent: …" already, as the source words it
				if !strings.HasPrefix(why, "Not sent") {
					why = "Not sent: " + why
				}
			}
			ui.Text(c, why).FontSize(SizeCaption - 1).TextColor(p.Danger).MaxWidth(160)
			if b.CanRetry {
				failedButtons(c, b.ID, a)
			}
			return
		}
		stamp := func() {
			if !b.Last && len(b.Media) == 0 {
				return
			}
			t := b.Time
			if b.Edited {
				t = "edited · " + t
			}
			ui.Text(c, t).FontSize(SizeCaption - 1).FontFeatures("tnum").TextColor(p.TextMuted).SingleLine()
		}
		if readBeside && len(b.ReadBy) != 0 {
			ui.Row(c.Key("time-and-readers")).Gap(S1).AlignItems(ui.Center).Children(func() {
				ReadStackOn(c, b.ReadBy, p.Wallpaper)
				stamp()
			})
		} else {
			stamp()
		}
	})
}

// failedButtons are what can be done with a message that was not sent: send it
// again, or give it up.
func failedButtons(c *ui.Context, id string, a *MessageAction) {
	if Button(c.Key("retry:"+id), Ghost, "Try again", IconRetry).Clicked() {
		a.Retry = true
	}
	if Button(c.Key("discard:"+id), Ghost, "Discard", IconTrash).Clicked() {
		a.Discard = true
	}
}

// statusMark is where the user's last message stands, a small circle: a clock
// while it is sent, a hollow check once the server has it. Read is the
// reader circles (ReadStack), which take its place.
func statusMark(c *ui.Context, b BubbleData) {
	if !b.Out {
		return
	}
	p := Of(c)
	switch {
	case b.Pending && !b.Failed:
		ui.Icon(c, IconClock).Size(15, 15).TextColor(p.TextFaint).Label("Sending")
	case b.Sent && len(b.ReadBy) == 0:
		ui.Icon(c, IconCircleCheck).Size(15, 15).TextColor(p.TextFaint).Label("Sent")
	}
}

func bubbleReaction(c *ui.Context, r Reaction) ui.Element {
	p := Of(c)
	b := ui.ButtonBase(c.Key("r:" + r.Key))
	bg, bd, fg := p.Raised, p.Wallpaper, p.TextMuted
	if r.Mine {
		bg, fg = p.AccentSubtle, p.AccentStrong
	}
	b.Height(24).PaddingX(S15).Gap(3).Radius(RadiusFull).AlignItems(ui.Center).
		Background(bg).Border(2, bd).Checked(r.Mine).Label(reactionLabel(r))
	if r.Details != "" {
		b.Tooltip(r.Details)
	}
	Pressable(b)
	b.Children(func() {
		reactionKey(c, r.Key)
		if r.Count > 1 {
			ui.Text(c, strconv.Itoa(r.Count)).FontSize(SizeCaption).FontWeight(WeightSemibold).FontFeatures("tnum").TextColor(fg)
		}
	})
	return b
}

// DatePill is the day between messages, centered.
func DatePill(c *ui.Context, label string) {
	p := Of(c)
	ui.Row(c.Key("day:"+label)).Justify(ui.Center).Padding(S3, 0, S1, 0).Children(func() {
		pillText(c, label, 22, SizeCaption, WeightMedium, p.TextMuted, p.Text.Alpha(0.06)).PaddingX(S3)
	})
}

// UnreadDivider marks where unread messages begin.
func UnreadDivider(c *ui.Context, n int) {
	label := "Unread messages"
	if n > 0 {
		label = CountText(n) + " unread messages"
	}
	unreadDivider(c, label)
}

// LocalUnreadDivider distinguishes an explicit local mark from new arrivals.
func LocalUnreadDivider(c *ui.Context) {
	unreadDivider(c, "Marked unread on this device")
}

func unreadDivider(c *ui.Context, label string) {
	p := Of(c)
	ui.Row(c.Key("unread")).Padding(S3, S3, S1, S3).Gap(S2).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Height(1).Grow(1).Background(p.Accent.Alpha(0.35))
		ui.Text(c, label).FontSize(SizeCaption).FontWeight(WeightSemibold).TextColor(p.AccentStrong).SingleLine()
		ui.Box(c).Height(1).Grow(1).Background(p.Accent.Alpha(0.35))
	})
}

// TypingBubble is an incoming bubble of three dots that breathe, while
// someone types.
func TypingBubble(c *ui.Context, who string, avatar AvatarSpec, colors *UserColors) {
	typingBubble(c, who, &avatar, colors)
}

// TypingBubbleDirect is TypingBubble in a chat with one person: no avatar,
// as the bubbles there have none (BubbleData.Direct).
func TypingBubbleDirect(c *ui.Context, who string) {
	typingBubble(c, who, nil, nil)
}

func typingBubble(c *ui.Context, who string, avatar *AvatarSpec, colors *UserColors) {
	p := Of(c)
	ui.Row(c.Key("typing")).Padding(S3, S3, 0, S3).Gap(S2).AlignItems(ui.End).
		Transition(ui.ElementTransition{Duration: DurBase, ExitDuration: DurExit, Enter: &ui.Motion{Scale: 0.9, X: -6}, Exit: &ui.Motion{Scale: 0.9}}).
		Children(func() {
			if avatar != nil {
				av := *avatar
				av.Size, av.Colors = bubbleAvatar, colors
				if av.Name == "" {
					av.Name = who
				}
				Avatar(c, av)
			}
			tl, tr, br, bl := bubbleRadii(false, true)
			ui.Row(c).Height(36).PaddingX(S3+2).Gap(4).Radius(tl, tr, br, bl).Background(p.BubbleIn).AlignItems(ui.Center).
				Label(who + " is typing").Children(func() {
				for i := 0; i < 3; i++ {
					d := ui.Box(c.Key(i)).Size(7, 7).Radius(RadiusFull).Background(p.TextMuted)
					t := d.Loop("t", 1200*time.Millisecond, ui.Linear)
					v := pulse(t, float32(i)/4)
					d.Opacity(0.35+0.65*v).Translate(0, -2*v)
				}
			})
		})
}

// ChatHeader is a phone chat's bar: back (with the unread count of the
// other rooms, as LINE), the room's avatar and name with its status, call
// and more.
type ChatHeader struct {
	Title, Status string
	Avatar        AvatarSpec
	Unread        int
	Muted         bool
}

// ChatHeaderAction is what the header asked for.
type ChatHeaderAction struct {
	Back, Call, More, Info bool
}

// PhoneChatHeader builds the bar.
func PhoneChatHeader(c *ui.Context, h ChatHeader) (a ChatHeaderAction) {
	p := Of(c)
	ui.Row(c).Height(52).PaddingStart(S1).PaddingEnd(S2).Gap(S1).AlignItems(ui.Center).Shrink(0).
		Background(p.Wallpaper.Alpha(0.92)).Children(func() {
		back := ui.ButtonBase(c.Key("back")).Height(TouchTarget).PaddingX(S1).Gap(0).AlignItems(ui.Center).Label("Back").Radius(RadiusSm)
		PressFill(c, back)
		back.Children(func() {
			ui.Icon(c, IconChevronL).Size(24, 24).TextColor(p.Text)
			if h.Unread > 0 {
				ui.Text(c, CountText(h.Unread)).FontSize(SizeLabel).FontWeight(WeightMedium).FontFeatures("tnum").TextColor(p.Text)
			}
		})
		a.Back = back.Clicked()
		info := ui.ButtonBase(c.Key("info")).Gap(S2).AlignItems(ui.Center).Grow(1).MinWidth(0).Justify(ui.Start).Label(h.Title).Radius(RadiusSm)
		PressFill(c, info)
		info.Children(func() {
			av := h.Avatar
			av.Size = 34
			if av.Name == "" {
				av.Name = h.Title
			}
			Avatar(c, av)
			ui.Column(c).MinWidth(0).Gap(0).Children(func() {
				ui.Row(c).Gap(S1).AlignItems(ui.Center).Children(func() {
					ui.Text(c, h.Title).FontSize(SizeLabel + 1).FontWeight(WeightSemibold).SingleLine().Shrink(1)
					if h.Muted {
						ui.Icon(c, IconBellOff).Size(13, 13).TextColor(p.TextMuted)
					}
				})
				if h.Status != "" {
					ui.Text(c, h.Status).FontSize(SizeCaption).TextColor(p.TextMuted).SingleLine()
				}
			})
		})
		a.Info = info.Clicked()
		a.Call = IconButton(c, Ghost, IconPhone, "Call").Clicked()
		a.More = IconButton(c, Ghost, IconMore, "More").Clicked()
	})
	return a
}

// PhoneComposer is the phone's composer, as KakaoTalk's and LINE's: a +
// for attachments, a pill holding the text with the emoji button in it,
// and on the right the microphone, which turns into send once there is
// text.
func PhoneComposer(c *ui.Context, st *ComposerState, placeholder string, colors *UserColors) (r ComposerResult) {
	p := Of(c)
	short := ShortChat(c)
	r.RemovedFile, r.Pick = -1, -1
	box := ui.Column(c).Shrink(0).Background(p.Wallpaper)
	box.Children(func() {
		editBanner(c, st)
		r.RemovedFile = fileTray(c, st)
		r.Pick = suggestPopup(c, st, box, ui.Element{})
		if q := st.Reply; q != nil {
			banner := ui.Row(c.Key("reply-banner")).Gap(S2).Padding(S2, S3, 0, S4).AlignItems(ui.Center)
			if short {
				banner.Padding(0, S3, 0, S4)
			}
			banner.Children(func() {
				ui.Box(c).Width(2).Height(28).Radius(1).Background(colors.Color(p, q.SenderID))
				quoteThumbnail(c, q)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "Reply to "+q.Sender).FontSize(SizeSmall).FontWeight(WeightSemibold).TextColor(colors.Color(p, q.SenderID)).SingleLine()
					ui.Text(c, q.Body).FontSize(SizeSmall).TextColor(p.TextMuted).SingleLine()
				})
				xs := composerTarget(c, controlHeight(c))
				if IconButton(c, Ghost, IconX, "Cancel reply").Size(xs, xs).Clicked() {
					st.Reply = nil
				}
			})
		}
		if st.Voice.Active {
			voiceRow(c, st, true) // recording: the bar takes the pill's place
		} else {
			rowPad, pillHeight, fieldPad := float32(S2), float32(40), float32(10)
			if short {
				rowPad, pillHeight = S05, composerTarget(c, 40)
				fieldPad = max(0, (pillHeight-SizeBodyTouch*1.45-S05)/2)
			}
			ui.Row(c.Key("composer-row")).Padding(rowPad, S2).Gap(S2).AlignItems(ui.End).Children(func() {
				plusMenu(c, roundIcon(c, IconPlus, "Attach or create", ui.Transparent, p.Text), st)
				pill := ui.Row(c).Grow(1).MinWidth(0).MinHeight(pillHeight).PaddingStart(S4).PaddingEnd(S1).Gap(S1).
					Radius(20).Background(p.Raised).AlignItems(ui.End)
				if !p.Dark {
					pill.Border(1, p.Border)
				}
				pill.Children(func() {
					composerField(c.Key("composer-input"), st, placeholder, SizeBodyTouch, roomComposerLines(c, SizeBodyTouch, 6), Touch(c)).MarginY(fieldPad)
					r.EmojiButton = roundIcon(c, IconSmile, "Emoji, GIFs and stickers", ui.Transparent, p.TextMuted)
					r.GIFButton = r.EmojiButton
					r.Emoji, r.Unified = r.EmojiButton.Clicked(), true
				})
				// Swap in one frame so Send never paints at an old (covered) position.
				if st.canSend() {
					s := roundIcon(c.Key("send"), IconSend, "Send", p.Accent, p.OnAccent)
					s.KeepFocus() // the keyboard stays up for the next message
					if s.Clicked() {
						st.send = true
					}
				} else if st.CanRecord {
					m := roundIcon(c.Key("mic"), IconMic, "Record a voice message", ui.Transparent, p.Text)
					if m.Clicked() {
						st.wantMic = true
					}
				}
			})
		}
	})
	if st.send {
		st.send = false
		if st.canSend() {
			r.Send = true
		}
	}
	st.takePlus(&r)
	return r
}

func roundIcon(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	p := Of(c)
	s := composerTarget(c, 40)
	b := ui.ButtonBase(c.Key(label)).Size(s, s).Radius(RadiusFull).AlignItems(ui.Center).Justify(ui.Center).Label(label).Shrink(0)
	switch {
	case bg.A > 0 && b.Pressed():
		bg = p.AccentPressed
	case bg.A == 0 && b.Pressed():
		bg = p.Pressed
	case bg.A == 0 && b.Hovered():
		bg = p.Hover
	}
	b.Background(b.AnimateColor("bg", bg, Color))
	Pressable(b)
	b.Children(func() { ui.Icon(c, icon).Size(21, 21).TextColor(fg) })
	return b
}
