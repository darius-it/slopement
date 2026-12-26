package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// sideBg is the sidebars' background: the window's material while the
// theme follows the system (it tracks the system's appearance), else the
// kit's BgSubtle.
func (a *App) sideBg(c *ui.Context) ui.Color {
	p := kit.Of(c)
	if !a.glass(c) {
		return p.BgSubtle
	}
	if a.prefs.glass == glassClear {
		return ui.Transparent
	}
	// Tinted: the sidebar's own colour over the material, so the wallpaper
	// shows faintly but never washes the sidebar out (too light, or milky
	// over a bright desktop): steady contrast whatever is behind.
	if c.Theme().Dark {
		return p.BgSubtle.Alpha(0.78)
	}
	return p.BgSubtle.Alpha(0.66)
}

// Window glass settings.
const (
	glassOff = iota
	glassTinted
	glassClear
)

// glass reports whether the window's material shows: chosen, available
// (macOS, Windows 11), and only while the theme follows the system, as
// the material does.
func (a *App) glass(c *ui.Context) bool {
	return a.prefs.glass != glassOff && a.theme == 0 && c.Vibrancy()
}

const desktopRoomWidth = 440 // space for the message field and its controls

// desktopWidths gives the chat priority over the navigation list.
func (a *App) desktopWidths() (w, listWidth float32) {
	w = a.viewWidth
	nav := a.nav.Resolve(false)
	if nav == kit.NavRail {
		w -= kit.RailWidth
	}
	if a.sidebar {
		switch nav {
		case kit.NavTabs:
			listWidth = 300
		case kit.NavInbox:
			listWidth = 340
		default:
			// Keep the chat list and its controls in place when the main pane changes.
			listWidth = min(288, max(216, w-desktopRoomWidth))
		}
		if nav != kit.NavRail && a.view == viewRoom {
			listWidth = min(listWidth, max(216, w-desktopRoomWidth))
		}
	}
	return w, listWidth
}

func (a *App) docksRoomPanel(p panel) bool {
	w, list := a.desktopWidths()
	return w-list >= desktopRoomWidth+sidePanelWidth(p)
}

func (a *App) desktop(c *ui.Context) {
	w, listWidth := a.desktopWidths()
	// Keep Start a chat in the title row when the contact filters need more room.
	const peopleHeaderMinWidth = 600
	narrowPeople := w-listWidth < peopleHeaderMinWidth
	ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		switch a.nav.Resolve(false) {
		case kit.NavTabs:
			if listWidth > 0 {
				a.tabsColumn(c, listWidth)
			}
		case kit.NavInbox:
			if listWidth > 0 {
				a.inboxColumn(c, listWidth)
			}
		default:
			a.railSidebar(c, listWidth)
		}
		a.main(c, narrowPeople)
	})
}

// main is the desktop's open room, People, Settings, or search.
func (a *App) main(c *ui.Context, narrowPeople bool) {
	p := kit.Of(c)
	ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Background(p.Bg).Children(func() {
		switch a.view {
		case viewPeople:
			a.peopleView(c, false, narrowPeople)
		case viewSettings:
			a.settingsView(c, false)
		case viewSearch:
			a.searchView(c, false)
		default:
			r, ok := a.roomByID(a.room)
			if !ok {
				a.emptyMain(c)
				return
			}
			a.roomView(c, false)
			if a.panel != panelNone {
				if a.docksRoomPanel(a.panel) {
					a.sidePanel(c, r)
				} else {
					a.roomPanelDialog(c, r)
				}
			}
		}
	})
}

// emptyMain is shown with no room open.
func (a *App) emptyMain(c *ui.Context) {
	p := kit.Of(c)
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(kit.S2).DragWindow().Children(func() {
		ui.Icon(c, kit.IconMessage).Size(32, 32).TextColor(p.TextFaint)
		title := "Select a chat"
		if cm, ok := a.communityOf(a.community); ok {
			title = "Select a room in " + cm.Name
		}
		ui.Text(c, title).FontSize(kit.SizeBody).TextColor(p.TextMuted)
		ui.Row(c).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "or press").FontSize(kit.SizeSmall).TextColor(p.TextFaint)
			kit.Kbd(c, a.workflowKey(switcherShortcut).label())
		})
	})
}

// topBarHeight is the thin bar across the window's top that holds the
// native window controls (macOS's traffic lights, Windows' and Linux's
// buttons); everything else starts under it.
const topBarHeight = 32

// topBarNameRoom is the least width the place's name keeps when the top bar's
// two sides are made equal.
const topBarNameRoom = 160

// topBar is that bar: the sidebar's material, a hairline under it, the
// place you're in, small and muted, in the middle. It drags the window and
// double-clicking it zooms, as a title bar does.
func (a *App) topBar(c *ui.Context) {
	p := kit.Of(c)
	bar := c.TitleBar()
	// The window's controls are on one side only (Windows' buttons at the
	// right, macOS's lights at the left): the same room is left on the other,
	// so the name is in the middle of the window and not of what is left of it.
	// A window too narrow for that keeps the room for the name instead.
	const arrows = 2*26 + 2
	var before, after float32 // empty room beside the name that evens the sides
	side := max(bar.Left, bar.Right)
	if w, _ := c.Size(); w-2*(side+kit.S3+arrows) >= topBarNameRoom {
		before, after = side-bar.Left, side-bar.Right
	}
	ui.Row(c).Height(max(topBarHeight, bar.Height)).Shrink(0).Padding(0, bar.Right+kit.S3, 0, bar.Left+kit.S3).
		AlignItems(ui.Center).Justify(ui.Center).Background(a.sideBg(c)).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
		DragWindow().Children(func() {
		// Back and forward through the places visited, as a browser's: the
		// arrows at the left, the place's name still in the middle (an equal
		// space at the right keeps it there). The mouse's side buttons and
		// ⌘[ ⌘] / Alt+←→ do the same (nav.go).
		ui.Row(c.Key("navarrows")).Width(arrows).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
			if kit.IconButton(c, kit.Ghost, kit.IconArrowLeft, "Back").Size(26, 26).Disabled(!a.canGoBack()).Clicked() {
				a.navGo(-1)
			}
			if kit.IconButton(c, kit.Ghost, kit.IconArrowRight, "Forward").Size(26, 26).Disabled(!a.canGoForward()).Clicked() {
				a.navGo(1)
			}
		})
		ui.Box(c).Width(before).Shrink(0)
		ui.Row(c.Key("placename")).Grow(1).MinWidth(0).Justify(ui.Center).Children(func() {
			ui.Text(c, a.placeName()).FontSize(kit.SizeCaption).FontWeight(kit.WeightMedium).TextColor(p.TextMuted).SingleLine().Shrink(1)
		})
		ui.Box(c).Width(arrows + after).Shrink(0)
	})
}

// placeName names where the user is, for the top bar.
func (a *App) placeName() string {
	switch a.view {
	case viewPeople:
		return "People"
	case viewSettings:
		return "Settings"
	case viewUnreadInbox:
		return "Inbox"
	}
	if r, ok := a.roomByID(a.room); ok {
		if cm, ok := a.communityOf(r.Community); ok {
			return cm.Name + " · #" + r.Name
		}
		return r.Name
	}
	return "slopement"
}

// listHeader is a list column's title row; it drags the window.
func listHeader(c *ui.Context, title string, action *ui.SVG, label string) (pressed bool) {
	ui.Row(c).Height(52).PaddingStart(kit.S4).PaddingEnd(kit.S2).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
		ui.Text(c, title).FontSize(kit.SizeTitle).FontWeight(kit.WeightSemibold).Grow(1).SingleLine()
		if action != nil {
			pressed = kit.IconButton(c, kit.Ghost, action, label).Clicked()
		}
	})
	return pressed
}

// ---- Rail -----------------------------------------------------------------

// rail is the Rail layout's first column: Chats, then the communities, the
// +, and the user at the foot.
func (a *App) rail(c *ui.Context, showInbox, showAccount bool) {
	p := kit.Of(c)
	ui.Column(c).Width(kit.RailWidth).Shrink(0).Background(a.sideBg(c)).DragWindow().Children(func() {
		a.railItems(c, p, showInbox, showAccount)
	})
}

// railItems are the rail's contents, under its top strip.
func (a *App) railItems(c *ui.Context, p *kit.Palette, showInbox, showAccount bool) {
	ui.Column(c).Grow(1).Padding(kit.S2, 0, kit.S3, 0).Gap(kit.S2).BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {
		mentions := 0
		for _, r := range a.roomList() {
			if r.Community == "" {
				mentions += r.Mentions
			}
		}
		if kit.RailItem(c, kit.RailItemData{ID: "chats", Name: "Chats", Icon: kit.IconMessage, Mention: mentions},
			a.community == "").Clicked() {
			a.chooseScope("")
			a.view = viewRoom
		}
		if showInbox {
			ui.Row(c).Justify(ui.Center).Children(func() { a.badgedInboxButton(c) })
		}
		kit.RailDivider(c)
		comms := a.communities()
		a.railLS.Key = func(i int) any {
			if i < len(comms) {
				return comms[i].ID
			}
			return "add-space"
		}
		ui.List(c.Key("rail-communities"), &a.railLS, len(comms)+1, func(i int) {
			if i == len(comms) {
				a.railAdd(c)
				return
			}
			cm := comms[i]
			if i > 0 && comms[i-1].Favourite && !cm.Favourite {
				kit.RailDivider(c) // favourites above the rest
			}
			unread, ment := a.communityCounts(cm)
			item := kit.RailItem(c, kit.RailItemData{ID: cm.ID, Name: cm.Name, Unread: unread, Mention: ment, Avatar: kit.AvatarSpec{Image: a.avatarPic(cm.Avatar)}},
				a.community == cm.ID)
			kit.ContextMenu(c, item, func(m *ui.Menu) { a.communityMenu(cm, m) })
			// Drag a community to where it should be on the rail.
			a.reorderable(c, item, cm)
			if item.Clicked() {
				a.chooseScope(cm.ID)
				a.view = viewRoom
			}
		}).Grow(1).MinHeight(0).Gap(kit.S2).Scrollbars(false)
		if showAccount {
			ui.Column(c).Shrink(0).AlignItems(ui.Center).Gap(kit.S2).Children(func() {
				a.railSettings(c, true)
				a.meButton(c, 32, true)
			})
		}
	})
}

func (a *App) railAdd(c *ui.Context) {
	var add kit.RailAddAction
	kit.RailAdd(c, &add)
	switch add {
	case kit.RailAddCreate:
		a.openRooms(1, 2)
	case kit.RailAddJoin:
		a.openRooms(0, 0)
	case kit.RailAddExplore:
		a.openRooms(2, 0)
	}
}

// meButton is the user's avatar: it opens the account menu. With emoji, their
// status emoji sits on its corner (the Rail's: the other layouts say the status
// in words beside it, see meNameAndStatus).
func (a *App) meButton(c *ui.Context, size float32, emoji bool) {
	me := a.src.Me()
	tip := me.Name
	if me.Status.Set(a.now) {
		tip = me.Name + " · " + me.Status.Emoji + " " + me.Status.Text
	}
	// Built in the quiet menu theme: the menu it opens highlights its rows
	// in the hover gray, not the accent fill, which drowned the account
	// rows' pictures and Log out buttons.
	ui.Themed(c, kit.QuietMenuTheme(c)).Background(ui.Transparent).Shrink(0).Children(func() {
		b := ui.ButtonBase(c.Key("me")).Radius(kit.RadiusFull).Label("Account menu")
		kit.Pressable(b)
		kit.SideTooltip(c, b, tip) // the rail's bottom: beside it, to the right
		b.Children(func() {
			kit.Avatar(c, a.avatar(me, size))
			if emoji && me.Status.Emoji != "" && me.Status.Set(a.now) {
				ui.Box(c).Attach(ui.AnchorTopRight, ui.AnchorCenter).Top(4).Left(-4).PassThrough().Children(func() {
					ui.Text(c, kit.StatusMark(me.Status.Emoji)).FontSize(12).SingleLine()
				})
			}
		})
		// A press opens the account menu: status, profile, switching accounts.
		kit.MenuButton(c, b, a.meMenu)
	})
}

// communityCounts sums a community's rooms.
func (a *App) communityCounts(cm model.Community) (unread bool, mentions int) {
	for _, id := range a.communityRoomIDs(cm, 0) {
		if r, ok := a.src.Room(id); ok {
			unread = unread || a.hasMessageUnread(id) || (!r.Muted && r.Unread > 0)
			if !r.Muted {
				mentions += r.Mentions
			}
		}
	}
	return
}

// railColumn is the Rail layout's list: Chats, or the community picked.
func (a *App) railColumn(c *ui.Context, width float32) {
	p := kit.Of(c)
	ui.Column(c).Width(width).Shrink(0).Background(a.sideBg(c)).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {
		a.railSearchRow(c, width)
		if cm, ok := a.communityOf(a.community); ok {
			a.bindChatPane(c, ui.Scroll(c.Key("cm:"+cm.ID))).Grow(1).MinHeight(0).PaddingX(kit.S2).Children(func() {
				a.communityHome(c, cm)
				ui.Box(c).Height(1).Background(p.Border).MarginY(kit.S1)
				a.communityRooms(c, cm)
			})
		} else {
			listHeader(c, "Chats", nil, "")
			a.chatsListView(c, "chats", false)
		}
	})
}

func (a *App) communityOf(id string) (model.Community, bool) {
	for _, cm := range a.communityList() {
		if cm.ID == id {
			return cm, true
		}
	}
	return model.Community{}, false
}

// ---- Tabs -----------------------------------------------------------------

// tabsColumn is the Tabs layout's list: a Chats / Communities switch.
func (a *App) tabsColumn(c *ui.Context, width float32) {
	p := kit.Of(c)
	ui.Column(c).Width(width).Shrink(0).Background(a.sideBg(c)).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {
		ui.Column(c).Padding(kit.S3).Gap(kit.S3).DragWindow().Children(func() {
			previous := a.tab
			kit.Tabs(c.Key("tabs"), &a.tab, "Chats", "Communities")
			if a.tab != previous {
				a.cancelPendingRoomVisits()
			}
			ui.Row(c).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
				if a.switcherButton(c.Key("search")).Grow(1).MinWidth(0).Clicked() {
					a.toggleSwitcher()
				}
				a.inboxButton(c)
			})
		})
		if a.tab == 0 {
			a.chatsListView(c, "tab0", true)
		} else {
			a.bindChatPane(c, ui.Scroll(c.Key("tab"+strconv.Itoa(a.tab)))).Grow(1).PaddingX(kit.S2).Gap(1).
				Children(func() { a.communitiesTab(c) })
		}
		ui.Row(c).Padding(kit.S2, kit.S3).Gap(kit.S2).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).Children(func() {
			a.meButton(c, 28, false)
			a.meNameAndStatus(c)
			if kit.IconButton(c, kit.Ghost, kit.IconSettings, "Settings").Clicked() {
				a.view = viewSettings
			}
		})
	})
}

// meNameAndStatus is the user's name with their status under it, at the foot
// of the Tabs and One inbox lists. One click on the status edits it (and with
// none set, "Set a status" asks for one).
func (a *App) meNameAndStatus(c *ui.Context) {
	p := kit.Of(c)
	me := a.src.Me()
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Text(c, me.Name).FontSize(kit.SizeSmall).FontWeight(kit.WeightMedium).SingleLine()
		b := ui.ButtonBase(c.Key("my-status")).AlignSelf(ui.Start).MaxWidthPercent(100).MarginStart(-kit.S1).PaddingX(kit.S1).
			Radius(kit.RadiusSm).Justify(ui.Start).AlignItems(ui.Center).Label("Edit your status")
		kit.RowFill(c, b, false)
		b.Children(func() {
			if me.Status.Set(a.now) {
				kit.StatusLine(c, status(me.Status), a.now, false)
			} else {
				ui.Text(c, "Set a status").FontSize(kit.SizeSmall).TextColor(p.TextFaint).SingleLine()
			}
		})
		if b.Clicked() {
			a.openStatusEditor(me.Status)
		}
	})
}

// ---- One inbox ------------------------------------------------------------

// inboxColumn is the One inbox layout's list, width wide (0: grow).
func (a *App) inboxColumn(c *ui.Context, width float32) {
	p := kit.Of(c)
	col := ui.Column(c).Background(a.sideBg(c)).BorderWidth(0, 1, 0, 0).BorderColor(p.Border)
	if width > 0 {
		col.Width(width).Shrink(0)
	} else {
		col.Grow(1)
	}
	col.Children(func() {
		if listHeader(c, "Inbox", kit.IconPencil, "New chat") {
			a.view = viewPeople
		}
		ui.Column(c).PaddingX(kit.S3).PaddingY(kit.S1).Gap(kit.S2).Children(func() {
			ui.Row(c).Gap(kit.S1).AlignItems(ui.Center).Children(func() {
				if a.switcherButton(c.Key("search")).Grow(1).MinWidth(0).Clicked() {
					a.toggleSwitcher()
				}
				a.inboxButton(c)
			})
			ui.ScrollHorizontal(c.Key("chat-filters")).Gap(kit.S1).Scrollbars(false).Children(func() {
				for i, l := range []string{"All", "People", "Communities", "Unread"} {
					if kit.Chip(c.Key("f"+l), l, a.filter == i).Clicked() {
						a.filter = i
					}
				}
			})
		})
		a.inboxList(c)
		if width > 0 {
			ui.Row(c).Padding(kit.S2, kit.S3).Gap(kit.S2).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).Children(func() {
				a.meButton(c, 28, false)
				a.meNameAndStatus(c)
				if kit.IconButton(c, kit.Ghost, kit.IconUsers, "People").Clicked() {
					a.view = viewPeople
				}
				if kit.IconButton(c, kit.Ghost, kit.IconSettings, "Settings").Clicked() {
					a.view = viewSettings
				}
			})
		}
	})
}

// ---- Phone ----------------------------------------------------------------

// phone is the compact layout: the lists under a tab bar, and the room
// pushed over them, the two pages of a router (phonenav.go).
func (a *App) phone(c *ui.Context) { a.phoneNavView(c) }

// phoneLists is the page under the room: the tabs, with their bar.
func (a *App) phoneLists(c *ui.Context) {
	p := kit.Of(c)
	inbox := a.nav.Resolve(true) == kit.NavInbox
	if a.view == viewSearch { // message search takes the whole screen, with a Back
		ui.Column(c).Grow(1).MinHeight(0).Background(p.Bg).Children(func() { a.searchView(c, true) })
		return
	}
	page := ui.Column(c).Grow(1).MinHeight(0).Background(p.Bg)
	// Under a room the app slides out after a swipe back (phonenav.go), the
	// lists do as the router's: 30% as far back as the room still covers,
	// shaded as much as it does.
	if gap := a.swipeGap(c); gap > 0 {
		w, _ := c.Size()
		page.Translate(-0.3*gap, 0).DrawOver(func(pt *ui.Painter, rc ui.Rect) {
			pt.Fill(rc, kit.PageShade(gap/w), 0)
		})
	}
	page.Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			switch {
			case a.phoneTab == 3:
				a.settingsView(c, false)
			case a.phoneTab == 2:
				a.peopleView(c, false, false)
			case a.phoneTab == phoneInboxTab:
				a.unreadInboxView(c)
			case inbox:
				a.inboxColumn(c, 0)
			case a.phoneTab == 1:
				if listHeader(c, "Communities", kit.IconPlus, "Join or create") {
					a.openRooms(2, 0)
				}
				a.phoneCommunities(c)
			default:
				if listHeader(c, "Chats", kit.IconPencil, "New chat") {
					a.cancelPendingRoomVisits()
					a.phoneRoomStop = phoneRoomStop{}
					a.phoneTab = 2
				}
				ui.Column(c).PaddingX(kit.S3).PaddingY(kit.S1).Children(func() {
					if kit.SearchButton(c.Key("search"), "Search", "").Clicked() {
						a.toggleSwitcher()
					}
				})
				a.chatsListView(c, "chats", false)
			}
		})
		names := []string{"Chats", "Communities", "People", "Settings", "Inbox"}
		icons := []*ui.SVG{kit.IconMessage, kit.IconUsers, kit.IconUser, kit.IconSettings, kit.IconInbox}
		// What is waiting, tab by tab: so a message in a community says to look
		// there, not only in Chats. One inbox has chats and communities together.
		chatsN, commsN := a.tabCounts()
		counts := []tabCount{chatsN, commsN, {}, {}, a.inboxCount()}
		if inbox {
			names[0], names[1], icons[1] = "Inbox", "Calls", kit.IconPhone
			counts[0], counts[1] = counts[phoneInboxTab], tabCount{}
			names[phoneInboxTab] = "Unread"
		}
		if i := a.tabBar(c, names, icons, counts); i >= 0 {
			if i != a.phoneTab && !(inbox && i == 1) {
				a.cancelPendingRoomVisits()
				a.phoneRoomStop = phoneRoomStop{}
			}
			if i == phoneInboxTab {
				a.openCompactInbox()
			} else if inbox && i == 1 {
				a.toast = "Calls are coming soon"
			} else {
				a.phoneTab = i
				a.view = []view{viewRoom, viewRoom, viewPeople, viewSettings}[i]
			}
		}
	})
}

// tabBar is the phone's tab bar; it returns the tab pressed, or -1. (In a
// packaged phone build this becomes mygo.NewTabs, the system's.)
func (a *App) tabBar(c *ui.Context, names []string, icons []*ui.SVG, counts []tabCount) (pressed int) {
	p := kit.Of(c)
	pressed = -1
	ui.Row(c).Height(64).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).Background(p.Bg).Padding(kit.S2, 0, 0, 0).Children(func() {
		for _, i := range []int{0, 1, phoneInboxTab, 2, 3} {
			n := names[i]
			fg := p.TextMuted
			if i == a.phoneTab {
				fg = p.AccentStrong
			}
			var cnt tabCount
			if i < len(counts) {
				cnt = counts[i]
			}
			label := n
			if cnt.mentions > 0 {
				label += ", " + strconv.Itoa(cnt.mentions) + " mentions"
			} else if cnt.unread > 0 {
				label += ", " + strconv.Itoa(cnt.unread) + " unread"
			}
			tab := ui.ButtonBase(c.Key("tab:" + n)).Grow(1).Gap(2).Column().AlignItems(ui.Center).Label(label).
				Description(cnt.markerDescription()).AccessSelected(i == a.phoneTab).Radius(kit.RadiusMd)
			kit.PressFill(c, tab)
			tab.Children(func() {
				// The count sits on the icon's top right corner, solid, so a tab
				// with something waiting reads from the bar (Mobbin's chat apps).
				ui.Box(c).Children(func() {
					ui.Icon(c, icons[i]).Size(22, 22).TextColor(fg)
					if cnt.unread > 0 || cnt.mentions > 0 || cnt.marked {
						ui.Box(c).Attach(ui.AnchorTopRight, ui.AnchorCenter).Top(1).Left(2).PassThrough().Children(func() {
							if cnt.mentions > 0 {
								kit.SolidCount(c, cnt.mentions, true, p.Bg)
							} else if cnt.unread > 0 {
								kit.SolidCount(c, cnt.unread, false, p.Bg)
							} else {
								kit.Dot(c, false)
							}
						})
					}
				})
				ui.Text(c, n).FontSize(10).FontWeight(kit.WeightMedium).TextColor(fg)
			})
			if tab.Clicked() {
				pressed = i
			}
		}
	})
	return pressed
}
