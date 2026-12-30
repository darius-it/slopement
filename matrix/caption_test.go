package matrix

import (
	"context"
	"encoding/json"
	"testing"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

func captioned(words string) model.File {
	return model.File{Name: "shot.png", Data: pngBytes(4, 4), Caption: words}
}

// A picture with words is one m.image: the words as its body, formatted, its
// file's own name beside them, the reply and the mentions with it. It shows
// the words from the start, and a lost answer or a refusal does not double it.
func TestCaptionedPictureIsOneMessage(t *testing.T) {
	q := newQueueTest(t)
	const words = "**look** at this"
	q.server.lose[words] = true
	q.line.set(true)
	q.ui(func() { q.s.SendFile("!r", captioned(words), "$quoted") })
	q.wait("the connection to be down", q.s.Offline)
	q.ui(func() {
		e := q.r.events[0]
		if e.Body != words || e.Formatted != "<strong>look</strong> at this" || e.Media[0].Name != "shot.png" || !e.Uploading || e.ReplyTo != "$quoted" {
			t.Errorf("while it goes up: %+v", e)
		}
	})
	q.line.set(false)
	q.wait("it to be sent", q.allSent(1))
	q.server.want(t, words)
	c := q.server.contents[0]
	if c["msgtype"] != "m.image" || c["filename"] != "shot.png" || c["formatted_body"] != "<strong>look</strong> at this" ||
		c["format"] != "org.matrix.custom.html" || c["url"] != "mxc://x/up" || q.server.replies[words] != "$quoted" || q.server.uploads != 1 {
		t.Fatalf("sent %v, uploads %d", c, q.server.uploads)
	}

	// Refused, then sent again: still one message, still with its words.
	q.server.refuse("again", 1)
	q.ui(func() { q.s.SendFile("!r", captioned("again"), "") })
	q.wait("the refusal", func() bool { return len(q.r.events) == 2 && q.r.events[1].Failed })
	q.ui(func() { q.s.Retry("!r", q.r.events[1].ID) })
	q.wait("it to be sent again", q.allSent(2))
	q.server.want(t, words, "again")
}

// keepCrypto keeps what it was given to encrypt.
type keepCrypto struct {
	mautrix.CryptoHelper
	plain []*event.MessageEventContent
}

func (k *keepCrypto) Encrypt(_ context.Context, _ id.RoomID, _ event.Type, content any) (*event.EncryptedEventContent, error) {
	c := *content.(*event.MessageEventContent)
	k.plain = append(k.plain, &c)
	return &event.EncryptedEventContent{Algorithm: id.AlgorithmMegolmV1}, nil
}

// In an encrypted room the picture and its words are both encrypted.
func TestCaptionInAnEncryptedRoom(t *testing.T) {
	q := newQueueTest(t)
	keep := &keepCrypto{}
	q.s.cli.Crypto = keep
	q.s.cli.StateStore = mautrix.NewMemoryStateStore()
	_ = q.s.cli.StateStore.SetEncryptionEvent(context.Background(), "!r", &event.EncryptionEventContent{Algorithm: id.AlgorithmMegolmV1})
	q.ui(func() { q.r.encrypted = true; q.s.SendFile("!r", captioned("private words"), "") })
	q.wait("it to be sent", q.allSent(1))
	if len(q.server.types) != 1 || q.server.types[0] != "m.room.encrypted" {
		t.Fatalf("sent as %v", q.server.types)
	}
	if raw, _ := json.Marshal(q.server.contents[0]); len(raw) == 0 || q.server.contents[0]["body"] != nil {
		t.Fatalf("in the clear: %s", raw)
	}
	c := keep.plain[0]
	if c.Body != "private words" || c.FileName != "shot.png" || c.URL != "" || c.File == nil || c.File.URL != "mxc://x/up" || c.File.Key.Key == "" {
		t.Fatalf("encrypted content: %+v", c)
	}
}

// Editing the words keeps the picture, with its key in an encrypted room: an
// edit without it would turn the message into plain words for everyone else.
func TestEditingACaptionKeepsThePicture(t *testing.T) {
	c := &event.MessageEventContent{MsgType: event.MsgText, Body: "new words"}
	if withPicture(c, model.Media{Name: "shot.png"}) {
		t.Fatal("edited before it is known where the picture is")
	}
	if !withPicture(c, model.Media{Name: "shot.png", URL: "mxc://x/up", Mime: "image/png", W: 4, H: 5, Size: 6}) {
		t.Fatal("not edited")
	}
	if c.MsgType != event.MsgImage || c.Body != "new words" || c.FileName != "shot.png" || c.URL != "mxc://x/up" || c.Info.Height != 5 || c.File != nil {
		t.Fatalf("%+v", c)
	}
	sealed := &event.MessageEventContent{Body: "new words"}
	if !withPicture(sealed, model.Media{Name: "shot.png", URL: "mxc://x/up", Secret: `{"url":"mxc://x/up","key":{"k":"abc"},"iv":"i"}`}) {
		t.Fatal("not edited")
	}
	if sealed.URL != "" || sealed.File == nil || sealed.File.URL != "mxc://x/up" || sealed.File.Key.Key != "abc" {
		t.Fatalf("%+v", sealed)
	}

	// Through Edit itself: the picture is in both the fallback and the new content.
	q := newQueueTest(t)
	q.ui(func() {
		q.r.appendEvent(model.Event{ID: "$pic", Sender: q.s.me.ID, Kind: model.EventMedia, Body: "old",
			Media: []model.Media{{Name: "shot.png", URL: "mxc://x/up", Mime: "image/png"}}}, "You", true)
		q.s.Edit("!r", "$pic", "new words")
	})
	waitFor(t, "the edit", func() bool { q.server.mu.Lock(); defer q.server.mu.Unlock(); return len(q.server.contents) == 1 })
	sent := q.server.contents[0]
	fresh, _ := sent["m.new_content"].(map[string]any)
	if sent["msgtype"] != "m.image" || fresh["msgtype"] != "m.image" || fresh["url"] != "mxc://x/up" || fresh["body"] != "new words" || fresh["filename"] != "shot.png" {
		t.Fatalf("the edit sent: %v", sent)
	}
}
