package matrix

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"slopement/model"
)

const catPack = `{"pack":{"display_name":"Cats","usage":["emoticon"]},
 "images":{
  "wave":{"url":"mxc://x/wave","body":"waving","info":{"w":64,"h":64,"mimetype":"image/png"}},
  "big":{"url":"mxc://x/big","usage":["sticker"]},
  "both":{"url":"mxc://x/both","usage":["emoticon","sticker"]},
  "broken":{"url":"https://not-mxc/x.png"}}}`

// The pack's usage is the default, an image's own wins, an image with a url
// that isn't mxc:// is left out.
func TestParsePack(t *testing.T) {
	p, ok := parsePack("r|cats", "Room", "!r", []byte(catPack))
	if !ok || p.Name != "Cats" || p.Room != "!r" || len(p.Emoji) != 3 {
		t.Fatalf("pack = %+v", p)
	}
	by := map[string]model.PackEmoji{}
	for _, e := range p.Emoji {
		by[e.Shortcode] = e
	}
	if w := by["wave"]; !w.Emoticon || w.Sticker || w.W != 64 || w.Mime != "image/png" || w.Body != "waving" {
		t.Errorf("wave = %+v", w)
	}
	if b := by["big"]; b.Emoticon || !b.Sticker {
		t.Errorf("big = %+v", b)
	}
	if b := by["both"]; !b.Emoticon || !b.Sticker {
		t.Errorf("both = %+v", b)
	}
	if _, ok := parsePack("x", "n", "", []byte(`{"images":{}}`)); ok {
		t.Error("an empty pack counts")
	}
	if p, _ := parsePack("x", "Fallback", "", []byte(`{"images":{"a":{"url":"mxc://x/a"}}}`)); p.Name != "Fallback" || !p.Emoji[0].Emoticon || !p.Emoji[0].Sticker {
		t.Errorf("no usage at all = %+v", p)
	}
}

// What is on offer in a room: the user's own, then the room's, then the packs
// turned on elsewhere (only the keys turned on).
func TestEmojiPacksOnOffer(t *testing.T) {
	s, _ := testSynced()
	s.packs.user = map[string]any{"images": map[string]any{"mine": map[string]any{"url": "mxc://x/mine"}}}
	s.setRoomPack("!here", "a", []byte(catPack))
	s.setRoomPack("!away", "on", []byte(`{"pack":{"display_name":"Away on"},"images":{"o":{"url":"mxc://x/o"}}}`))
	s.setRoomPack("!away", "off", []byte(`{"pack":{"display_name":"Away off"},"images":{"o":{"url":"mxc://x/p"}}}`))
	s.packs.enabled = map[string]map[string]any{"!away": {"on": map[string]any{}}, "!here": {"a": map[string]any{}}}
	got := s.EmojiPacks("!here")
	var names []string
	for _, p := range got {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "My emoji,Cats,Away on" {
		t.Fatalf("packs = %v (the room's own pack must not repeat, an unlisted one must not show)", names)
	}
	if !got[0].Mine || got[1].Mine {
		t.Fatal("only the user's own pack is mine")
	}
	// A pack that is emptied goes.
	s.setRoomPack("!here", "a", []byte(`{"images":{}}`))
	if n := len(s.EmojiPacks("!here")); n != 2 {
		t.Fatalf("%d packs after the room's was emptied", n)
	}
}

// ":wave:" of an enabled pack becomes its image; a name that isn't one, a
// sticker-only image, code and attributes stay as typed.
func TestWithCustomEmoji(t *testing.T) {
	s, _ := testSynced()
	s.setRoomPack("!r", "a", []byte(catPack))
	const text = "hi :wave: and :nope: and :big: `:wave:` [:wave:](https://example.invalid/:wave:/)"
	got := s.messageContent("!r", text).FormattedBody
	img := `<img data-mx-emoticon src="mxc://x/wave" alt=":wave:" title=":wave:" height="32" />`
	if want := `hi ` + img + ` and :nope: and :big: <code>:wave:</code> <a href="https://example.invalid/:wave:/">` + img + `</a>`; got != want {
		t.Fatalf("\ngot  %s\nwant %s", got, want)
	}
	if got := s.messageContent("!elsewhere", ":wave:"); got.Body != ":wave:" || got.FormattedBody != "" {
		t.Fatalf("substituted an unavailable emoji: %+v", got)
	}
}

// The user pack wins over the room, which wins over any enabled outside
// pack. Case variants are distinct wire tokens, and stickers don't shadow emoji.
func seedOverlappingEmojiPacks(s *Source, room string) {
	s.packs.userAsked = true
	s.packs.asked = map[string]bool{room: true, "!away:example.org": true}
	s.packs.user = map[string]any{"images": map[string]any{
		"wave": map[string]any{"url": "mxc://x/user-wave"},
		"both": map[string]any{"url": "mxc://x/sticker", "usage": []string{"sticker"}},
	}}
	s.setRoomPack(room, "z", []byte(`{"images":{"both":{"url":"mxc://x/later-pack"}}}`))
	s.setRoomPack(room, "a", []byte(`{"images":{
		"wave":{"url":"mxc://x/room-wave"},
		"Wave":{"url":"mxc://x/uppercase-wave"},
		"both":{"url":"mxc://x/room-both"}
	}}`))
	s.setRoomPack("!away:example.org", "p", []byte(`{"images":{
		"wave":{"url":"mxc://x/away-wave"},
		"both":{"url":"mxc://x/away-both"},
		"away":{"url":"mxc://x/away-only"}
	}}`))
	s.packs.enabled = map[string]map[string]any{"!away:example.org": {"p": map[string]any{}}}
}

func wantEmojiPackWinners(t *testing.T, html string) {
	t.Helper()
	for _, want := range []string{
		`data-mx-emoticon src="mxc://x/user-wave" alt=":wave:"`,
		`data-mx-emoticon src="mxc://x/uppercase-wave" alt=":Wave:"`,
		`data-mx-emoticon src="mxc://x/room-both" alt=":both:"`,
		`data-mx-emoticon src="mxc://x/away-only" alt=":away:"`,
		`:unknown:`,
	} {
		if strings.Count(html, want) != 1 {
			t.Errorf("wanted one %q in formatted message: %s", want, html)
		}
	}
	if strings.Count(html, "data-mx-emoticon") != 4 {
		t.Errorf("expected only the four resolved emoji: %s", html)
	}
}

const packMessage = "look :wave: :Wave: :both: :away: :unknown:"

func capturePackMessage(t *testing.T, room, responseID string) (*Source, <-chan event.MessageEventContent) {
	t.Helper()
	requests := make(chan event.MessageEventContent, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || !strings.HasPrefix(r.URL.Path, "/_matrix/client/v3/rooms/"+room+"/send/m.room.message/") {
			http.NotFound(w, r)
			return
		}
		var body event.MessageEventContent
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"event_id": responseID})
	}))
	t.Cleanup(srv.Close)
	s, _ := testSynced()
	cli, err := mautrix.NewClient(srv.URL, "@me:example.org", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	s.cli = cli
	seedOverlappingEmojiPacks(s, room)
	return s, requests
}

// Sending a message with a custom emoji's shortcode puts the image in the
// formatted body, and leaves the plain body as typed.
func TestSendUsesCustomEmoji(t *testing.T) {
	const room = "!chat:example.org"
	s, requests := capturePackMessage(t, room, "$m")
	r := s.roomOf(room)
	posted := make(chan func(), 2)
	s.SetUpdate(func(f func()) { posted <- f })
	s.Send(room, packMessage, "")
	for range 2 {
		select {
		case f := <-posted:
			f()
		case <-time.After(3 * time.Second):
			t.Fatal("the send did not settle")
		}
	}
	if len(r.events) != 1 || r.events[0].ID != "$m" {
		t.Fatal("the send did not settle at the server ID")
	}
	select {
	case sent := <-requests:
		if sent.Body != packMessage || sent.Format != event.FormatHTML || sent.NewContent != nil {
			t.Fatalf("ordinary message lost its fallback or gained a replacement: %+v", sent)
		}
		wantEmojiPackWinners(t, sent.FormattedBody)
	default:
		t.Fatal("no Matrix send request")
	}
}

func TestEditUsesCustomEmojiInReplacement(t *testing.T) {
	const roomID, eventID = "!chat:example.org", "$original"
	const edited = packMessage
	s, requests := capturePackMessage(t, roomID, "$replacement")
	r := s.roomOf(roomID)
	r.appendEvent(model.Event{ID: eventID, Room: roomID, Body: "original"}, "", true)

	s.Edit(roomID, eventID, edited)
	select {
	case body := <-requests:
		if rel := body.RelatesTo; rel == nil || rel.Type != event.RelReplace || string(rel.EventID) != eventID {
			t.Fatalf("edit did not target the original event: %+v", rel)
		}
		new := body.NewContent
		if new == nil || new.Body != edited || new.Format != event.FormatHTML {
			t.Fatalf("replacement lost its plain fallback or HTML format: %+v", new)
		}
		wantEmojiPackWinners(t, new.FormattedBody)
		if body.Body != "* "+edited || body.FormattedBody != "* "+new.FormattedBody {
			t.Fatalf("outer edit fallback differs from m.new_content: %+v", body)
		}
		if len(r.events) != 1 || r.events[0].Body != edited || r.events[0].Formatted != new.FormattedBody {
			t.Fatalf("optimistic edit differs from m.new_content: %+v", r.events)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no Matrix replacement request")
	}
}

// "Add to my pack" saves the image under its shortcode in the account's pack,
// a taken name gets a number, the same picture twice is kept once, and what
// was in the pack stays.
func TestAddToPack(t *testing.T) {
	var mu sync.Mutex
	var saved map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/account_data/im.ponies.user_emotes") {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			_ = json.Unmarshal(b, &saved)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	s, _ := testSynced()
	cli, _ := mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.cli = cli
	s.packs.user = map[string]any{"pack": map[string]any{"display_name": "Mine"}, "extra": "kept",
		"images": map[string]any{"wave": map[string]any{"url": "mxc://x/old"}}}
	res := make(chan string, 3)
	s.AddToPack(model.PackEmoji{Shortcode: "Wave", URL: "mxc://x/new", Mime: "image/gif", W: 32, H: 32}, func(p string) { res <- p })
	waitFor(t, "the save", func() bool { mu.Lock(); defer mu.Unlock(); return saved != nil })
	if p := <-res; p != "" {
		// done runs through post; the test source runs it inline or later
		t.Fatalf("problem %q", p)
	}
	mu.Lock()
	images, _ := saved["images"].(map[string]any)
	mu.Unlock()
	if len(images) != 2 || images["wave"].(map[string]any)["url"] != "mxc://x/old" || images["wave_2"].(map[string]any)["url"] != "mxc://x/new" ||
		saved["extra"] != "kept" || saved["pack"].(map[string]any)["display_name"] != "Mine" {
		t.Fatalf("saved = %v", saved)
	}
	s.AddToPack(model.PackEmoji{Shortcode: "again", URL: "mxc://x/new"}, func(p string) { res <- p })
	if p := <-res; p != "" || len(s.packs.user["images"].(map[string]any)) != 2 {
		t.Fatalf("the same picture twice: %q, %v", p, s.packs.user)
	}
	s.AddToPack(model.PackEmoji{Shortcode: "x", URL: "https://not-mxc"}, func(p string) { res <- p })
	if p := <-res; p == "" {
		t.Fatal("added a picture that is not on the media repo")
	}
}
