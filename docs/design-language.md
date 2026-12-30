# slopement design language

Minimal, quiet, content first. Neutral grays carry the interface; one light
purple accent marks what matters. The tokens live in `kit/tokens.go`. Every
screen uses them, and `kit/contrast_test.go` keeps every text pair at WCAG AA.

## Chats at launch

Open the existing Chats list without selecting a conversation. Keep the unread
badges and Inbox reachable, as in [Slack’s iOS home](https://mobbin.com/explore/screens/8e65f9c9-5b08-4303-8a56-ef403676143e).
On phones, keep **Mark as read** in the existing More sheet, separate from
opening a conversation, like [Remote’s explicit menu action](https://mobbin.com/explore/screens/a91d8a15-9cc0-426a-91f7-328c0bfac635).

## Keyboard shortcuts

Desktop **Help → Keyboard Shortcuts** uses a short, read-only list: labels on
the left, keycaps on the right, like [Zendesk's shortcut modal](https://mobbin.com/explore/screens/cb691720-0b6c-4f3e-96f6-f5d57e87024a)
and [Front's reference panel](https://mobbin.com/explore/screens/6b6a701f-8589-415c-9c52-c91d4feade1c).
[Discord's hotkeys](https://support.discord.com/hc/en-us/articles/225977308--Windows-Discord-Hotkeys)
give unread chats their own navigation and the reference its own key;
[Element's Keyboard settings](https://docs.element.io/latest/element-support/element-webdesktop-client-settings/keyboard-settings/)
organize the reference by app area. Slopement lists app shortcuts and separates
fixed editing, window and navigation shortcuts.

Hold **Ctrl+Cmd** on macOS, **Ctrl+Super+Shift** on Linux, or
**Ctrl+Win+Shift** on Windows. With that modifier, **H/L** move back/forward
through the visible chat panes without selecting a room, **J/K** visit the
next/previous unread chat, and **G** opens the shortcut reference. Unmodified
letters just type. Use Tab inside a pane and Page Up/Down to read the timeline.
Unread navigation wraps through account-wide recent rooms, skipping muted live
counts but still visiting saved unread markers, like the Inbox.

**Settings → Keyboard shortcuts** uses the action/key layout of
[Amie’s shortcut settings](https://mobbin.com/explore/screens/1d734bf0-df77-4e57-a6db-c2966cb8bda9).
Change captures one simultaneous chord. Use default restores an individual
action and Reset restores all. The five workflow commands and seven existing
actions share the same registry: Quick Switcher, Unread Inbox, People, Search
all chats, Find in this chat, Pinned messages and Settings. Existing primary
bindings stay the defaults; the Inbox alternate (Cmd/Ctrl+Shift+O) and File →
New Message (Cmd/Ctrl+N, opens People) remain available after rebinding.

Custom bindings use the workflow modifier and a restricted set of letters to
leave native and editor chords alone. They live in the account’s local UI
settings, not on the homeserver. The app cannot inspect user-defined desktop
or OS bindings. The native menu still runs its clicked actions, but displays
app-managed shortcut hints without registering duplicate accelerators.

The dedicated modifier avoids Ctrl+H and Ctrl+K (macOS text editing),
Cmd or Option+Cmd+H (Hide/Hide Others), Cmd/Ctrl+Shift+J (Join Room), and
Cmd/Ctrl+Shift+L (MyGo task-list formatting). Shift is required on Windows
because Win+Ctrl+L is Live Captions. Plain Option combinations can type symbols
on macOS; Ctrl+Alt can alias AltGr on Windows. See the
[macOS](https://support.apple.com/en-us/102650#text) and
[Windows](https://support.microsoft.com/en-us/accessibility/windows/keyboard-shortcuts-in-windows)
shortcut references.

## Color

| Token | Light | Dark | Use |
|---|---|---|---|
| Bg | `#FCFCFD` | `#121116` | timeline, main content |
| BgSubtle | `#F5F5F8` | `#18171D` | rail, room list, sidebars |
| BgInset | `#F1F0F5` | `#1E1D24` | fields, composer, quotes |
| Raised | `#FFFFFF` | `#1F1E25` | menus, popovers, sheets, dialogs |
| Border | `#E8E7EE` | `#2A2931` | hairlines |
| Text / Muted / Faint | `#18171D` / `#686676` / `#8E8C9B` | `#ECEBF1` / `#9D9BA9` / `#6B6977` | |
| **Accent** | `#835FCE` | `#BEA8F9` | primary action, mentions, focus |
| AccentSubtle | `#F1EDFF` | `#28223A` | selected row, mention tint |
| AccentStrong | `#6E47B7` | `#C4AFFD` | purple text on surfaces |
| Danger / Warning / Success | `#C92F33` / `#B77610` / `#258651` | `#ED756E` / `#E4AC59` / `#66C189` | |

The accent is OKLCH hue 296 (lavender). On light it sits at L 0.575 so white
text on it passes AA. On dark it is a pale lavender at L 0.78 with dark text.

**Username colours:** 8 hues (red, orange, olive, green, teal, blue, purple,
pink) at one OKLCH lightness per theme (0.52 light, 0.78 dark). Every hue
passes AA on every surface. Users may pick their own colour; others can be
overridden locally (`kit.UserColors`).

## Type

The system UI font (SF on Apple, Segoe on Windows, Cantarell/Inter on Linux),
so there is no embedded font to load. Weights are 400 / 500 / 600 only.

Display 28 · Heading 22 · Title 18 · Label 15 · Body 14 (16 on touch) ·
Small 13 · Caption 11. Body line-height 1.45. Times and counts use tabular
figures.

## Space, shape, elevation

- 4 DIP grid: 2 4 6 8 12 16 20 24 32.
- Radius: 6 controls · 10 cards, menus, popovers · 14 sheets, dialogs · full
  for avatars, chips, badges. Spaces are rounded squares (28% radius).
- Hairline borders. Only floating layers (menus, popovers, dialogs, sheets,
  the switcher) cast a shadow, one soft layer plus a 1px contact shadow.
- Rail 64, room list 280, room row 52 (64 touch), touch targets ≥ 44.
- Below 720 DIP wide the phone layout is used.

## Components (kit)

Button (primary / secondary / ghost / danger), IconButton, RoundButton ·
TextField, SearchField, SearchButton, Kbd · Chip, TokenChip, Tabs · Avatar
(image / initials, presence, trust shield), AvatarEditor · Count, Dot, Pill
· RoomRow, RailItem, SectionHeader · Message, ReactionPill, DateSeparator,
SystemEvent, TypingLine · Composer · Picker (Emoji / GIFs / Stickers / Clips
/ Memes, via KLIPY) · RoomMenu + MuteList · Sheet, Dialog, Adaptive ·
Switcher (⌘K) · VerifyStart, VerifyEmoji, SASGrid · CallBar, CallBanner ·
SwatchPicker.

Gotcha: `ui.Element.Selected(true)` paints the accent fill itself. Kit
components use `AccessSelected` for the a11y state and draw selection
themselves (AccentSubtle).

## Motion

Following Emil Kowalski's rules (`kit/motion.go`):

- Animate only to explain a change. **Never** animate keyboard-driven,
  frequent UI: the ⌘K switcher, switching rooms, arrowing through lists.
- Enter ease-out (`cubic-bezier(.23,1,.32,1)`), exit faster: menus 150 ms
  in / 100 ms out, from 0.97 scale and 4 DIPs toward the trigger. Dialogs
  stay centered.
- Buttons press to 0.97. Rows change color (120 ms) instead (`kit.RowFill`;
  `kit.PressFill` for what has no hover look, as tabs and toolbar titles).
  Anything pressable must answer the press: a finger has no hover.
- Popovers and menus scale from their trigger (`AttachedOrigin`).
- Under the system's higher contrast, hairlines and muted text move toward
  the text color (`kit/highcontrast.go`).
- Sheets move like iOS's Control Center, always on interruptible springs:
  - Fly in: 300 ms, bounce 0.22. Snap back after a drag: 340 ms, bounce
    0.28. Shut: 240 ms, no bounce (exits are faster).
  - The whole sheet drags, 1:1 under the finger. Past the open position it
    rubber-bands (UIScrollView's curve, c = 0.55), never a wall.
  - A sheet caught mid-flight stays under the finger from where it was.
    Closing mid-open, or reopening mid-close, reverses with its velocity.
  - On release, it projects where it would come to rest (position + 0.3 s
    of velocity). Past half its height it closes, however slowly it was
    dragged. Otherwise it springs back, carrying the fling's velocity. A
    flick down closes from anywhere; one up keeps it open.
- Revealing a spoiler (text or media) scatters it as fine dust: grains in
  the veil's colour drift up and out and fade over 700 ms (`kit/dust.go`).
  Skipped under Reduce Motion; it's a rare, playful moment, so it's allowed.
- Thought bubbles open with a short spring (280 ms, bounce 0.12), growing
  from their trail.
- Live messages rise 8 DIPs (180 ms). History and first loads never animate.
- The space-rail indicator grows from an unread pip (8) to a selected bar (24).
- Reduce Motion: mygo drops movement and keeps fades.
- Haptics are rare, and fire on the frame of what causes them: swipe-to-reply
  arming, a long press (mygo's), a community picked up to reorder, a voice
  recording starting or binned, a send failing in the open room
  (`app/haptics.go`). Don't add more without a reason a finger gains from.

## Phone chat (bubbles)

On phones, the conversation is bubbles on a soft wallpaper, like KakaoTalk,
LINE and Signal, with our purple supplying the personality:

| Token | Light | Dark |
|---|---|---|
| Wallpaper | lavender L .955 | L .16 |
| BubbleIn | white | L .245 |
| BubbleOut | light purple L .86 (dark text) | purple L .40 (light text) |

- The first bubble of a run has a 4 DIP "tail" corner toward its sender;
  the others are 18. Gaps are 2 DIPs inside a run and 12 between runs.
- The avatar and name sit over an incoming run. Time and **Read** sit
  *beside* the bubble, at its foot, on the run's last message only.
- Reactions overlap the bubble's bottom edge, ringed in the wallpaper's
  colour.
- Stickers are shown without a bubble. Albums fill the bubble edge to edge.
- Live messages pop in with a small spring from the sender's side (320 ms,
  bounce 0.18). History never animates.
- Composer: `+`, then a white pill holding the text and the smiley, then a
  mic that turns into a purple send button as you type (a scale and
  rotate swap).
- Desktop keeps the flat, dense timeline.

### Mark unread from a message

- Right-click a message or open its `⋯` menu on desktop; touch and hold it on
  phones. **Mark unread from here** is for confirmed messages in the main
  timeline, not thread replies, unsent messages, or system rows. Use the
  existing menu, as in [Discord Web's chat](https://mobbin.com/explore/screens/5bc6b300-676b-401a-94a4-8039869c960e)
  and [WhatsApp iOS's message options](https://mobbin.com/explore/screens/d19baa2a-0982-49e5-954c-6af255a90de5).
- A quiet divider goes immediately before the message. The unread Inbox
  shows a separate marker entry, even for muted chats. It jumps to the
  divider without marking newer messages read; the ordinary live-unread entry
  keeps its preview and opens the chat normally. Jump to latest resumes normal
  read tracking. Leaving the chat cancels any unfinished marker seek. The chat
  also has **Jump to unread marker** and **Clear unread marker** controls.
  If the message is no longer loaded, a jump looks in older history. If it
  can't be found, no substitute divider is shown; the marker can still be cleared.
- One marker per chat, saved per account on this device only. The old marker
  stays in place until a set or clear is saved. If the save fails, retry the
  action; an unacknowledged change may be lost if the process is killed. Marking a
  different message replaces it. Only **Clear unread marker** dismisses it;
  opening the chat, scrolling to the end, and Matrix room read actions don't.
  It does not change receipts, server unread counts, or notification rules.
  Use a dot, not a made-up message count, when only a local marker is waiting.

## Platform integration

The window chrome and the menu bar are the platform's own, and the content
is ours (`platform/`, `kit/native.go`). Right-click and ⋯ menus are the
kit's drawn ones on every platform (decided 2026-11-21: native context
menus clashed with the look; `kit.NativeMenus` stays false):

| | macOS | Windows 11 | Linux | Phones |
|---|---|---|---|---|
| Title bar | hidden; traffic lights over the sidebar | hidden; native caption buttons over our toolbar | hidden; GTK buttons styled like libadwaita (round, flat) | system bars |
| Sidebar | system sidebar material (vibrancy) | Mica | our BgSubtle | — |
| Menu bar | the real one: App (About, Settings… ⌘,, Services, Hide, Quit), File, Edit (roles), View (⌘K, Appearance, zoom, full screen), Room (Mute ▸, Favourite ⌘D, Leave…), Window, Help | hidden until Alt / F10 (Settings and Quit under File) | hidden until Alt / F10 | — |
| Context and ⋯ menus | the kit's drawn menus | the kit's drawn menus | the kit's drawn menus | the kit's drawn menus and sheets |
| File dialogs | native | native | native (portal) | native |

- The content area always keeps the kit's opaque `Bg`, accent, type,
  bubbles, cards and motion: that's what keeps it recognisably ours.
- The material shows only while the theme follows the system (it tracks
  the system's appearance). A forced Light or Dark gets an opaque sidebar.
- Toolbars and empty sidebar space drag the window, and double-clicking
  them zooms it, as native title bars do.
- Shortcuts use ⌘ on macOS and Ctrl elsewhere (`ui.Cmd`), and the menus
  show them.
- The system UI font: SF, Segoe UI Variable, or the desktop's font.
- Phones (shell step): `mygo.NewTabs` for the system tab bar, and a router
  with `SystemStack` for native push/pop and the edge swipe.

## Dialogs & confirmations

- `kit.Dialog`: 400 wide, padding 20, gap 20. A 16 px semibold title that
  takes the width. A 28 px close button hugging the top-right corner
  (12 px in), outside the content's padding.
- `kit.Confirm` (after Relume, Grok and Cloudflare on desktop, and Bluesky
  and Revolut on phones, via Mobbin):
  - Desktop: 380 wide; title and body 6 px apart; Cancel, then the action,
    at the bottom right. Enter takes Cancel when the action is destructive.
  - Phones: a bottom sheet with full-width buttons, 48 tall, stacked: the
    action on top and Cancel below, with no ×.
  - Escape, the scrim and the × all count as Cancel.

## Formatting & media

- Links are **coloured, not underlined**; they underline on hover
  (`ui.Link`'s default). AccentStrong on surfaces; in outgoing bubbles
  `LinkOnBubble` (a deeper purple on light, a pale lavender on dark), at AA
  against the bubble, so they stand apart from its text.
- Spoilers are a muted veil until clicked. Code uses an inset monospace
  chip; blocks get a card with the language and a Copy button. Quotes have
  a 3 DIP bar. Inside an outgoing bubble, links, code and quotes are
  recoloured to read on purple.
- Single chat images keep their aspect ratio as the chat narrows. The photo
  and the labeled **Open image** row beneath it are one viewer button.
  Keep the action off the photo so it is readable even on a panorama.
  Videos get a play disc and a duration pill; GIFs get a small "GIF" pill.
  Spoiler media is blurred
  (sigma 12) until clicked. Uploads show a progress ring.
- A message that is **only** a link to a GIF, image or video (KLIPY, Tenor,
  Giphy, Imgur, a direct file) shows as that media alone; the link text is
  hidden (`embeds.SoleMedia`). With other words around it, it stays a link.
- GIFs show at their **own size and shape**, never cropped or enlarged,
  shrunk only to fit the timeline's width. On hover a star at their
  top-right corner adds them to the picker's favorite GIFs (filled in the
  Warning yellow once starred, as in the picker).
- The media viewer closes on Escape, its ✕, or a click anywhere around the
  picture. It grows out of the tile pressed and goes back into it (a 300 ms
  spring, no bounce; `kit/viewermotion.go`). A picture reached by swiping or
  the arrow keys, or a viewer not opened from a tile, fades instead.
  - On touch, a swipe moves between pictures 1:1, past halfway counting the
    throw; the first and last resist.
  - Zoom by double-click or the buttons springs; pinch, wheel and keys act at
    once. A zoomed pan rubber-bands at its edges and carries a fling.
- Window glass (Settings → Appearance): **Tinted** (default) lays the
  sidebar colour at 78% (dark) / 66% (light) over the system material, so
  contrast stays steady over any wallpaper; **Clear** shows the material as
  it is; **Off** is opaque.
- Link and video cards: **no coloured marks**, neither a side bar nor a
  brand rule. The site name over the title says where a card is from
  (option B, chosen 2026-11-21). The card's radius is 8 and its picture's 6,
  tighter than chat media, so a card reads as a quoted document. Then the
  title as a link and the description; the thumbnail sits at the side, or
  below the words when it's large.

## Navigation layouts

- Words: **Chats**, **Communities**, **rooms**. People are never listed
  inside a community.
- The Rail's first item is a Chats bubble (purple when selected) with the
  mention count. Below a divider come the communities, then the dashed `+`.
  A community's list starts with its header card.
- Tabs: the kit's sliding Tabs switch at the top of the list (desktop), or
  the system tab bar (phone). Communities on phones are cards showing their
  first two rooms and "See all N rooms".
- One inbox: filter chips on top; a community is a row with a chevron that
  unfolds its rooms, indented to the text column (collapse transition).
- The unread Inbox is a destination, not a layout. Put it beside Search in
  desktop layouts and in the phone tab bar.
  List unread conversations once, with the current community and direct
  chats first when a community is selected. Muted rooms stay out. Opening
  Inbox doesn't mark anything read. On desktop Rail, place the labelled
  People button alongside Inbox in both Chats and community lists. People
  remains an account-wide view, not a community member list. When the list
  is hidden, File → New Message still opens People.
- A community's **More to join** mirrors its space tree in the space's
  curated order (each child's `order` field, then when it was listed, then
  ID — MSC1772, the rule the joined tree follows): channels as rows with a
  Join, and each sub-space a quiet caption title over its own offers. The
  titles are only labels — a sub-space is joined from elsewhere (the join
  dialog), never from a button on its label. Element's "Rooms & spaces"
  explorer is the behaviour reference.
- The Settings picker: a card per layout with a box diagram of it; the
  platform's default carries a "Default" pill; the chosen card is ringed in
  the accent.

## Polls, status, profile

- Poll card: a Raised card with a hairline. Answers are inset rows (40 tall)
  with a radio (one choice) or check box (several). Results are a bar
  behind each row that grows in over 320 ms ease-out: the leader in the
  accent at 22%, the others in text colour at 6%. Your vote gets a purple
  hairline. The footer shows the counts, with tabular digits. "N votes" is
  a quiet link once results show: muted at rest, the text colour (120 ms)
  and underlined on hover; it opens who voted (a 300 DIP popover or a
  sheet): answer and count, then 20 DIP avatars with names in their
  colours.
- Menu items carry 16 DIP Lucide icons in the menu's text colour (template
  icons via `kit.MenuIcon`): the composer's + has a paperclip for Upload a
  file and a bar chart for Create poll.
- Status: always one quiet line, "emoji text · until 17:00", in muted text.
  Chats show it in every layout, so People is an optional extra: a 20 DIP
  thought bubble with the emoji at the avatar's top-right corner. Hovering
  **the bubble itself** opens it to the right, over the row, to the whole
  status; the preview line always stays the last message. Only the cloud's
  width moves (ease-out, 200 ms open, 120 ms close, no overshoot): the emoji
  stays put in a fixed slot and the text, always laid out, is clipped and
  faded, so nothing inside shifts or goes back and forth.
  A DM header shows it under the name. In the profile card, a soft inset
  bubble.
- **When a status clears is private.** "· until 17:00" shows only on your
  own status (the editor and your own line); everyone else sees just the
  emoji and text.
- Rail: the account card is fixed below Chats or the community list, which
  scrolls above it. Avatar, name, and status form one focusable button for the
  anchored profile popup; the Settings gear is separate. The popup focuses the
  custom status on open. Clearing it resets and refocuses the status field
  without closing the popup; the smiley opens the existing emoji picker. The
  display-name field replaces only the name, leaving the rest of the popup
  in place. A picture can be changed or enlarged without leaving the popup.
  Pronouns, name colours, and any applicable trust warning appear below the
  status editor without a disclosure. The whole popup scrolls in short windows.
  Switch account is the last row, after all profile details. Hover, click,
  or keyboard activation opens a submenu beside that row, with Add account
  immediately after the saved accounts when adding is available. Account-list
  references: [Databricks on web](https://mobbin.com/explore/flows/25088d59-44dc-4680-987f-94edf4c2000f)
  and [Instagram on iOS](https://mobbin.com/explore/mobile/flows/switching-account).
  Your timeline name or picture and your row in Members open the same popup
  when its footer is present. Docked Members stays open; a modal Members
  dialog closes so it does not block the editor.
  When the sidebar is hidden or classic controls are enabled, the spaces rail
  holds the account controls.
- People on desktop: a grid of 168 DIP tiles (avatar 64, name, Online /
  Away / last seen). A status floats over the avatar as a comic thought
  bubble (a Raised pill and a trail of three shrinking dots): the emoji at
  rest, opening to the right, over the neighbours, to the whole status on
  hover. Message appears at the tile's corner on hover. Phones keep the list.
- Status dialogs and sheets: the preview is one fixed line inside the editor (nothing
  shifts as you type); the emoji button opens the full emoji picker
  (search, categories), no suggested presets.
- Names and avatars in the timeline (and above incoming bubbles) are links
  to the person's card: pointer cursor, underline on hover, the card in a
  popover under the name. Clicking a person in People opens the card as a
  dialog (a sheet on phones).
- Favourites: starred chats lead the Chats list under a small ☆ Favourites
  header in every layout (Rail, Tabs, One inbox); star and unstar from the
  chat's right-click menu.
- GIF picker → Favorites: "Import from Discord" reads a JSON from
  [discord-gif-exporter](https://github.com/darius-it/discord-gif-exporter)
  (Tenor/Giphy MP4s become their GIFs), newest first, skipping duplicates.
- Rail +: a dashed 44 tile under the spaces, filling in with the accent on
  hover.

## References (Mobbin)

- Photos in chat: [GroupMe iOS sent photo](https://mobbin.com/explore/screens/2c54a684-321e-40a4-87d4-b49cc8981a20) for keeping text below the picture, and [Slack web attachments](https://mobbin.com/explore/screens/d2bc9282-7d92-4313-bd6a-a4861fce94d4) for keeping file controls with the attachment. Slopement shows an explicit viewer action without painting over the image.
- Reply media: [Dot iOS](https://mobbin.com/explore/screens/9ccefc4e-6c21-4bdd-a175-860ee64e1ebc) for a small thumbnail alongside a draft, and [Discord web](https://mobbin.com/explore/screens/3a5090ee-7d97-4b34-98aa-f14ed533b35b) for media in the conversation. Keep replies compact: one still beside the quoted sender and caption, not a second player or a separate click target.
- Issue reporting: [Notion web support](https://mobbin.com/explore/screens/f6acddfc-612a-4cb7-8f27-b06a170c45d3) keeps help separate from everyday actions; [Clubhouse iOS issue reporting](https://mobbin.com/explore/screens/69898deb-a370-427c-90f6-1d2be7ef7ab1) names the action directly. Slopement puts the action in About and leaves the reporting form to GitHub.
- Calls on phones: [Messenger iOS return banner](https://mobbin.com/explore/screens/41a50ec8-18df-4415-b571-3402c5d138b9), [Discord iOS controls](https://mobbin.com/explore/screens/06e4243f-897d-4faf-b537-3a8db64a2821), and [Discord Web video call](https://mobbin.com/explore/screens/886cc986-2ba3-4b71-8ef6-f22fbfe51b69). Keep Return and Leave available while browsing, and let the call panel shrink when the phone has less vertical space.
- Unread Inbox: [Slack iOS](https://mobbin.com/explore/screens/8e65f9c9-5b08-4303-8a56-ef403676143e) and [Workable web](https://mobbin.com/explore/screens/f0a8ba1b-62a5-4192-8c7f-c6eec66f9f07) for a dedicated unread list. On desktop, open it over the current chat like the Quick Switcher ([Devin web](https://mobbin.com/screens/e37a4e69-9a61-4f36-803d-edbd89c1229d)); compact windows keep the Inbox tab.
- Rail People: keep the account-wide action separate from community content, following the global vs. server navigation split in [Discord web](https://mobbin.com/explore/screens/3fc51709-dead-44fe-a8de-c07be78979df) and its [Friends list](https://mobbin.com/explore/screens/50e84584-4ae4-4fc6-830f-095573e18778). Use the same icon button size as Inbox, with a People label for assistive technology and the shortcut in the tooltip. [Slack iOS Browse People](https://mobbin.com/explore/flows/a0bb32d4-3ac9-4481-b409-a537fb3e73c1) is a reference for a separate People destination; Slopement keeps its existing compact tabs.
- Latest pin: [GroupMe iOS](https://mobbin.com/explore/screens/98606630-a2eb-41d5-9c93-795a9d37f81f), [Fanatics Live iOS](https://mobbin.com/explore/screens/5b18817c-a54a-4e32-a878-da4804211708), and [Slack web](https://mobbin.com/explore/screens/00e5234f-cdca-4ab6-8502-1c462ce84f38). A single quiet, clickable row above chat, as in [Element Web](https://github.com/element-hq/element-web/commit/d16ab09866dae02538903ec63b457ef92ad1fec5); the Pins panel still lists them all.
- Rail account footer: [Discord web navigation](https://mobbin.com/explore/screens/3fc51709-dead-44fe-a8de-c07be78979df) for the identity beside a separate gear, [Discord iOS profile sheet](https://mobbin.com/explore/screens/9abe1823-cb6c-4ef6-9cc4-d2562990001d) for the profile surface, and [Slack iOS status flow](https://mobbin.com/explore/flows/b1a9388e-6b5f-4e1a-822d-5206472b885e). For the inline editor, [Discord iOS avatar and status](https://mobbin.com/explore/screens/d250e580-f19d-45c9-8a06-9d7cbe10fb35) informed the grouping, and [Slack web editable profile](https://mobbin.com/explore/screens/7b7e7741-5c4e-4c52-8cb9-f6da9f37c085) informed making the identity itself editable.
- Shared room rows: [Discord web channel density](https://mobbin.com/explore/screens/f047957a-888f-4cf5-b996-bba8751f5467), [Slack iOS message previews](https://mobbin.com/explore/screens/e077f262-c4f7-4ea6-ae23-2c96c8e25f90). DMs stay round; rooms are square, with a `#` fallback for channels. Desktop community rows omit timestamps and previews; phone community cards keep them.
- Rail account switching: keep the account action near the identity, as in the [Mobbin web account-switching flows](https://mobbin.com/explore/web/flows/switching-account) and [Instagram iOS](https://mobbin.com/explore/flows/3d494f9e-4774-4566-ae4b-f77717b8fb5f). Follow the supplied Discord desktop reference with a chevron row and an adjacent submenu: hover reveals it without taking focus from the status draft; click or keyboard activation moves focus into it.
- Polls: [WhatsApp create](https://mobbin.com/screens/b8955f9d-1adc-440e-be93-273c66d13306), [Discord duration](https://mobbin.com/screens/9d7bfe95-b746-4008-9eaf-10a92f201f72), [LinkedIn](https://mobbin.com/screens/34eca806-f9ba-4b4a-9371-0e4febf090fe), [Discord in chat](https://mobbin.com/screens/2adbcb98-7214-4e69-8100-5347ac24baf3), [WhatsApp in chat](https://mobbin.com/screens/7cb91cb0-89b4-4299-8955-dad4d3feca27)
- Status: [Discord](https://mobbin.com/screens/69d20cc9-bd41-40db-9882-31e678f7d1ea), [Campsite](https://mobbin.com/screens/ad1431c1-dfa0-4550-adba-3d9be21c35a6), [ClickUp](https://mobbin.com/screens/7339030f-2aba-4f8a-b67f-0f076f9e0ebe)
- Rail presence: reuse the avatar and editor grouping from [Discord iOS](https://mobbin.com/explore/screens/d250e580-f19d-45c9-8a06-9d7cbe10fb35) and the distinct editable fields of [Slack web](https://mobbin.com/explore/screens/7b7e7741-5c4e-4c52-8cb9-f6da9f37c085). Put the session's sync choices directly below the custom status editor. The checked choice is local; the avatar still reflects the account presence reported by the server.
  Follow [Discord's desktop presence picker](https://support.discord.com/hc/en-us/articles/227779547-Changing-Online-Status) for distinct silhouettes, not its modes: green dot for Active, amber crescent for Unavailable, gray outline for Passive. The question mark explains Passive without taking space in the popup. The status field has a trailing clear action; the name editor replaces the name in place without moving the custom status field.

- Phone chat: [Signal](https://mobbin.com/screens/a3af7969-157a-41b7-a553-bca6e767c9b0), [Signal with a wallpaper](https://mobbin.com/screens/0ad7f30d-b41f-4e34-a4a7-e07438fdbe98), [LINE](https://mobbin.com/screens/10c94da2-93ad-4923-96b0-5d49c247a257), [KakaoTalk](https://mobbin.com/screens/4bc5eabf-0b02-44fc-8617-4cb1200b9070), [KakaoTalk sticker sheet](https://mobbin.com/screens/727b1ebe-5a41-4fe1-bda8-6eacbdcb45df)

- Desktop 3-pane + rail: [Discord](https://mobbin.com/screens/b7b4fcc2-1a55-436e-911b-232f0df05df3), [Slack](https://mobbin.com/screens/de9d3a84-c9d5-41ff-88a2-9e78c96d0969), [hilos](https://mobbin.com/screens/29033e86-48e7-4549-bd13-72819aba1675), [Threads DMs](https://mobbin.com/screens/6344257e-afc6-4bc3-868e-4b78592d25b8)
- Space tree / More to join (category titles over joinable channels; Element's Rooms & spaces explorer is the behaviour reference): [Discord](https://mobbin.com/screens/4fbd8bed-a678-441b-ae61-1d8f2b58eaf4), [Slack](https://mobbin.com/screens/3b9ee7a8-2187-4c9b-9462-d414c3fb00fb)
- Phone chat list: [WhatsApp](https://mobbin.com/screens/14fcc4ed-fecf-4f61-b99a-2b2b76b7332b), [Behance](https://mobbin.com/screens/e293f8e5-cc43-4616-8574-37b65251f8f6)
- Public room discovery: keep the server choice alongside the search, as in [Slack's web channel list](https://mobbin.com/explore/screens/df404c7a-864b-422c-ad12-8222f2d064cc), inside the existing join flow ([Discord iOS join/create](https://mobbin.com/explore/screens/74278248-a59f-417a-a96e-8518f4c8da22)). Label the directory that listed the results, not a supposed home server for each room.
- Mute durations: [Discord](https://mobbin.com/screens/4461d5d6-e667-4d90-bbad-b00315386583), [WhatsApp](https://mobbin.com/screens/e05de48f-29dc-429f-8cf6-7765c375717d), [OpenPhone](https://mobbin.com/screens/1d7fc0d7-feeb-4043-b8e4-723343942c06)
- Room context menu: [Slack](https://mobbin.com/screens/3f11b305-42f6-4e72-beaa-38be7b86fcc3), [Slite](https://mobbin.com/screens/ee47887f-d41a-4c57-8c9e-9b22d532a000), [Dropbox Dash](https://mobbin.com/screens/ee4a3806-4b05-469c-aab1-6555cfab2347)
- Quick switcher: [Devin](https://mobbin.com/screens/e37a4e69-9a61-4f36-803d-edbd89c1229d), [StackAI](https://mobbin.com/screens/bbcc94bb-f535-4dca-8532-56b135fce5c3), [Claude](https://mobbin.com/screens/34fc112f-9de9-44ed-9f79-0808c005fca0)
- GIF picker: [Discord](https://mobbin.com/screens/a5cbf61d-26ad-436c-b99d-8884c994d1c4), [Tinder](https://mobbin.com/screens/ba3bb9b2-614c-4634-8c6c-66e6ccdf8a1e)
- Search filters: [Front](https://mobbin.com/screens/de479d33-58b7-4b13-b96e-7be6520dcf9e), [Upwork](https://mobbin.com/screens/290953d1-c5fa-44d4-abc8-a3e677deb2ae)
- People filters: preserve the separate contact surface from [Discord web Friends](https://mobbin.com/explore/screens/50e84584-4ae4-4fc6-830f-095573e18778) and [Slack iOS Browse People](https://mobbin.com/explore/flows/a0bb32d4-3ac9-4481-b409-a537fb3e73c1). Use independent [checkboxes](https://design-system.service.gov.uk/components/checkboxes/) with immediate results and keep active filters available to undo, as in the [GOV.UK search filter](https://design-guide.publishing.service.gov.uk/patterns/search-filter/). On narrow panes the filters sit below the title, leaving Start a chat in place. Bridge detection uses existing Matrix ID naming conventions; it is not exhaustive.
- Profile picture: [Remote](https://mobbin.com/screens/d0d7fd26-3f17-4a3e-a4cc-18fc55620984), [CREME](https://mobbin.com/screens/0ea9ec59-7840-4b05-85a9-2a778798a1b0)
- Profile controls: [Discord web profile colours](https://mobbin.com/explore/screens/66b7547e-296b-44d1-8840-65a15e84e66c), [Discord iOS profile sheet](https://mobbin.com/explore/screens/9abe1823-cb6c-4ef6-9cc4-d2562990001d), [Telegram iOS labelled profile fields](https://mobbin.com/explore/screens/52d29b21-9e35-45c9-ae18-1b6a0c893a82), and [Telegram iOS colour picker with hex input](https://mobbin.com/explore/screens/f8b2cebd-3adf-485f-9405-afa6c008786b). Keep the swatches on the profile card and edit each private detail in its own row. The spectrum in the colour picker is a control, not a decorative gradient.
- Deleting a message: a short question with the red action last, as in [Slack](https://mobbin.com/screens/b4ca939d-97db-404a-9736-fe181dcf56f0) and [Reddit chat](https://mobbin.com/screens/3e6146c5-c957-4098-82a9-56ee40cc990e); the optional reason is one field between the words and the buttons, as in [Tripadvisor](https://mobbin.com/screens/00835c0f-9ca0-4f56-b084-2e675916d3f8). It says who can read the reason.
- A message that was not sent: the reason and the way out sit at the message itself, as in [X](https://mobbin.com/screens/744d79ff-4e39-4676-8e2b-058ee762ed01) and [Alan](https://mobbin.com/screens/87f86008-4e1b-4f02-822a-92f5050638d3); sending again and giving it up are both offered, as in [OpenPhone](https://mobbin.com/screens/fd44cd6d-3bf9-4be7-bae2-f6e4b25cb27d). One that only waits for the connection is not marked as a failure.
- A picture with words: one bubble, the words above and the picture to the bubble's edges, as in [Patreon's chats](https://mobbin.com/screens/bdbac52b-b71d-48cc-a5e0-6a59a43d0a3c).
- Conversation: [Feeld](https://mobbin.com/screens/1092b7c8-61ac-449d-971a-869e9d107ec0), [Badoo](https://mobbin.com/screens/1c10debf-44e2-499d-a408-c21c41ef50b4)
- Login (centered single-column sign-ins, one primary action per step, errors as one quiet line): [Nutmeg](https://mobbin.com/screens/2d0e03fb-6e8e-4232-a4c4-6cd1a0b06c0d), [Centr](https://mobbin.com/screens/bf438ccb-6402-47bf-8ef2-e3b9c6ff2ab7), [Tana](https://mobbin.com/screens/1fa0617c-01bc-4d19-91d7-cce7dd7ba445), [Plain](https://mobbin.com/screens/b9ff7441-defd-4155-a73e-ec088c14eff3); the collection: [slopement login references](https://mobbin.com/collections/0c4f397e-8995-412d-9e85-b9369d420b35)
