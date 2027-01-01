package matrix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

func TestParseStatus(t *testing.T) {
	for msg, want := range map[string]model.Status{
		"":                      {},
		"   ":                   {},
		"🎧 Focusing on the kit": {Emoji: "🎧", Text: "Focusing on the kit"},
		"🎧":                     {Emoji: "🎧"},
		"👩🏽‍💻 coding":           {Emoji: "👩🏽‍💻", Text: "coding"},
		"🇩🇪 unterwegs":          {Emoji: "🇩🇪", Text: "unterwegs"},
		"Out for lunch":         {Text: "Out for lunch"},
		"5 min away":            {Text: "5 min away"},
		"wfh 🏠":                 {Text: "wfh 🏠"},
		"  ✈️  flying  ":        {Emoji: "✈️", Text: "flying"},
	} {
		if got := parseStatus(msg); got != want {
			t.Errorf("parseStatus(%q) = %+v, want %+v", msg, got, want)
		}
	}
	if got := statusMessage(model.Status{Emoji: "🎧", Text: "Focusing"}); got != "🎧 Focusing" {
		t.Errorf("statusMessage = %q", got)
	}
}

func presenceEvent(who string, p event.Presence, msg string) *event.Event {
	return &event.Event{Sender: id.UserID(who), Type: event.EphemeralEventPresence,
		Content: event.Content{Parsed: &event.PresenceEventContent{Presence: p, StatusMessage: msg, Displayname: "Kai", LastActiveAgo: 5000}}}
}

// A presence event's status message is the person's status; the next one
// without a message clears it; the user's own lands on the user.
func TestPresenceEventsCarryStatus(t *testing.T) {
	s, _ := testSynced()
	s.onPresence(nil, presenceEvent("@kai:example.org", event.PresenceOnline, "🎧 Focusing on the kit"))
	p, _ := s.Person("@kai:example.org")
	if p.Presence != model.Online || p.Status.Emoji != "🎧" || p.Status.Text != "Focusing on the kit" {
		t.Fatalf("person = %+v", p)
	}
	if p.LastSeen.IsZero() {
		t.Fatal("last active was dropped")
	}
	s.onPresence(nil, presenceEvent("@kai:example.org", event.PresenceUnavailable, ""))
	if p, _ := s.Person("@kai:example.org"); p.Presence != model.Away || p.Status.Set(time.Now()) {
		t.Fatalf("after: %+v", p)
	}
	s.onPresence(nil, presenceEvent("@me:example.org", event.PresenceOnline, "🌴 on holiday"))
	if me := s.Me(); me.Status.Emoji != "🌴" || me.Status.Text != "on holiday" {
		t.Fatalf("me = %+v", me)
	}
}

// A resumed sync sends no presence for what did not change, so the status of
// each DM's other person (and the user) is asked for at the start. A server
// with presence off says no, and the rest is not asked.
func TestFetchPresenceAtStart(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "kai") {
			_, _ = w.Write([]byte(`{"presence":"online","last_active_ago":1000,"status_msg":"📚 studying"}`))
			return
		}
		_, _ = w.Write([]byte(`{"presence":"offline","status_msg":""}`))
	}))
	defer srv.Close()

	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.rooms["!dm"] = &room{id: "!dm", dm: true, partner: "@kai:example.org"}
	s.people["@kai:example.org"] = &model.Person{ID: "@kai:example.org", Name: "Kai"}
	s.fetchPresence(t.Context())
	waitFor(t, "kai's status", func() bool { p, _ := s.Person("@kai:example.org"); return p.Status.Text == "studying" })
	if p, _ := s.Person("@kai:example.org"); p.Presence != model.Online || p.Status.Emoji != "📚" || p.Name != "Kai" {
		t.Fatalf("kai = %+v", p)
	}
	mu.Lock()
	n := len(asked)
	mu.Unlock()
	if n != 2 {
		t.Fatalf("asked %d times (%v), want the DM's person and the user", n, asked)
	}

	// Presence off on the server: one refusal ends it.
	off := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, "off")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN","error":"Presence is disabled on this server"}`))
	}))
	defer off.Close()
	mu.Lock()
	asked = nil
	mu.Unlock()
	s2, _ := testSynced()
	s2.cli, _ = mautrix.NewClient(off.URL, "@me:example.org", "token")
	s2.rooms["!dm"] = &room{id: "!dm", dm: true, partner: "@kai:example.org"}
	s2.rooms["!dm2"] = &room{id: "!dm2", dm: true, partner: "@sam:example.org"}
	s2.fetchPresence(t.Context())
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 {
		t.Fatalf("asked %d times with presence off, want 1", len(asked))
	}
}

func TestForbiddenContactDoesNotStopReadingPresence(t *testing.T) {
	const (
		me      = "@me:example.org"
		visible = "@visible:example.org"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+me+"/status"):
			_, _ = w.Write([]byte(`{"presence":"online","status_msg":"At my desk"}`))
		case strings.HasSuffix(r.URL.Path, "/"+visible+"/status"):
			_, _ = w.Write([]byte(`{"presence":"online","status_msg":"Out for lunch"}`))
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN","error":"You are not allowed to see their presence."}`))
		}
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, me, "token")
	s.rooms["!denied"] = &room{id: "!denied", dm: true, partner: "@hidden:elsewhere.org"}
	s.rooms["!visible"] = &room{id: "!visible", dm: true, partner: visible}
	s.fetchPresence(t.Context())
	if got := s.Me().Status.Text; got != "At my desk" {
		t.Fatalf("a different user's visibility refusal hid my status: %q", got)
	}
	if p, ok := s.Person(visible); !ok || p.Status.Text != "Out for lunch" {
		t.Fatalf("a different user's visibility refusal blocked a visible person's status: %+v", p.Status)
	}
}

// The user's own status shows at once and goes out as the presence's status
// message. An end time hides it locally without a destructive server clear.
func TestSetStatus(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	var current string
	var saved storedStatus
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/presence/") {
			_ = json.NewEncoder(w).Encode(mautrix.RespPresence{Presence: event.PresenceOnline, StatusMsg: current})
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			_ = json.NewEncoder(w).Encode(saved)
			return
		}
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		if strings.Contains(r.URL.Path, "/presence/") {
			var req mautrix.ReqPresence
			_ = json.Unmarshal(b[:n], &req)
			current = req.StatusMsg
		} else if strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			saved = storedStatus{}
			_ = json.Unmarshal(b[:n], &saved)
		}
		bodies = append(bodies, r.Method+" "+r.URL.Path+" "+string(b[:n]))
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)

	s.SetStatus(model.Status{Emoji: "🎧", Text: "Focusing"})
	if me := s.Me(); me.Status.Emoji != "🎧" {
		t.Fatalf("not shown at once: %+v", me.Status)
	}
	// Presence calls only: the status is also saved to the account's data.
	presence := func() []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, b := range bodies {
			if strings.Contains(b, "/presence/") {
				out = append(out, b)
			}
		}
		return out
	}
	waitFor(t, "the status to go out", func() bool {
		p := presence()
		return len(p) == 1 && strings.Contains(p[0], "🎧 Focusing") && strings.HasPrefix(p[0], "PUT ")
	})
	waitFor(t, "the status to be saved", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, b := range bodies {
			if strings.Contains(b, "/account_data/com.slopement.status") && strings.Contains(b, "Focusing") {
				return true
			}
		}
		return false
	})
	next()() // successful save

	s.SetStatus(model.Status{Emoji: "☕", Text: "break", Until: time.Now().Add(150 * time.Millisecond)})
	for range 3 {
		next()() // save, expiry timer, and readback
	}
	if got := s.Me().Status; got.Text != "break" || got.Set(time.Now()) {
		t.Fatalf("expired status did not hide locally: %+v", got)
	}
	if p := presence(); len(p) != 2 || !strings.Contains(p[1], "☕ break") {
		t.Fatalf("expiry changed the public status: %v", p)
	}
}

func TestStatusWithoutEmojiPublishesPresence(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status") {
			var req mautrix.ReqPresence
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			got <- req.StatusMsg
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)
	s.SetStatus(model.Status{Text: "Heads down"})
	select {
	case msg := <-got:
		if msg != "Heads down" {
			t.Fatalf("presence status = %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no presence update")
	}
	next()()
}

func TestClearStatusWinsOverEarlierSave(t *testing.T) {
	type statusWrite struct {
		endpoint string
		active   bool
	}
	oldStarted := make(chan string, 2)
	releaseOld := make(chan struct{})
	committed := make(chan statusWrite, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message string `json:"status_msg"`
			Text    string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		active := body.Message != "" || body.Text != ""
		endpoint := "presence"
		if strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			endpoint = "account data"
		}
		if active {
			oldStarted <- endpoint
			<-releaseOld
		}
		committed <- statusWrite{endpoint, active}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	release := sync.OnceFunc(func() { close(releaseOld) })
	defer release()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)
	s.SetStatus(model.Status{Text: "Old status"})
	for range 2 {
		select {
		case <-oldStarted:
		case <-time.After(time.Second):
			t.Fatal("original status did not reach both endpoints")
		}
	}
	s.SetStatus(model.Status{})
	latest := map[string]bool{}
	wait := time.After(200 * time.Millisecond)
	count := 4
waitBeforeRelease:
	for count > 2 {
		select {
		case write := <-committed:
			latest[write.endpoint] = write.active
			count--
		case <-wait:
			break waitBeforeRelease
		}
	}
	release()
	for range count {
		select {
		case write := <-committed:
			latest[write.endpoint] = write.active
		case <-time.After(time.Second):
			t.Fatal("status writes did not finish")
		}
	}
	if len(latest) != 2 || latest["presence"] || latest["account data"] {
		t.Fatalf("an older save restored a cleared status: %v", latest)
	}
	next()()
	next()()
}

func TestDelayedEmptyPresenceKeepsNewStatusAndExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		old := model.Status{Text: "Old"}
		server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 2)}
		server.hold = func(*http.Request) error { <-release; return nil }
		s, updates := queuedStatusSource(t, server.do)
		s.savedStatus = old
		s.setPresence(s.me.ID, "Me", model.Online, old.Text, 0)
		want := model.Status{Text: "New", Until: time.Now().Add(time.Hour)}
		s.SetStatus(want)
		synctest.Wait()
		syncedStatusText(s, updates, "")
		syncedStatusData(t, s, updates, old)
		whilePending := s.Me().Status
		close(release)
		drainStatusUpdates(updates)
		if got := s.Me().Status; whilePending != want || got != want {
			t.Fatalf("older blank sync lost new status or expiry: pending=%+v confirmed=%+v", whilePending, got)
		}
		server.text = "" // another client cleared just the public text
		syncedStatusText(s, updates, "")
		drainStatusUpdates(updates)
		if s.Me().Status.Set(time.Now()) || s.savedStatus != want {
			t.Fatalf("real clear was ignored or changed the private expiry: %+v, saved=%+v", s.Me().Status, s.savedStatus)
		}
	})
}

func TestStartupStatusDoesNotPublishBeforeOwnPresence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		until time.Duration
	}{{"active", time.Hour}, {"expired", -time.Hour}} {
		t.Run(tc.name, func(t *testing.T) {
			writes := make(chan string, 4)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPut {
					writes <- r.URL.Path
				}
				_, _ = w.Write([]byte(`{}`))
			}))
			defer srv.Close()
			s, _ := testSynced()
			s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
			content, err := json.Marshal(storedStatus{Text: "Old local status", Until: time.Now().Add(tc.until).UnixMilli()})
			if err != nil {
				t.Fatal(err)
			}
			s.onStatusData(t.Context(), &event.Event{Content: event.Content{VeryRaw: content}})
			s.setPresence(s.me.ID, "Me", model.Online, "Set from another client", 0)
			if got := s.Me().Status.Text; got != "Set from another client" {
				t.Fatalf("wrong status after loading own presence: %q", got)
			}
			select {
			case path := <-writes:
				t.Fatalf("startup published without observing a matching or empty status: %s", path)
			case <-time.After(150 * time.Millisecond):
			}
		})
	}
}

func TestEmptyOwnPresenceSyncDoesNotEraseVerifiedStatus(t *testing.T) {
	const text = "Working across devices"
	const me = "@me:example.org"
	reads := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/presence/"+me+"/status"):
			reads <- struct{}{}
			_, _ = w.Write([]byte(`{"presence":"online","status_msg":"Working across devices"}`))
		default:
			t.Errorf("blank sync caused an unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, me, "token")
	updates := make(chan func(), 4)
	s.SetUpdate(func(fn func()) { updates <- fn })
	apply := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("status update not published")
		}
	}
	s.onStatusData(t.Context(), &event.Event{Content: event.Content{VeryRaw: json.RawMessage(`{"text":"Working across devices"}`)}})
	apply()
	s.onPresence(t.Context(), presenceEvent(me, event.PresenceOnline, text))
	apply()
	// A limited room timeline can omit global presence and account data. It
	// is a gap in that room, not an empty snapshot of the account's status.
	var limited mautrix.RespSync
	if err := json.Unmarshal([]byte(`{"next_batch":"later","rooms":{"join":{"!room:example.org":{"timeline":{"limited":true,"prev_batch":"older","events":[]}}}}}`), &limited); err != nil {
		t.Fatal(err)
	}
	syncer := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
	syncer.OnEventType(event.EphemeralEventPresence, s.onPresence)
	syncer.OnEventType(statusType, s.onStatusData)
	if err := syncer.ProcessResponse(t.Context(), &limited, "earlier"); err != nil {
		t.Fatal(err)
	}
	apply() // connectivity update
	apply() // the response's model batch
	if got := s.Me().Status.Text; got != text {
		t.Fatalf("limited room timeline erased status: %q", got)
	}
	s.onPresence(t.Context(), presenceEvent(me, event.PresenceUnavailable, ""))
	apply()
	if got := s.Me(); got.Status.Text != text || got.Presence != model.Away {
		t.Fatalf("delayed sync displayed %q with presence %v; want %q and Away", got.Status.Text, got.Presence, text)
	}
	apply() // the authoritative read returns the still-current status
	select {
	case <-reads:
	default:
		t.Fatal("no authoritative status read")
	}
	if got := s.Me().Status.Text; got != text {
		t.Fatalf("verified status changed to %q", got)
	}
}

func TestDelayedStatusCheckCannotOverrideNewerPresence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status") {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"presence":"offline"}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	updates := make(chan func(), 4)
	s.SetUpdate(func(fn func()) { updates <- fn })
	next := func() func() {
		t.Helper()
		select {
		case fn := <-updates:
			return fn
		case <-time.After(3 * time.Second):
			t.Fatal("status update not published")
			return nil
		}
	}
	s.setPresence(s.me.ID, "Me", model.Online, "Before", 0)
	s.onPresence(t.Context(), presenceEvent(s.me.ID, event.PresenceOffline, ""))
	next()()
	delayed := next()
	s.onPresence(t.Context(), presenceEvent(s.me.ID, event.PresenceOnline, "After"))
	next()()
	delayed()
	if got := s.Me(); got.Status.Text != "After" || got.Presence != model.Online {
		t.Fatalf("outdated GET overrode newer sync: %+v", got)
	}
}

func TestStartupStatusDataCannotOverrideSyncedExpiry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"text":"Working"}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.setPresence(s.me.ID, "Me", model.Online, "Working", 0)
	updates := make(chan func(), 2)
	s.SetUpdate(func(fn func()) { updates <- fn })
	s.fetchAccountData(t.Context())
	if len(updates) != 1 {
		t.Fatal("expected one queued startup read")
	}
	delayed := <-updates
	until := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	raw, err := json.Marshal(storedStatus{Text: "Working", Until: until.UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	s.onStatusData(t.Context(), &event.Event{Content: event.Content{VeryRaw: raw}})
	(<-updates)()
	delayed()
	if got := s.Me().Status; got.Text != "Working" || !got.Until.Equal(until) {
		t.Fatalf("outdated account-data GET overrode synced expiry: %+v", got)
	}
}

func TestDelayedTextDoesNotRestoreConfirmedClear(t *testing.T) {
	var response atomic.Value
	response.Store(`{"presence":"online"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status") {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response.Load().(string)))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	updates := make(chan func(), 4)
	s.SetUpdate(func(fn func()) { updates <- fn })
	apply := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("status update not published")
		}
	}
	s.setPresence(s.me.ID, "Me", model.Online, "", 0) // authoritative startup read
	for _, tc := range []struct{ sync, response, want string }{
		{"Previously cleared", `{"presence":"online"}`, ""},
		{"Fresh status", `{"presence":"online","status_msg":"Fresh status"}`, "Fresh status"},
	} {
		response.Store(tc.response)
		s.onPresence(t.Context(), presenceEvent(s.me.ID, event.PresenceOnline, tc.sync))
		apply()
		if got := s.Me().Status.Text; got != "" {
			t.Fatalf("unverified text %q appeared after a clear", got)
		}
		apply()
		if got := s.Me().Status.Text; got != tc.want {
			t.Fatalf("verified text %q, want %q", got, tc.want)
		}
	}
}

// Account data supplies the end time only. It cannot restore a presence
// status that another Matrix client cleared.
func TestStatusSurvivesARestart(t *testing.T) {
	s, _ := testSynced()
	me := s.me.ID
	tomorrow := time.Now().Add(20 * time.Hour)
	saved := model.Status{Emoji: "🎧", Text: "Focusing", Until: tomorrow}

	// The server still has the words, without an end: the end comes from the saved one.
	s.savedStatus = saved
	s.setPresence(me, "Me", model.Online, "🎧 Focusing", 0)
	if got := s.Me().Status; got.Text != "Focusing" || !got.Until.Equal(tomorrow) {
		t.Fatalf("the end was not taken: %+v", got)
	}

	// Cleared from another client while the app runs: the user's choice, kept.
	s.setPresence(me, "Me", model.Online, "", 0)
	if s.Me().Status.Set(time.Now()) {
		t.Fatalf("a status cleared elsewhere came back: %+v", s.Me().Status)
	}

	// A fresh device cannot distinguish a forgotten status from one cleared
	// with the app closed. Do not republish either from expiry metadata.
	s2, _ := testSynced()
	s2.savedStatus = saved
	s2.setPresence(me, "Me", model.Online, "", 0)
	if got := s2.Me().Status; got.Set(time.Now()) {
		t.Fatalf("stale account data restored a blank status: %+v", got)
	}

	// One that expired while the app was closed is hidden on a fresh
	// source that observes the matching text without an intervening clear.
	s3, _ := testSynced()
	s3.setStatusMetadata(model.Status{Emoji: "☕", Text: "break", Until: time.Now().Add(-time.Minute)})
	s3.setPresence(me, "Me", model.Online, "☕ break", 0)
	if got := s3.Me().Status; got.Text != "break" || got.Until.IsZero() || got.Set(time.Now()) {
		t.Fatalf("an ended status stayed or lost its deadline: %+v", got)
	}

	// Another status set from another client is the user's choice: left alone.
	s.savedStatus = saved
	s.setPresence(me, "Me", model.Online, "🍔 Lunch", 0)
	if got := s.Me().Status; got.Text != "Lunch" || !got.Until.IsZero() {
		t.Fatalf("a status set elsewhere was overwritten: %+v", got)
	}
}
