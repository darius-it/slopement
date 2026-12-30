// Package app is slopement itself: the shell (rail, lists, the open room,
// the side panel), People, Settings and every overlay, on a model.Source.
// It is built from package kit alone; the Matrix layer (to come) and the
// mock (model/mock) feed it the same way.
package app

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/linkpreview"
	"slopement/model"
	"slopement/picker"
	"slopement/platform"
)

// view is what the main area shows.
type view int

const (
	viewRoom view = iota
	viewPeople
	viewSettings
	viewSearch      // message search (search.go)
	viewUnreadInbox // compact Inbox tab
)

// panel is the right panel beside the room; it stays open across rooms.
type panel int

const (
	panelNone panel = iota
	panelInfo
	panelMembers
	panelPins
	panelThread // the open thread (threads.go); not restored on a launch
)

// App is the app's UI state. The data is the Source's.
type App struct {
	src    model.Source
	pick   *picker.Controller
	now    time.Time
	colors kit.UserColors

	// Appearance.
	theme int // 0 the system's, 1 light, 2 dark
	nav   kit.NavLayout

	// Where the user is.
	view      view
	room      string // the open room ("" none)
	community string // the community open (Rail: its rail item; Tabs: opened)
	tab       int    // Tabs: 0 Chats, 1 Communities
	filter    int    // One inbox: All, People, Communities, Unread
	expanded  map[string]bool
	phoneTab  int  // compact: Chats, Communities, People, Settings, Inbox
	pushed    bool // compact: the room is pushed over the lists
	panel     panel
	sidebar   bool // the list column is shown (desktop)
	settings  string
	lastRooms []string // most recent first, for the switcher

	roomPanelOpen         bool // stable identity for the desktop overlay, derived from panel
	chatPane              ui.Handle
	keyboardHelp          bool
	workflowKeys          map[string]string // local overrides for configurable app shortcuts
	workflowCapture       ui.Handle
	shortcutTextComposing bool // focused non-modal built-in text field has preedit this pass

	// Per-room.
	drafts   map[string]*kit.ComposerState
	lists    map[string]*ui.ListState
	scrolls  map[string]*ui.ScrollState
	reveals  kit.Reveals
	docs     map[string]parsed
	roomMenu map[string]bool

	messageUnread           map[string]unreadBookmark // local to this account, independent of Matrix reads
	unreadReviewRoom        string                    // marker-only visit; no automatic read to the room's end
	unreadLatest            unreadLatestHandoff
	following               readAlong
	unreadWrite             *unreadStoreWrite
	unreadStoreBlocked      bool
	writeUnreadStoreForTest func(string, map[string]unreadBookmark) error

	// The state file (uistate.go): its path, what was last written, and a
	// write already scheduled.
	statePath    string
	stateLast    string
	statePending bool
	stateWritten chan struct{}
	// Tests' file dialogs (dialogs.go), and the key storage dialog (keys.go).
	pickFileFn       func(title, ext string, done func(path string))
	openPictureFn    func(mygo.OpenDialogOptions) ([]string, error)
	saveFileFn       func(title, name string, done func(path string))
	saveCopyFn       func(path, name string) (string, error) // a phone's picker (download.go)
	keys             keysDialog
	source           eventSource                         // "View source" (source.go)
	editHistory      *editHistory                        // versions of one edited message
	testRowHook      func(*model.Event)                  // tests: runs inside each timeline row (to make one panic)
	rowPanics        []string                            // what a timeline row panicked with (a row shows as broken, not the view)
	previewFetcher   *linkpreview.Client                 // fetches previews from this device (previews.go)
	previewsDirect   bool                                // which source previews were asked from
	keysAsked        bool                                // the key status was asked for since the Security page opened
	confirmLogs      func(answer func(include, ok bool)) // tests' answer to the export logs dialog
	fc               frameCache                          // what this frame built from the lists (framecache.go)
	sc               srcCache                            // the source's lists, kept while it does not change
	srcGen           uint64                              // counts the source's changes
	scope            string                              // the list shown last frame (scope.go)
	scopeInit        bool                                // scope has been set
	scopeRooms       map[string]string                   // each list's last open room
	membersLS        ui.ListState                        // the Members panel's scroll (panels.go)
	membersRoom      string                              // whose it is
	inboxLS          ui.ListState                        // One inbox's scroll
	unreadInboxLS    ui.ListState                        // compact Inbox's scroll
	unreadPopup      unreadInboxPopupState
	chatsLS          ui.ListState             // the Chats list's scroll (lists.go)
	noteEd           noteEditor               // private nickname and note dialog
	railLS           ui.ListState             // communities between the fixed rail controls
	nameColorEd      nameColorEditor          // the selected profile's hex colour (namecolor.go)
	roomNickEd       roomNickEditor           // a room's private name (roomnick.go)
	shareIn          Share                    // what other apps handed over, collected (shareto.go)
	shareWait        bool                     // the burst is being waited out
	shareDlg         shareDialog              // "Send to…"
	updCheck         bool                     // the switch "Check for updates at startup"
	updInit          bool                     // updCheck was read from the saved choice
	upd              updateDialog             // an update found (updates.go)
	fwd              forwardDialog            // "Forward" (forward.go)
	trail            navHistory               // back and forward (nav.go)
	peopleOther      bool                     // include other homeservers in People
	peopleBridged    bool                     // include recognized bridge accounts in People
	phoneNav         *ui.Router               // a phone's pages: the lists, and the room over them (phonenav.go)
	phoneRoomStop    phoneRoomStop            // room and originating tab of its router entry
	navSeen          string                   // the router's page as the app last saw it
	roomX, roomXPrev float32                  // where the room's page was in the last two frames (phonenav.go: a swipe back that is let go)
	popFrom          float32                  // where the room was as a swipe back let go: the slide out starts there
	popAt            time.Time                // when that slide began
	swipeOut         bool                     // the app slides the room out after a swipe back (phonenav.go: mygo loses the finger's place)
	navPop           bool                     // the router was just sent back: the slide out is a curve (phonenav.go)
	navStarted       bool                     // the router has shown a page (the first may come at once)
	blurSink         ui.Handle                // takes the focus as a room closes, so the keyboard goes (blur.go)
	wasInRoom        bool                     // a room was shown last frame
	focusRoom        string                   // a room just opened: its composer takes the focus (room.go)
	klipyDraft       string                   // the KLIPY key being typed (gifsettings.go)
	gifFolders       []string                 // folders of pictures the GIF picker also offers (gifsettings.go)
	files            map[string][]waitingFile // per room, waiting in the composer (files.go)
	previews         map[string]*previewState // link previews by URL (previews.go)
	noPreview        map[string]bool          // messages whose preview the user dismissed
	msgPop           msgPopState              // phones: a message's menu, over the blurred chat (msgmenu.go)
	msgRoom, msgID   string
	failRoom         string          // the room whose failed messages are known (haptics.go)
	failSeen         map[string]bool // and which they are
	jumpRoom, jumpID string          // a jump to a message asked for (jump.go)
	jumpSince        time.Time       // when that jump was asked for (it pages history in until found)
	jumpAt           time.Time       // the target's time when known (zero if not)
	jumpLooking      bool            // the jump is paging history in, looking for it
	jumpUnread       bool            // aim at the private marker rather than the message
	flash            string          // the message just jumped to, in its blink's color
	flashOut         string          // the one whose blink is fading out
	rs               receiptState    // the open room's, taken once a frame
	receiptsApplied  bool            // the source was told the setting (receipts.go)
	receiptsVal      bool

	// Attachments: decoded pictures by mxc URL (bounded, oldest out),
	// and the ones being fetched.
	stills       map[string]ui.ImageSource
	stillOrder   []string
	stillBusy    map[string]bool
	tenorPosters map[string]*ui.Bitmap // first frames for cached Tenor players; evicted with them
	quoteThumbs  quoteThumbCache       // small, non-animated reply thumbnails
	// Maps of shared places, by place and size (maps.go): drawn from OpenStreetMap's
	// tiles when the user allowed it, bounded, oldest out.
	maps      map[string]*ui.Bitmap
	mapOrder  []string
	mapBusy   map[string]bool
	mapActive int // maps being fetched now: the tile servers ask for few at once
	// fulls are the viewer's pictures at full resolution (a few: each is
	// big), fetched when one is opened.
	fulls     map[string]*ui.Bitmap
	fullOrder []string
	fullBusy  map[string]bool

	runUI      func(func()) // deliver background work on the UI thread; tests may run it inline
	afterInput func(func()) // Window.Update, always queued outside the current input pass

	gifs        map[string]*ui.VideoPlayer // GIF attachments' looping players (media.go)
	gifOrder    []string
	gifBusy     map[string]bool
	avatars     map[string]*ui.Bitmap // profile pictures by mxc URL (media.go)
	avatarOrder []string
	avatarBusy  map[string]bool
	// The animations of GIF profile pictures by mxc URL, nil for one that is
	// not a GIF (avataranim.go).
	avatarAnims     map[string]*ui.VideoPlayer
	avatarAnimBusy  map[string]bool
	avatarAnimOrder []string

	// Overlays.
	modals       kit.ModalPresence
	switcher     kit.SwitcherState
	statusDraft  kit.StatusDraft
	pollSheet    kit.SheetState
	pollDraft    kit.PollDraft
	pollRoom     string
	profileOpen  string // People/header: the person whose card is open
	profileSheet kit.SheetState
	profileMsg   string // the message whose sender's card is open
	leave        kit.SheetState
	leaving      string
	deleting     deleteAsk // the message about to be deleted (deletemsg.go)

	railProfileMounted bool   // the unified anchor was built in the current pass
	railProfileRequest string // self ID for the anchor to consume on its next build
	railPicture        *railPictureChooser

	// The accounts of this device (nil on the mock) and the removal being
	// confirmed.
	accounts *Accounts
	detached bool // the window moved on to another account's app
	fileSeq  int  // numbers the files waiting in composers (their thumbnails)
	// The display name being edited in Settings → Account, and whether it
	// has been taken from the profile yet.
	nameDraft  string
	nameLoaded bool
	nameSaving bool // shared by Rail and Settings until the source completes the write
	focused    bool // the window is in front (notifications stay quiet for the room in view)
	srch       searchState
	find       findState              // ⌘F: find in this chat (find.go)
	typing     map[string]*typingRoom // typing notices told to rooms (typing.go)
	// narrow: the window is phone-sized this frame (no side panels);
	// thread is the open thread, inThread says one is being drawn.
	narrow       bool
	viewWidth    float32 // logical width after applying the window zoom
	thread       threadState
	threadDrafts map[threadKey]*ui.TextBuffer
	inThread     bool
	clips        map[string]*clip // audio messages played or being loaded, by event (audio.go)
	// Join / create / explore, and inviting (rooms.go); a room to open as
	// soon as the sync has it.
	re              roomEdit              // editing a room or community (roomedit.go)
	hier            map[string]*hierState // what each community's hierarchy offers (spaces.go)
	justJoined      map[string]bool       // joined from a hierarchy list before the sync lands
	rd              roomsDialog
	inv             inviteDialog
	pendingOpen     string
	pendingOpenBy   time.Time
	sessionsAsked   bool   // the devices were asked for this visit to Security
	openURL         string // a page for the next frame to open in the browser
	removing        string
	removeAccount   kit.SheetState
	picker          kit.PickerState
	pickerRoom      string
	viewer          bool
	viewerItems     []kit.MediaSpec
	playingVideo    *playingVideo
	inlineVideoSeen bool
	videoPosters    map[videoPosterKey]*videoPoster
	posterSlots     int // includes loads for tiles that have since left view
	viewerAt        int
	people          kit.PeopleState
	call            kit.CallState
	inCall          string          // the room whose call the user is in
	tray            *mygo.Tray      // the tray icon, while "Minimize to tray" is on (tray.go)
	badge           int             // the unread count shown on the icons (traybadge.go)
	badgeTray       *mygo.Tray      // the tray that count was put on
	rec             *recording      // the voice message being recorded (voice.go)
	quitting        atomic.Bool     // the app is quitting: closing the window then really closes it (tray.go)
	holdOnClose     atomic.Bool     // closing the window hides it in the tray instead
	noticeOpen      map[string]bool // Settings → About: which licenses are open (about.go)
	callHeight      float32         // the call page's height on desktop: dragged by its divider (room.go)
	callSess        *callSession    // the real call, when the source can run one (callsession.go)
	verify          kit.SheetState
	verifyStep      int    // 0 the flow; 1 the Security Key entry
	verifyKey       string // the key being typed
	verifier        model.Verify
	verifyAsked     bool // the once-a-run prompt has shown
	toast           string
	reactTo         string            // the message the picker reacts to
	replyTo         map[string]string // per room: the event replied to
	edit            *inlineEdit       // the message edited in place (actions.go)
	roomInfo        kit.SheetState    // phones: room info
	roomSheet       kit.SheetState    // phones: a room's actions
	panelSheet      kit.SheetState    // phones: the pins or a thread, where wide windows have a side panel
	panelShown      panel             // the panel the sheet was opened for
	roomSheetID     string
	prefs           settingsPrefs

	noticeImages  map[string]uint64 // pending notification thumbnails by room
	noticeImageID uint64
	noticeVisit   *notificationVisit

	win *mygo.Window
	// MenuChanged, set by main, rebuilds the menu bar when what it checks
	// changes; OpenGallery opens the design kit's gallery (Debug menu).
	MenuChanged func()
	OpenGallery func()
	menuNav     kit.NavLayout
	menuTheme   int
}

// New returns the app on src; pick is the GIF picker's controller (nil: no
// picker, as in tests).
func New(src model.Source, pick *picker.Controller) *App {
	a := &App{
		src:        src,
		pick:       pick,
		verifier:   src.Verify(),
		now:        time.Now(),
		nav:        kit.DefaultNavLayout(),
		sidebar:    true,
		settings:   "Account",
		expanded:   map[string]bool{},
		drafts:     map[string]*kit.ComposerState{},
		lists:      map[string]*ui.ListState{},
		scrolls:    map[string]*ui.ScrollState{},
		reveals:    kit.Reveals{},
		docs:       map[string]parsed{},
		roomMenu:   map[string]bool{},
		stills:     map[string]ui.ImageSource{},
		stillBusy:  map[string]bool{},
		maps:       map[string]*ui.Bitmap{},
		mapBusy:    map[string]bool{},
		fulls:      map[string]*ui.Bitmap{},
		fullBusy:   map[string]bool{},
		files:      map[string][]waitingFile{},
		previews:   map[string]*previewState{},
		noPreview:  map[string]bool{},
		gifs:       map[string]*ui.VideoPlayer{},
		gifBusy:    map[string]bool{},
		avatars:    map[string]*ui.Bitmap{},
		avatarBusy: map[string]bool{},
		call:       kit.NewCall(),

		avatarAnims:    map[string]*ui.VideoPlayer{},
		avatarAnimBusy: map[string]bool{},
		replyTo:        map[string]string{},
		prefs:          defaultPrefs(),
	}
	a.pollDraft = kit.NewPollDraft()
	src.OnChange(func() {
		a.srcGen++ // invalidate the room lists (framecache.go)
		if room := a.unreadLatest.room; room != "" {
			// Leave and rejoin may both arrive before the next frame.
			if _, joined := a.src.Room(room); !joined {
				a.unreadLatest = unreadLatestHandoff{}
			}
		}
	})
	a.menuNav = a.nav
	return a
}

// Attach connects the app to its window: the source's and picker's
// background work comes back through it.
func (a *App) Attach(w *mygo.Window) {
	a.win = w
	a.detached = false
	a.runUI = w.Update
	a.afterInput = w.Update
	kit.ClipboardText = mygo.Clipboard.ReadText // the composer pastes plain text itself
	a.src.SetUpdate(w.Update)
	if a.pick != nil {
		a.pick.SetUpdate(w.Update)
	}
	a.focused = true // opened in front
	// Coming back also gives the open room's composer the keyboard, so a paste
	// or typing lands in it without a click (room.go ignores this on phones).
	w.OnFocus(func() { w.Update(func() { a.windowFocusChanged(true) }) })
	w.OnBlur(func() { w.Update(func() { a.windowFocusChanged(false) }) })
	w.OnMinimize(func() { w.Update(a.minimizedToTray) }) // "Minimize to tray", when it is on
	w.OnClose(a.windowClosing)                           // "When the window is closed" (tray.go)
	watchQuit(a)
	a.listenForNotices()
	// Files dropped where no element takes them (over the composer's field,
	// the side panel, a gap) still go to the open room's composer: the
	// window takes files anywhere once it has a listener.
	w.OnFileDrop(func(e *mygo.FileDropEvent) {
		paths := e.Paths
		w.Update(func() {
			if !a.detached && a.room != "" && a.view == viewRoom && len(paths) > 0 {
				a.addPaths(a.room, paths)
			}
		})
	})
}

func (a *App) windowFocusChanged(focused bool) {
	a.focused = focused
	if !focused {
		// Don't turn window reactivation into a read.
		a.unreadLatest, a.following = unreadLatestHandoff{}, readAlong{}
	}
	if chooser := a.railPicture; chooser != nil {
		if !focused {
			if chooser.open {
				chooser.lostFocus = true
			}
		} else {
			returning := chooser.protectsFocus()
			chooser.lostFocus = false
			if !chooser.open {
				a.railPicture = nil
			}
			if returning {
				return // the profile, not the composer, keeps the keyboard on return
			}
		}
	}
	if focused && a.room != "" && a.view == viewRoom {
		a.focusRoom = a.room
	}
}

// Detach ends the app's hold on the window: its handlers do nothing from
// here on. The host calls it when it swaps the window to another account's
// app.
func (a *App) Detach() {
	a.detached = true
	a.cancelPendingRoomVisits()
	a.srch.stop()
	a.closeFind()
	a.closeInlineVideo()
	a.sweepVideoPosters(true)
	a.closeClips()
}

// open explicitly selects a chat at latest. It leads the switcher's recents;
// receipt handling waits for the requested tail, not the room selection.
func (a *App) open(id string) {
	a.openRoom(id, openRoomNormally)
}

// showingRoom describes the active chat surface, not native presentation.
// Compact Back can leave a selection on the hidden page.
func (a *App) showingRoom(id string) bool {
	return id != "" && a.view == viewRoom && a.room == id && (!a.narrow || a.pushed)
}

type roomOpenMode uint8

const (
	openRoomNormally roomOpenMode = iota
	openRoomPassively
	openRoomAtMarker
)

func (a *App) openRoom(id string, mode roomOpenMode) {
	if _, ok := a.src.Room(id); !ok {
		return
	}
	a.CancelNotificationVisit()
	a.unreadPopup.open = false
	a.endUnreadReview()
	a.srch.hitRoom = ""
	if a.room != id {
		a.stopTyping(a.room) // they left the room they were typing in
		a.closeFind()
		a.closeInlineVideo()
		a.sweepVideoPosters(true)
	}
	a.room, a.view, a.pushed = id, viewRoom, true
	a.focusRoom = id // the composer takes the keyboard when the room is built (not on phones)
	a.profileMsg = ""
	switch mode {
	case openRoomAtMarker:
		a.unreadReviewRoom = id
	case openRoomNormally:
		a.visitRoomLatest(id)
	}
	recent := []string{id}
	for _, r := range a.lastRooms {
		if r != id && len(recent) < 20 {
			recent = append(recent, r)
		}
	}
	a.lastRooms = recent
}

// View is the window's content.
func (a *App) View(c *ui.Context) {
	defer a.modals.Track()()
	a.unreadLatest.ready = false
	a.finishUnreadWrite(c)
	a.frameStart()
	defer a.frameEnd()
	a.inlineVideoSeen = false
	defer func() {
		a.checkUnreadVisit()
		if !a.inlineVideoSeen || a.viewer || a.view != viewRoom {
			a.closeInlineVideo()
		}
		if a.sweepVideoPosters(!a.showVideoPosters()) {
			// Give newly visible tiles a build with any freed slots.
			c.Invalidate()
		}
	}()
	a.now = time.Now()
	a.updatesAtStart() // only if the user turned it on (Settings → About)
	a.typingTick()
	// Appearance settings: the tint, the timeline's density, the size.
	kit.SetAccent(a.prefs.accent)
	kit.Dense = a.prefs.dense
	kit.EmojiImage = a.emojiPicture // custom emoji in messages (packs.go)
	if i := a.prefs.uiSize; i >= 0 && i < len(uiSizes) {
		c.SetZoom(uiSizes[i].Zoom)
	}
	a.narrow = kit.Compact(c)
	a.viewWidth, _ = c.Size()
	a.syncVideoFullscreen()
	if a.narrow {
		a.unreadPopup.open = false
	} else if a.view == viewUnreadInbox {
		a.view = viewRoom // the compact tab isn't a desktop destination
	}
	a.receiptsSync()
	a.traySync()
	a.voiceGuard()
	a.syncColors()
	a.pendingStep()
	if a.openURL != "" { // a page to show in the browser, asked for off the view
		c.Services().OpenURL(a.openURL)
		a.openURL = ""
	}
	dark := a.theme == 2 || a.theme == 0 && c.Theme().Dark
	kit.ApplyAppearance(c, dark, a.prefs.extraContrast)
	if kit.Compact(c) && a.pushed && a.view == viewRoom {
		// A room on a phone is drawn on its wallpaper: the strips under the
		// status bar and the home indicator must be that, not the page color.
		kit.Backdrop(c, kit.Of(c).Wallpaper)
	}
	if !a.capturingWorkflowKey(c) {
		a.navKeys(c)
	}
	if a.inSearchHit() {
		if _, joined := a.src.Room(a.room); !joined {
			a.backFromSearch() // a disappearing target is not a room to keep pushed
		}
	}
	a.scopeSync()
	a.navTrack()
	a.checkUnreadVisit()
	if a.glass(c) {
		kit.WindowChrome(c) // the bar and sidebars show the window's material
	}
	// Match the tile's presentation for this build. A double-click during
	// the room build may change fullscreen, but the next build moves the player.
	videoInOverlay := a.playingVideo != nil && a.playingVideo.fullscreen
	a.railProfileMounted = false
	a.shortcutTextComposing = false
	root := ui.Column(c).Fill()
	if !a.capturingWorkflowKey(c) {
		a.keyboardShortcuts(c, root)
	}
	root.Children(func() {
		// The window's controls sit in one thin bar across the top.
		if bar := c.TitleBar(); bar.Height > 0 || bar.Bottom > 0 {
			a.topBar(c)
		}
		a.offlineBar(c) // no connection: said at the top, until it is back
		if kit.Compact(c) {
			if !a.pushed || a.view != viewRoom || a.room != a.inCall {
				a.callReturnBar(c, model.Room{})
			}
			a.blurStep(a.pushed && a.view == viewRoom)
			a.blurSinkView(c)
			a.phone(c)
		} else {
			a.desktop(c)
		}
	})
	if !a.railProfileMounted {
		a.railProfileRequest = "" // never reopen after a sidebar or layout change
		a.railPicture = nil
	}
	a.overlays(c)
	a.lookupStep(c)
	if videoInOverlay {
		a.videoFullscreenView(c)
	}
	a.keyboardHelpView(c)
	a.finishLatestVisit(c)
	a.badgeSync()
	kit.Toasts(c)
	if a.toast != "" {
		c.AddToast(ui.Toast{Title: a.toast})
		a.toast = ""
	}
	// The menu bar checks the layout and theme: rebuild it when they change.
	if (a.nav != a.menuNav || a.theme != a.menuTheme) && a.MenuChanged != nil {
		a.menuNav, a.menuTheme = a.nav, a.theme
		a.MenuChanged()
	}
	a.stateChanged()
	a.notificationStep(c)
}

func (a *App) openSettings() {
	a.cancelPendingRoomVisits()
	a.unreadPopup.open = false
	a.view, a.phoneTab = viewSettings, 3
}

// Actions are the menu bar's actions.
func (a *App) Actions() platform.Actions {
	open := func() (model.Room, bool) { return a.src.Room(a.room) }
	return platform.Actions{
		QuickSwitcher:     a.toggleSwitcher,
		QuickSwitcherKeys: a.workflowKey(switcherShortcut).label(),
		NewMessage:        a.openPeople,
		NewMessageKeys:    peopleAlias.label(),
		NewRoom:           func() { a.openRooms(1, 0) },
		JoinRoom:          func() { a.openRooms(0, 0) },
		Settings:          a.openSettings,
		SettingsKeys:      a.workflowKey(settingsShortcut).label(),
		ToggleSidebar:     func() { a.showSidebar(!a.sidebar) },
		KeyboardHelp:      a.openKeyboardHelp,
		KeyboardHelpKeys:  a.workflowKey(workflowHelpShortcut).label(),
		Appearance:        func(mode int) { a.theme = mode },
		AppearanceNow:     a.theme,
		Layout:            a.setNavLayout,
		LayoutNow:         a.nav,
		MarkRead: func() {
			if a.view == viewRoom && a.room != "" && (!a.narrow || a.pushed) {
				a.markRoomRead(a.room)
			}
		},
		Favourite: func() {
			if r, ok := open(); ok {
				a.src.SetFavourite(r.ID, !r.Favourite)
			}
		},
		Mute: func(d kit.MuteFor) { a.roomAction(a.room, kit.RoomAction{Mute: &d}) },
		RoomSettings: func() {
			a.setRoomPanel(panelInfo)
		},
		Leave: func() {
			if _, ok := open(); ok {
				a.confirmLeaveRoom(a.room)
			}
		},
		Gallery: a.OpenGallery,
	}
}

// roomAction applies a room menu's choice.
func (a *App) roomAction(id string, act kit.RoomAction) {
	r, ok := a.src.Room(id)
	if !ok {
		return
	}
	switch {
	case act.SetLevel:
		if nl, ok := a.src.(model.NotifyLevels); ok {
			nl.SetNotifyLevel(id, model.NotifyLevel(act.Level))
			a.toast = r.Name + ": notifications set to " + kit.NotifyLevelNames[act.Level]
		} else {
			a.toast = "This account can't change a room's notifications here"
		}
	case act.Mute != nil:
		until := time.Time{}
		if *act.Mute != 0 {
			until = a.now.Add(time.Duration(*act.Mute))
		}
		a.src.Mute(id, until)
		a.toast = r.Name + ": " + kit.MutedUntilText(until, a.now)
	case act.Unmute:
		a.src.Unmute(id)
	case act.ToggleFav:
		a.src.SetFavourite(id, !r.Favourite)
	case act.ToggleLow:
		a.src.SetLowPriority(id, !r.LowPriority)
	case act.MarkRead:
		a.markRoomRead(id)
	case act.MarkUnread:
		if a.unreadLatest.room == id {
			a.unreadLatest = unreadLatestHandoff{}
		}
		if a.following.room == id {
			a.following = readAlong{}
		}
		a.src.MarkUnread(id)
	case act.Rename:
		a.openRoomNick(id)
	case act.CopyLink:
		target := r.Alias // the room's address, else its ID
		if target == "" {
			target = r.ID
		}
		a.copyToClipboard("https://matrix.to/#/"+target, "Link copied")
	case act.Settings:
		// Opening info beside the visible chat isn't a new visit.
		// setRoomPanel still cancels if info covers the chat.
		if a.narrow || !a.showingRoom(id) {
			a.openRoom(id, openRoomPassively)
		}
		a.setRoomPanel(panelInfo)
	case act.Leave:
		a.confirmLeaveRoom(id)
	}
}
