package matrix

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"maunium.net/go/mautrix/event"

	"slopement/app"
	"slopement/model"
)

// Keep unrelated optional background work out of the UI-to-wire fixture.
type shortcodeTestSource struct {
	model.Source
	model.Actions
	model.Packs
}

func TestSelectedCustomShortcodeOnWire(t *testing.T) {
	const room, original, initial = "!chat:example.org", "$original", "fixture message"
	const image = "mxc://example.invalid/selected-emoji"
	for _, code := range []string{"_wave_", strings.Repeat("a", 65), strings.Repeat("b", 100), "+1"} {
		for _, kind := range []string{"send", "edit"} {
			t.Run(kind+"/"+code, func(t *testing.T) {
				isEdit := kind == "edit"
				s, requests := capturePackMessage(t, room, "$ack")
				posted := make(chan func(), 4)
				s.SetUpdate(func(f func()) { posted <- f })
				r := s.roomOf(room)
				r.powerAsked = true
				s.setRoomPack(room, "selected", []byte(`{"images":{"`+code+`":{"url":"`+image+`"}}}`))
				// Open the empty fixture before seeding the original so setup doesn't
				// send a read marker unrelated to either action being tested.
				r.name = "Fixture chat"
				a := app.New(shortcodeTestSource{s, s, s}, nil)
				tt := ui.NewTester(a.View, 1200, 700)
				tt.Frame()
				if err := tt.Click("Fixture chat"); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				r.appendEvent(model.Event{ID: original, Room: room, Sender: s.me.ID, Body: initial, Time: time.Now()}, "You", true)
				tt.Frame()
				tt.Advance(time.Second)
				if isEdit {
					tt.Key(0, ui.KeyUp)
					if !tt.Focused("Edit message") {
						t.Fatal("Up in an empty composer did not focus the inline editor")
					}
				}
				// Complete an actual partial token, so submitting the raw typed
				// text instead of accepting the suggestion cannot pass.
				prefix, typed := "sent text", "sent text"
				if isEdit {
					prefix, typed = initial, ""
				}
				tt.Type(typed + " :" + code)
				if _, ok := tt.AccessByRole(ui.RoleOption, code); !ok {
					t.Fatal("the actual pack choice was not offered")
				}
				tt.Key(0, ui.KeyEnter)
				if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); ok {
					t.Fatal("accepting the choice did not close the suggestion list")
				}
				// Send and Edit both synchronously post their local timeline change.
				select {
				case <-posted:
					t.Fatal("accepting the choice queued a premature send or edit")
				default:
				}
				tt.Key(0, ui.KeyEnter)

				updates := 1 // the edit shown, or the send acknowledged
				if !isEdit {
					// A send goes out as it is shown (sendqueue.go).
					select {
					case f := <-posted:
						f()
					case <-time.After(3 * time.Second):
						t.Fatal("the message was not shown")
					}
				}
				var got event.MessageEventContent
				select {
				case got = <-requests:
				case <-time.After(3 * time.Second):
					t.Fatal("no Matrix loopback PUT")
				}
				for range updates {
					select {
					case f := <-posted:
						f()
					case <-time.After(3 * time.Second):
						t.Fatal("submission did not settle")
					}
				}
				wantBody := prefix + " :" + code + ":"
				wantHTML := prefix + ` <img data-mx-emoticon src="` + image + `" alt=":` + code + `:" title=":` + code + `:" height="32" />`
				if isEdit {
					if got.RelatesTo == nil || got.RelatesTo.Type != event.RelReplace || got.RelatesTo.EventID != original || got.NewContent == nil {
						t.Fatalf("not a replacement for the original: %+v", got)
					}
					if got.Body != "* "+got.NewContent.Body || got.Format != got.NewContent.Format ||
						(got.Format != "" && got.FormattedBody != "* "+got.NewContent.FormattedBody) {
						t.Fatalf("outer edit fallback differs from m.new_content: %+v", got)
					}
					got = *got.NewContent
				} else if got.NewContent != nil || got.RelatesTo != nil {
					t.Fatalf("ordinary send unexpectedly has a relation or new content: %+v", got)
				}
				if got.Body != wantBody || got.FormattedBody != wantHTML || got.Format != event.FormatHTML {
					t.Fatalf("body = %q, want %q; formatted body = %q, want %q (format %q)", got.Body, wantBody, got.FormattedBody, wantHTML, got.Format)
				}
			})
		}
	}
}

func TestCustomShortcodeFormattingPreservesLiterals(t *testing.T) {
	const room = "!r"
	const image = `<img data-mx-emoticon src="mxc://example.invalid/wave" alt=":_wave_:" title=":_wave_:" height="32" />`
	const simple = `<img data-mx-emoticon src="mxc://example.invalid/wave" alt=":wave:" title=":wave:" height="32" />`
	const trailing = `<img data-mx-emoticon src="mxc://example.invalid/wave" alt=":wave_:" title=":wave_:" height="32" />`
	s, _ := testSynced()
	s.setRoomPack(room, "pack", []byte(`{"images":{
		"_wave_":{"url":"mxc://example.invalid/wave"}, "wave":{"url":"mxc://example.invalid/wave"},
		"wave_":{"url":"mxc://example.invalid/wave"}
	}}`))
	for _, tc := range []struct{ name, text, html string }{
		{"unknown plain", ":nope:", ""},
		{"unknown owns closing colon", ":missing:wave:", ""},
		{"adjacent after unknown", ":missing::wave:", ":missing:" + simple},
		{"unknown", ":nope: :_missing_:", `:nope: :<em>missing</em>:`},
		{"code span", "`:_wave_:`", "<code>:_wave_:</code>"},
		{"code block", "```go\n:_wave_:\n```", `<pre><code class="language-go">:_wave_:</code></pre>`},
		{"literal and live", "`:_wave_:` :_wave_:", `<code>:_wave_:</code> ` + image},
		{"within emphasis", "_:_wave_:_", "<em>" + image + "</em>"},
		{"double-backtick span after shortcode", "_:wave_: ``x_ :wave:``", "_" + trailing + " <code>x_ :wave:</code>"},
		{"nested block", "> - :_wave_:", "<blockquote><ul><li>" + image + "</li></ul></blockquote>"},
		{"label not target", "[:_wave_:](https://example.invalid/:_wave_:/)", `<a href="https://example.invalid/:_wave_:/">` + image + `</a>`},
		{"no image in destination", "[word](https://example.invalid/:_wave_:/)", `<a href="https://example.invalid/:_wave_:/">word</a>`},
		{"unchanged plain normalization", `\* :wave:`, "* " + simple},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := contentOf(tc.text)
			got := s.messageContent(room, tc.text)
			var wantFormat event.Format
			if tc.html != "" {
				wantFormat = event.FormatHTML
			}
			if got.Body != base.Body || got.FormattedBody != tc.html || got.Format != wantFormat {
				t.Fatalf("body = %q, want %q; formatted body = %q, want %q", got.Body, base.Body, got.FormattedBody, tc.html)
			}
		})
	}
}
