package matrix

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"maunium.net/go/mautrix"

	"slopement/model"
)

// A fake homeserver that records each request's path and body, and can
// refuse them all.
type recordServer struct {
	mu     sync.Mutex
	reqs   []string
	bodies []string
	refuse bool
}

func (f *recordServer) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
	f.bodies = append(f.bodies, string(body))
	refuse := f.refuse
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if refuse {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN","error":"You do not have permission"}`))
		return
	}
	_, _ = w.Write([]byte(`{"event_id":"$ok"}`))
}

func (f *recordServer) find(substr string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.reqs {
		if strings.Contains(r, substr) {
			return f.bodies[i], true
		}
	}
	return "", false
}

// findPut is the body of the first PUT whose path holds substr (the pin
// list is also read with a GET, which has no body).
func (f *recordServer) findPut(substr string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.reqs {
		if strings.HasPrefix(r, "PUT ") && strings.Contains(r, substr) {
			return f.bodies[i], true
		}
	}
	return "", false
}

func actionSource(t *testing.T, fake *recordServer) (*Source, *room, func()) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	s, _ := testSynced()
	cli, err := mautrix.NewClient(srv.URL, "@me:example.org", "token")
	if err != nil {
		t.Fatal(err)
	}
	s.cli = cli
	r := s.roomOf("!a")
	r.appendEvent(model.Event{ID: "$mine", Sender: "@me:example.org", Kind: model.EventText, Body: "tyop", Time: at(1)}, "You", true)
	r.appendEvent(model.Event{ID: "$other", Sender: "@kai:example.org", Kind: model.EventText, Body: "hello", Time: at(2)}, "kai", false)
	return s, r, srv.Close
}

func queuedActionSource(t *testing.T, fake *recordServer) (*Source, *room, <-chan func()) {
	t.Helper()
	s, r, closeServer := actionSource(t, fake)
	t.Cleanup(closeServer)
	updates := make(chan func(), 8)
	s.SetUpdate(func(fn func()) { updates <- fn })
	return s, r, updates
}

// Edit shows at once and goes as a replacement of the message; Delete takes
// the message out at once; Pin writes the room's pinned list.
func TestMessageActions(t *testing.T) {
	fake := &recordServer{}
	s, r, updates := queuedActionSource(t, fake)

	s.Edit("!a", "$mine", "typo")
	if e := s.Timeline("!a")[0]; e.Body != "typo" || !e.Edited {
		t.Fatalf("not edited at once: %+v", e)
	}
	applyPowerUpdate(t, updates) // edit accepted
	body, _ := fake.find("/send/m.room.message/")
	var edit map[string]any
	_ = json.Unmarshal([]byte(body), &edit)
	rel, _ := edit["m.relates_to"].(map[string]any)
	newc, _ := edit["m.new_content"].(map[string]any)
	if edit["body"] != "* typo" || rel["rel_type"] != "m.replace" || rel["event_id"] != "$mine" || newc["body"] != "typo" {
		t.Fatalf("edit event = %s", body)
	}

	s.Pin("!a", "$other", true)
	if !s.IsPinned("!a", "$other") || len(s.Pinned("!a")) != 1 {
		t.Fatal("not pinned at once")
	}
	applyPowerUpdate(t, updates) // first pin write completed
	applyPowerUpdate(t, updates) // ordinary pin worker found the held message
	pin, _ := fake.findPut("m.room.pinned_events")
	if !strings.Contains(pin, `"$other"`) {
		t.Fatalf("pinned content = %s", pin)
	}
	s.Pin("!a", "$other", false)
	if s.IsPinned("!a", "$other") {
		t.Fatal("still pinned")
	}

	s.Redact("!a", "$other")
	if es := s.Timeline("!a"); len(es) != 1 || es[0].ID != "$mine" {
		t.Fatal("the deleted message is still shown")
	}
	applyPowerUpdate(t, updates) // unpin and redaction completed, in either order
	applyPowerUpdate(t, updates)
	if r.indexOf("$other") >= 0 {
		t.Fatal("accepted redaction did not drop the message")
	}
}

// A refused action says so in the room, quietly, in a line that is never
// stored.
func TestActionFailureIsSaidInTheRoom(t *testing.T) {
	fake := &recordServer{refuse: true}
	s, r, updates := queuedActionSource(t, fake)

	s.Pin("!a", "$other", true)
	applyPowerUpdate(t, updates) // failed pin write
	applyPowerUpdate(t, updates) // its notice
	found := false
	for _, e := range r.events {
		if e.Kind == model.EventSystem && strings.Contains(e.Body, "Could not change the pins") {
			found = true
		}
	}
	if !found {
		t.Fatal("pin failure was not shown")
	}
	for _, e := range r.record().Events {
		if e.Kind == model.EventSystem {
			t.Fatal("a notice was stored")
		}
	}
}
