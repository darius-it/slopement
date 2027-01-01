# Changelog

What is new in each release, in plain words. The release workflow puts the
section named after the tag (or, failing that, "Unreleased") at the top of the
GitHub release notes. Add a line under **Unreleased** for every change a user
would notice; when you tag a release, rename that heading to the tag
(`## v0.2.0-alpha.1`) and start a fresh **Unreleased** above it.

## Unreleased

### Added
- On desktop, use Vim-style shortcuts to move between the chat list, timeline and message field, or visit unread chats. See Help → Keyboard Shortcuts for the active bindings, and Settings → Keyboard shortcuts to change or reset them.
- Rebind Quick Switcher, Unread Inbox, People, Search, Find, Pins and Settings for each account on this device. The shortcut reference also lists fixed alternatives and editing keys.
- Copy a picture from the full-size viewer: the Copy image button, or a right-click on the picture. Right-clicking a picture in the chat already offered it.

### Changed
- A picture sent with words is one message now, with the words above the picture on desktop and phone. You can edit the words afterwards. With several files, or one that is not a picture, the words go first and the files follow in the order you chose them.
- Messages, files, stickers and polls you send go out one after another, in the order you sent them. Without a connection they wait, and go out by themselves when it is back, without being sent twice. Keep the app open until then: what is still waiting when you quit is not kept.
- A message the server refused can be discarded as well as sent again, and does not hold up the ones after it.
- Deleting a message can include a reason. Saving an edit with no text left asks whether to delete the message; Cancel takes you back to the edit.
- Replies show a small still of the quoted image, GIF, or already loaded link preview, in the timeline and while composing. The quote keeps the sender's caption and stays readable when no thumbnail is available.

### Fixed
- Pasting a picture no longer waits for the clipboard while the window is being drawn, a likely cause of crashes on Linux. The picture goes to the chat you pasted it in, and your draft stays.
- Chats with new messages always show it. Rooms set to mentions only, and accounts with notifications turned off, looked read even when they weren't: they now get a dot and a bold name in every list, the unread Inbox and the Unread filter, until you read them here or on another device. Muted chats stay quiet.
- Messages that arrive while you are reading a chat, with the window focused and the chat at its end, are marked read as they come. Scrolling back, leaving the window or opening something over the chat stops that.
- Start on Chats without opening the last room. Drafts and unread badges are preserved. Selecting a chat or choosing Jump to latest acknowledges the latest messages only if the visit isn't interrupted. Switching communities cancels the pending receipt; opening Room info beside the same visible chat does not. Returning to the window, going Back or Forward, and visiting an older message don't mark the room read. On phones, More → Mark as read explicitly clears the room's unread badge.
- Clicking a desktop message notification opens that message, including thread replies, without marking newer messages as read. If you open a dialog before the message is ready, the dialog takes priority. Older notifications that don't identify an account no longer open a chat.
- Matrix message links clicked in a chat open the exact message in a room you've joined, without marking newer messages as read.
- Search guidance and result times are easier to read, and filter chips have larger touch targets on phones.
- Reader avatars follow each person's latest position, including their own replies, instead of sticking to an earlier message.
- Complete emoji shortcodes even next to a word, such as `text:smile:`. Enter inserts just the emoji; Tab adds a space if one isn't already there. Escape closes the topmost emoji picker or suggestion list without losing your draft or jumping to the latest message.
- Emoji suggestions also work when editing a sent message, without covering Save or Cancel. Enter accepts the suggestion before saving the edit. If two packs share a shortcode, the suggestion shows the emoji that will be sent. Tab leaves web addresses intact when the cursor is just after `http:` or `https:`.
- Custom emoji with long or underscore-delimited shortcodes now show as images in sent and edited messages.
- Wide pictures show in full in the chat, with an Open image action to view them larger.
- The Rail profile popup closes when you move keyboard focus elsewhere, but stays open while you use its controls, submenus or picture chooser.
- Send, cancel, and attachment removal stay reachable in short chats when the keyboard opens. Attachments scroll in one row, and removing a file while editing no longer removes a different file from your draft.
- Quick Switcher closes on the first Escape, shortcut, or click outside it, even when a tooltip is under the pointer.
- Delayed updates no longer replace a custom status you just saved or text confirmed after a clear. Signing in on another device no longer republishes a status you already cleared. If a save loses its reply, the app checks what the server kept.
- If a later status edit and the server check both fail, the app keeps the last confirmed status. After this session confirms a clear, it shows new status text without assuming a deadline set on another device.
- Expired custom statuses are hidden on your device. Use Clear to remove the public status: automatic clearing could overwrite another device's newer status.
- A new custom status no longer disappears because it inherited the previous status's expired timer.
- Editing only a private nickname or note keeps the other field already saved on another device. Temporary connection or sign-in hiccups before sending no longer discard the edit, and an invalid server reply cannot replace your saved notes.
- Search and Find keep your place if a refresh fails. Going back from a result restores the search, then the chat or list you came from, without marking newer messages read. Unsent replies stay with their original thread.

## v0.4.1-alpha.1

### Changed
- The timeline has more room: more space between messages, between the parts of one message and between groups of messages. Compact timeline keeps the tighter spacing.
- A message that mentions you has an accent edge and a stronger tint, and mentions in a sentence stand out more.
- A reply shows its quote as a block with a bar in the quoted person's colour, their name and up to two lines.

### Fixed
- The Rail profile popup is laid out like Discord's: your name and picture, the status in its own card, then two quiet groups of rows. Presence and Name colour open submenus beside it and show your current choice, Switch account comes before Log out, and Log out is red.
- The account card at the bottom of the Rail lines its name and status up with the picture, and its hover highlight sits inside the card.
- In Rail, the search box is more compact and lines up with the chat list, and the account card at the bottom sits closer to the edge with less padding.

## v0.4.0-alpha.1

### Added
- From a message's menu, mark it unread on this device. Revisit it from the unread Inbox or the chat's marker bar, and clear the marker when you're done.
- Start a chat from People with a full Matrix ID or `@name` on your homeserver.
- In People, show contacts from other homeservers and bridged contacts independently. Each filter appears only when it has contacts to show or is already on.
- Appearance has an Accessibility group with optional increased contrast.
- In the desktop Rail profile popup, choose how this session advertises presence when it syncs. Passive keeps you connected and doesn't make you invisible.
- The Rail profile popup puts Log out above Switch account, adds icons and on-demand help for presence, and keeps the popup steady while you edit your display name. Clear your status with the × inside its field, or save it beside Clear after.

### Fixed
- Clicking the video picture now pauses or resumes playback immediately. Double-click still toggles fullscreen.
- Open People on desktop with Ctrl+Shift+P (⌘⇧P on Mac), or use the People icon next to Inbox in Rail from Chats or any community.
- In the default desktop Rail layout, Switch account is at the bottom of the account card's profile popup. Hover over it or activate it to see saved accounts, followed by Add account.
- Opening Settings no longer moves Inbox or the account card in Rail. Use the profile popup instead of Settings → Account when the account card is visible; layouts without it still have Settings → Account.
- Settings choices wrap to keep their labels readable in narrow panes. When there is no account menu, add another account from Settings → Account.
- In the default Rail layout, click your avatar, name, or status to start typing a status immediately. Your own timeline name or avatar and your entry in Members open the same popup when the sidebar is shown. Edit your name without hiding your status draft, clear your status without closing the popup, and find name colours and pronouns below the status editor. You can also change or enlarge your picture. The Settings gear stays separate.
- Quick reactions show when selecting them will remove your reaction. Unconfirmed reactions no longer reappear on restart, and the mock account shows who reacted on hover or keyboard focus.
- On phones, join an ongoing call from the room and return to it from the chat list. Call controls and the composer stay above the keyboard in both narrow and wide layouts.
- Live calls are temporarily unavailable on Android while the embedded call page's media permission handling is corrected.
- A failed call-status lookup no longer retries each time the room redraws.
- Deleted messages no longer linger in the pins list or banner.
- Opening the last account no longer shows a second sign-in choice while the account loads.
- A reply hidden in the thread panel no longer takes the Sent check off the last message in the main chat.
- Editing messages works in the mock account, using the message menu or Up in the empty composer.
- Linux message notifications include a profile, room, or community picture when available, and still show the message if the picture is too large, unreadable, or in WebP format.
- Arch packages use versioned icon filenames so cached icons from older releases do not fail checksum checks.
- On phones, invite people directly from the room's More menu.
- The invite dialog shows one Close button, and invite search no longer lets you select someone from a previous search while the new one loads.
- Opening the nickname and note editor and other desktop dialogs no longer animates the full-window dimming layer.
- The tray unread count updates as soon as you read a chat.
- A late read receipt no longer clears newer unread messages in a chat.
- Reading the main chat on another device no longer clears the unread count for thread replies when the server omits updated counts.
- The desktop space rail scrolls in short windows instead of squeezing its controls.
- Long drafts scroll inside the composer in short windows so recent messages stay visible.
- Message menus scroll when there is too little room to show every action.
- Restoring an old draft no longer tells other people you’re typing.

- One contact’s hidden presence no longer prevents other statuses from loading at startup.
- Startup no longer replaces a status set in another Matrix client before checking it.
- A slow status update no longer undoes a newer status change or clear.
- A delayed sync can no longer wipe a newly set status or its expiry.
- Join links accept newer Matrix room IDs without a server name, and joining from a space keeps its routing hints.
- Narrow desktop windows give the chat more room and open room details over it instead of squeezing it.
- Tenor share links sent on their own play inline when the preview can safely load the GIF. They animate only on screen and respect Animate GIFs; other Tenor links keep their website cards and available still thumbnails.
- Already-read messages no longer add to unread badges when a room or DM syncs.
- New mentions in encrypted chats still show a badge when the server can't see them.
- A new message can notify you when the chat is hidden behind the chat list,
  the full-screen media viewer, or another thread.
- A message you sent yourself no longer shows up as unread in an encrypted
  chat when you leave the chat right after sending it.

### Changed
- Report an issue from Settings → About to open the GitHub issue tracker.
- Open unread Inbox without leaving your chat on desktop (Ctrl+I or ⌘I), or use the Inbox tab in compact windows.
- Press Ctrl+P (⌘P on Mac) to show or hide the current chat’s pinned messages on desktop. Ctrl+F finds messages in the current chat; Ctrl+Shift+F searches all chats (use ⌘ on Mac).
- Rail layout puts your account and status below the room list and keeps Inbox beside Search. You can switch back to the classic account controls in Appearance.
- The Rail account bar is shorter. Click your name to edit your profile, or your avatar to see your Matrix ID, edit your status, and switch directly to a saved account.
- New custom statuses default to “Don’t clear.”
- Video attachments and standalone direct video links play in the conversation, with pause and seek controls where native playback is supported.
- Small video attachments without a thumbnail can show their first frame before you press Play. Direct video links still load only when you press Play.
- Click a playing video's picture to pause or resume it, double-click for fullscreen, or use the controls to change playback speed. Direct video links can also open in your browser.
- Appearance groups link previews, animation, and timeline events separately; the GIFs page now holds the choice to send GIFs as files.
- The latest pinned message appears above the chat. Select it to jump to the message.
- Pick a name colour visually or enter a hex code from anyone’s profile. It follows that person across chats and spaces on this device.

- See earlier versions of an edited message from its message menu.
- Create a room directly inside a community from its menu.
- Explore can search another homeserver’s public room directory and shows which server listed the results.
- Hover over a reaction to see who added it and when (DD.MM.YY, HH:MM), where the details are available.
- Copy pictures or file attachments to the clipboard from their message menus. Copying a file is available on desktop.
- Press Escape to jump to the latest message when reading older messages.
- Quick reactions show the emoji you use most often, with more recent ones first when tied.
- Reordering communities by drag now shows a line where it will land, on the
  edge of the community under the pointer, instead of outlining that
  community.
- Room lists show room pictures and use the same unread, mention, and mute
  markers as direct chats, while desktop community rows stay compact.
- Chats with unread messages stand out more in the lists: their last message
  is in full-strength text and the time takes the accent color.
- Coming back to the window puts the cursor in the open chat's message box, so
  pasting or typing works without a click.
- On phones, who has read your message (and the "sent" circle) now sits under
  the bubble, at its right edge, instead of beside it.
- A custom status no longer needs an emoji: the editor starts without one, and
  the emoji can be taken off again.
- Phones give a short tap of vibration when you pick a community up to move it,
  when a voice recording starts or you bin it, and when a message fails to send.
- The picture viewer opens out of the picture you pressed and closes back into
  it. On phones you can swipe between pictures. Double-tapping zooms smoothly,
  and a zoomed picture gives at its edges and carries on when you fling it.
- Fixed: a zoomed picture could not be panned all the way to its edges.
- More things answer when you press them: the phone's tab bar and room header,
  People, community rows and cards, Settings' pages and other lists.
- Menus and popovers now open from the button or point you pressed.
- With your system set to increase contrast, hairlines and quieter text are
  stronger.
- Pictures, videos and files you send now show how far their upload is: a ring
  on pictures, and a ring with a percentage on file cards.
- Read receipts are now on by default, also if you are updating: others can see
  what you have read, and you see who has read your messages. Turn them off in
  Settings → Privacy.

### Fixed
- Pressing Send no longer closes the keyboard on phones: you can type the next
  message at once.
- On macOS, notifications make a sound with the app in the background. It is
  now the Mac's notification sound, so Focus and the sound setting for
  slopement in System Settings apply.
- Your latest messages now show when they were read, not only after the other
  person writes back.
- With read receipts off, no reader pictures appear any more: your last message
  only shows that it was sent, until someone answers.

## v0.3.0-alpha.2

Fixes for syncing, editing, downloading and the window title.

### Changed
- On computers, a message is now edited where it is, with Save and Cancel under
  it (Enter saves, Escape cancels).

### Fixed
- Editing a message no longer overwrites the new message you were writing. On
  phones, where editing stays in the message field, your draft comes back
  afterwards.
- Download in the picture viewer now works. On phones, saving a file or picture
  (also room keys and logs) opens the system's file picker, instead of saying
  "Saved" and putting it where you could not reach it.
- The name at the top of the window is in its middle on Windows, Linux and
  macOS, not pushed aside by the window's buttons.
- New messages no longer stop arriving, or take minutes, after coming back to
  the app or changing networks: a connection that died is noticed within
  seconds, a failed reconnect is retried, and reconnecting fetches only what is
  new.

## v0.3.0-alpha.1

Mostly phones, plus a new icon.

### Added
- **Phones: a new Communities overview.** Every community is a card on one page,
  with its busiest rooms (last message, time, unread count) right under its
  name: tap a room to open it, or "All rooms" to see the rest in place. The ⋯
  on a card has Invite and the community's options. No more small "All
  communities" back.
- **Phones: a bigger + menu, with photos and the camera.** The + beside the
  message field opens a sheet of large buttons: Photos (the system's library
  picker, several at once, no permission needed), Camera, File and Poll. What you
  choose waits in the message box like any file.
- **Read receipts fill the check with who read it.** Your message shows a hollow
  check once sent; when someone reads it, the check turns into their picture (in
  groups, a few overlapping pictures and "+N"). Each person shows once, on your
  latest message they've seen. Someone who answered counts as having read, even
  with Read receipts off.
- **A new app icon** on every platform, with a Liquid Glass version for macOS
  that follows light and dark. The logo is also at the top of Settings → About.
- **Faster reconnecting.** Coming back to the app (unlocking your phone,
  switching to it, waking the computer) reconnects at once instead of after the
  offline bar's retries, and a dropped connection is retried after 1, 2, 4 and 8
  seconds rather than every 10.
- **Phones: swipe a message to reply.** Drag a message toward the middle of the
  screen (to the right for messages on the left, to the left for your own): an
  arrow comes out beside it and ticks when it is far enough; let go there to
  reply, or sooner to let it spring back.
- **Phones: flick a picture away to close it.** In the picture viewer, drag the
  picture up or down (or flick it): it follows your finger, the background
  clears, and it closes if you take it far enough or flick it.
- **Phones: holding a message opens its options over the blurred chat,** as in
  Signal: the message stays sharp where it was and a card of options (Reply, Copy
  text, Pin, Forward, Delete…) extends down from it, on its side; it moves up with
  the message if it would not fit above the keyboard. The message sinks slightly
  under your finger as you hold it, with the system's tap of feedback.
- **Phones: counts on the tab bar.** Chats and Communities each show a solid
  count of what is waiting there (the accent color when it includes a mention), so
  you can see from any tab that something came in elsewhere. Muted rooms are left
  out.
- **Phones: a small arrow to jump to the latest message** appears at the bottom
  right of a chat when you scroll away from the newest messages, with a count of
  the messages that arrived meanwhile.
- **Notification sound** on every desktop: a soft two-note chime of the app's own
  (Settings → Notifications → Sound), at most once every 1.5 seconds, and it
  plays even when the banners are off. The system's own sound is no longer used.
- **Unread count on the icons:** a red dot with the number on the tray icon, and
  the count on the Dock or launcher icon. Muted rooms are not counted.
- **Settings → Advanced → Window → When the window is closed:** Quit (as
  before) or Keep in tray, which hides the window and keeps slopement running so
  messages and notifications still arrive. Quit from the tray menu or ⌘Q still
  ends it.
- **↑ in an empty message box edits your last message** (on a computer).
- **Voice messages (recording):** a microphone button in the message box on
  Macs and iPhones/Android phones (Linux and Windows have none yet). Press it,
  speak, and send; the bar shows the time and the level, and the bin throws it
  away. It goes out as a normal voice message with a waveform, which Element and
  other apps show as one. The microphone is only on while the bar is up, and is
  switched off if you leave the chat. Only tried with a fake microphone so far.
- **Send files to slopement from other apps:** "Open with slopement" on common
  pictures, videos, audio, PDFs, text and zip files (or drop one on the Dock
  icon) asks "Send to…" with your chats; on Android, slopement is in the share
  sheet for words, pictures and files. Nothing is sent until you pick a chat.
  Windows and Linux now run one copy of the app, so a file opened while it runs
  goes to that window. The Android share sheet is not tried on a device yet, and
  iPhone has none (see known gaps).
- **Private names for rooms and chats:** "Private name…" in a room's menu (and
  the phone's room sheet) gives it a name only you see, on all your devices. It
  is stored with your account, so your homeserver can read it.
- **Maps for shared places** (Settings → Privacy → Maps, off by default): a
  place someone shares is drawn as a small map with a pin. The map's pictures
  come from OpenStreetMap's servers, which see your IP address and the area;
  nothing is fetched while it is off.

### Changed
- A message that is still sending while there is no connection is drawn in red,
  like one that failed, and turns normal once it is delivered.
- **AAC (.m4a) audio no longer plays in the app.** Voice messages are Ogg Opus
  (what Element sends) and still play; an AAC attachment now shows as a file you
  can save. (Apple Lossless .m4a still plays.)
- **Phones: the favorite star for GIFs moved to the picture viewer's top bar.** It
  no longer sits over every GIF in the chat; open a GIF and press the star beside
  Download. (On a computer it still shows when you point at a GIF.)
- **Phones: chats with one person no longer repeat their picture and name** over
  their messages: the header already says who it is.
- **Phones: "is typing" sits under the last message** instead of over it, and
  shows in group rooms too.
- **Phones: one layout.** Phones always show the Chats / Communities / People /
  Settings tabs; the Layout setting is now only on computers.
- **Phones: the GIF picker opens without the keyboard,** so there is room to
  browse; tap the search to type. The "Powered by KLIPY" line moved below the
  results instead of taking its own row. (On a computer the search still takes
  your typing at once.)

### Fixed
- **Phones: the picture viewer's top bar no longer stays over the chat** after
  flicking a picture away.
- **Phones: swiping back from a chat no longer jumps.** On iPhone, letting go of
  the edge swipe made the chat snap back to fill the screen and then slide out
  again; it now carries on from where your finger left it. Going back by a button
  or swipe takes a fixed 0.3 s and ends exactly there, and the slide in no longer
  keeps the screen busy for a second after it looks finished.
- **Phones: holding a message no longer selects a word.** The text in message
  bubbles is not selectable on a touch screen any more (it showed the system's
  Copy / Select All bar instead of the message's options); use "Copy text" in the
  message's options.
- **Phones: a flick that catches a flinging list now scrolls on.** Touching a
  list that was still gliding used to stop it and then ignore the finger until you
  lifted it; now it stops, and follows the finger as soon as it moves. (From a
  newer mygo, not yet released: pinned to its fix.)
- **Phones: going back feels native.** On iPhone, swipe from the left edge to
  leave a chat: it follows your finger, with the list moving beneath it. On
  Android, the back button and the back gesture leave the chat (and from the list
  they leave the app). Opening a chat uses a soft spring, like the system's, that
  you can catch and turn around mid-way.
- **Phones:** the picture viewer's buttons no longer sit under the status bar.
- **Phones: scrolling up through history no longer stops dead.** Older messages
  are now asked for while the top is still a few screens away, not six messages.
- **Phones: the keyboard no longer stays up** after leaving a chat.
- **Phones:** no "GIF folders" in Settings or the GIF picker (an app on a phone
  can't read your folders).
- **Phones: finger-sized controls.** Buttons, text fields, chips and the clear
  button in search were drawn at desktop size on iPhone and Android; they are
  now 44 DIPs tall (chips 34), as the phone layout intended.
- **Phones: the strip under the tab bar and the home indicator** is now the same
  color as the bar (and as a room's wallpaper inside a room), not a separate band.
- **Phones: opening a room slides it in from the right** and Back slides it out;
  sheets no longer bounce as they open.
- **Sign-in:** the username and password fields tell iOS what they are (saved
  passwords are offered, no auto-capitalizing); the server field takes a URL
  keyboard. The message box asks for predictions instead of the Passwords key.
- **People on a phone:** "Add person" no longer runs off the screen; the
  "other servers and bridges" switch sits on its own line.
- **Phones:** the Settings page bar (and the chat filters, the search filters and
  wide code blocks) now scroll sideways with a finger. Bottom sheets and dialogs
  stay clear of the system bars (Android's back/home buttons, the iOS home
  indicator), and the pins and thread sheets fit short screens.
- **A file too large for your server** is now turned away when you drop, pick or
  paste it, with the server's own limit in the message ("big.zip (60 MB) is over
  your server's limit of 25 MB"), instead of uploading and then failing. The
  app asks the server for its limit after sign-in; a server (or proxy) that
  refuses with a bare "413" now also reads as "too large for the server".
- **A new device on every restart or switch between builds.** A development
  build and the installed app shared one saved login but kept its token in
  different places, so each found the other's device without a token, signed in
  again and overwrote the record: one more device in your session list each
  time. A development build now keeps its own folder (`slopement-dev`, signing
  in once there). Sessions already made stay on your account until you sign them
  out (Settings → Security → sessions, or your server's account page).
- The red "No internet connection" bar now shows within seconds of the network
  being switched off, and goes within seconds of it coming back. It waits for
  the system to say the network changed (macOS and Linux; no polling), so it
  costs nothing while the connection is steady. Elsewhere the bar still comes
  when a sync fails.
- The release notes in the update dialog now scroll.
- "Waiting for this message. It will appear when the keys arrive." tiles that
  were really a call's own signalling (call reactions, ring notices) no longer
  show up in the chat, and the call's "started a call" line is no longer
  missed when it was read from the saved cache.

## v0.2.0-alpha.1

The big one is calls, as an early prototype.

### Added
- **Calls (early prototype).** The call button starts an Element Call
  (MatrixRTC) call in the room, using the call service your homeserver
  advertises; it needs a server with MatrixRTC (LiveKit) set up. The call is
  Element Call's own page: its buttons mute, turn the camera on, share the
  screen and hang up. Drag the thin grip under the page to make it bigger or
  smaller. In another chat, a bar at the top brings you back to the call, or
  leaves it. Very rough: only tried between two people on a Mac.
- Before your first call the app says the call page loads from Element's server
  (call.element.io) and what it learns; Settings → Calls takes your agreement
  back, and sets whether you join with the microphone off, the camera on, or ask
  first.
- In the chat: "started a call" and "The call ended", with the time and how long
  the call lasted. A desktop notification when somebody calls you. A room shows
  "Call in progress · N in call" with Join while a call goes on, and
  Room → ⋯ → "Clear my call from this room" removes a call you left badly.
- **Settings → About:** the version, updates (the startup check and "Check for
  updates now", moved here from Privacy and Advanced), what else the app uses,
  and the open source software it is built from, each with its full license.
  Releases carry the same list as THIRD_PARTY_NOTICES.md.
- **Settings → Advanced → Window → Minimize to tray** (off by default).
  Minimizing hides the window in a tray icon; a click on the icon, or on a
  notification, brings it back. On Linux it needs libayatana-appindicator3; the
  setting turns itself off, with a note, where the tray cannot be made.
- **Settings → Appearance → Status on my picture:** in the Rail layout, your
  status as a small cloud on your picture, with its emoji and words, always; a
  click edits it.
- **Settings → GIFs → Favorite GIFs:** import from Discord, remove the
  unavailable ones, reset all favorites. Favorites from Discord are copied to
  your device while their links still work (they expire after a day), and
  importing again no longer makes duplicates.
- A red bar across the top says "No internet connection" while the connection is
  down. A message that does not send says "Not sent" and why, in words, with a
  "Try again" button for text, files and stickers.
- A chat with yourself, "Notes to self", has a name and works.

### Fixed
- The "sent" check mark showed on a message that had not been delivered; it
  now only goes on one the server has.
- Linux: when no keychain (Secret Service) is running, signing in now starts one
  instead of failing: D-Bus is asked to launch it, then KDE Wallet (ksecretd,
  kwalletd6 or kwalletd5) or GNOME Keyring. If it still cannot, the error says
  what to turn on. Not tried on a real desktop yet.
- Discord GIF favorites showing "unavailable" the day after importing them.
- Older messages would not load in a chat that had call lines at its top.
- A call that stayed in the chat as "waiting for this message".
- Calls: the buttons at the bottom of the call page could be dead (a part of the
  chat list was laid over them). A fix is in; it needs confirming on a real call.

### Known rough edges
- Group calls, screen sharing, Linux, Windows and phones are untested for calls.
- Calls need your homeserver's call service; without one the call area says why.

## v0.1.0-alpha.5

### Added
- Settings → Appearance → "Jump to last chat on tab switch" (off by default):
  switching between Chats and a community reopens the chat you had there.
  Otherwise the pane says "Select a chat".
- Your status shows under your name in the Tabs and One inbox layouts, and one
  click edits it.
- The reaction bar on a message offers the emoji you used most recently.

### Fixed
- The Members panel listed everyone you had ever seen, in a shifting order;
  it now shows the room's members, sorted by name.
- The chat box takes the keyboard when you come back to a chat.
