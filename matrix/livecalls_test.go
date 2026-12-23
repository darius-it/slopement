package matrix

import (
	"reflect"
	"testing"

	"slopement/model"
)

func TestLiveCallSourceDoesNotExposeAWidgetBackend(t *testing.T) {
	source := reflect.TypeFor[*Source]()
	for _, method := range []string{"CallSupport", "CallBackend", "CallIdentity", "WatchCall"} {
		if _, ok := source.MethodByName(method); ok {
			t.Errorf("the production source exposes %s", method)
		}
	}
	if _, ok := any((*Source)(nil)).(model.CallPreviewer); ok {
		t.Fatal("the production source opted into the call simulation")
	}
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
