package matrix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"maunium.net/go/mautrix"

	"slopement/model"
)

func TestRemoteDirectoryAndDomainlessRoomJoin(t *testing.T) {
	const server, roomID = "Example.ORG:8448", "!aBc_dEf-01"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/_matrix/client/v3/publicRooms" && r.URL.Query().Get("server") == server:
			var req mautrix.ReqPublicRooms
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Filter == nil || req.Filter.GenericSearchTerm != "books" {
				t.Errorf("invalid directory request: %+v, %v", req, err)
			}
			_, _ = w.Write([]byte(`{"chunk":[{"room_id":"!aBc_dEf-01","name":"Book club","num_joined_members":9}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/_matrix/client/v3/join/"+roomID && r.URL.Query().Get("via") == server:
			_, _ = w.Write([]byte(`{"room_id":"!aBc_dEf-01"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"errcode":"M_NOT_FOUND"}`))
		}
	}))
	defer srv.Close()
	s, _ := testSynced()
	var ui sync.Mutex
	s.SetUpdate(func(fn func()) {
		ui.Lock()
		defer ui.Unlock()
		fn()
	})
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	rooms := make(chan []model.PublicRoom, 1)
	s.PublicRooms("books", server, func(got []model.PublicRoom, err string) {
		if err != "" {
			t.Error(err)
		}
		rooms <- got
	})
	select {
	case got := <-rooms:
		if len(got) != 1 || got[0].ID != roomID {
			t.Fatalf("remote rooms: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no directory response")
	}
	done := make(chan result, 1)
	ui.Lock()
	s.JoinRoom("matrix:roomid/aBc_dEf-01?via=Example.ORG%3A8448", func(room, err string) { done <- result{room, err} })
	ui.Unlock()
	if got := wait(t, done); got.err != "" || got.room != roomID {
		t.Fatalf("federated join: %+v", got)
	}
}
