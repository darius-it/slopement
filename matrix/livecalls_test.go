package matrix

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"maunium.net/go/mautrix"

	"slopement/model"
)

func TestLiveCallSourceDoesNotExposeAWidgetBackend(t *testing.T) {
	s, _ := testSynced()
	cli, err := mautrix.NewClient("https://homeserver.invalid", "@me:homeserver.invalid", "test")
	if err != nil {
		t.Fatal(err)
	}
	cli.Client = &http.Client{Transport: rejectCallHTTP{t}}
	s.cli = cli
	if b := s.CallBackend("!room:homeserver.invalid"); b != nil {
		t.Fatal("the production source exposed a backend that can request call credentials")
	}
	if got := s.CallIdentity(); got != (model.CallIdentity{}) {
		t.Fatal("the production source exposed a widget identity")
	}
	if support, err := s.CallSupport(context.Background()); support != (model.CallSupport{}) || err == nil {
		t.Fatalf("disabled source reported support: %+v, %v", support, err)
	}
	defer s.WatchCall("!room:homeserver.invalid", func(bool, json.RawMessage) {})()
	if len(s.callWatch) != 0 {
		t.Fatal("the production source registered a live widget watch")
	}
}

type rejectCallHTTP struct{ t *testing.T }

func (r rejectCallHTTP) RoundTrip(*http.Request) (*http.Response, error) {
	r.t.Fatal("disabled calls contacted the homeserver")
	panic("unreachable")
}

func TestDisabledCallsKeepTimelineWithoutRinging(t *testing.T) {
	s, _ := testSynced()
	r := s.roomOf("!dm")
	r.dm = true
	s.notify = func(model.Notice) { t.Error("disabled calls emitted an incoming-call notification") }
	s.onCallNotification(nil, callNote("!dm", "$start", "@kai:x", "ring", 0))
	if len(r.events) != 1 || r.events[0].ID != "$start" || r.events[0].Call == nil {
		t.Fatal("incoming call event did not remain in the chat timeline")
	}
}
