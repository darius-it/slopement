package app

import "testing"

func TestCallPreviewRequiresOptIn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	fixture := a.src
	room, _ := fixture.Room("!sync")

	a.src = &blockedCallSource{Source: fixture}
	a.joinCall(room)
	if a.inCall != "" || a.toast != unavailableCallCopy {
		t.Fatal("a source without explicit preview capability opened a call")
	}

	a.src = fixture
	a.joinCall(room)
	if a.inCall != room.ID || a.toast == unavailableCallCopy {
		t.Fatal("the mock could not open its local call preview")
	}
	a.Detach()
	if a.inCall != "" {
		t.Fatal("the preview survived account detach")
	}
}
