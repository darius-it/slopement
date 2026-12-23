package matrix

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// Exercise the real sync and crypto helper with two disposable devices, not
// a stub decrypter: the Olm room key must arrive before the Megolm message in
// the same sync. The fixture transport never opens a socket.
func TestSyncDecryptsChatWithToDeviceRoomKey(t *testing.T) {
	t.Cleanup(Isolate(t.TempDir()))
	ctx := context.Background()
	const (
		alice id.UserID = "@alice:example.invalid"
		bob   id.UserID = "@bob:example.invalid"
		room  id.RoomID = "!chat:example.invalid"
		text            = "Encrypted chat still works"
	)
	server := &cryptoSyncFixture{
		keys: map[id.UserID]map[id.DeviceID]mautrix.DeviceKeys{},
		otks: map[id.UserID]map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey{},
	}
	open := func(user id.UserID, device id.DeviceID) (*Source, *mautrix.Client) {
		t.Helper()
		acc, err := Open(ctx, user, device)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = acc.Close() })
		cli, err := mautrix.NewClient("https://matrix.example.invalid", user, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		cli.DeviceID, cli.Client = device, &http.Client{Transport: server}
		src, err := NewSynced(ctx, acc, cli)
		if err != nil {
			t.Fatal(err)
		}
		// The test drives the sync on one goroutine. Do not dispatch the
		// asynchronous cache timer inline on that timer's own goroutine.
		src.cache = nil
		src.SetUpdate(func(fn func()) { fn() })
		return src, cli
	}
	sender, _ := open(alice, "ALICE")
	receiver, rc := open(bob, "BOB")
	if err := sender.acc.State.SetEncryptionEvent(ctx, room, &event.EncryptionEventContent{Algorithm: id.AlgorithmMegolmV1}); err != nil {
		t.Fatal(err)
	}
	mach := sender.helper.Machine()
	if err := mach.ShareGroupSession(ctx, room, []id.UserID{bob}); err != nil {
		t.Fatal(err)
	}
	key := server.pending[bob][rc.DeviceID]
	if key == nil || key.Raw["algorithm"] != string(id.AlgorithmOlmV1) {
		t.Fatal("sender did not deliver an encrypted room key")
	}
	encrypted := func(eid id.EventID, typ event.Type, content any) *event.Event {
		t.Helper()
		enc, err := mach.EncryptMegolmEvent(ctx, room, typ, content)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(enc)
		if err != nil {
			t.Fatal(err)
		}
		return &event.Event{ID: eid, Sender: alice, Type: event.EventEncrypted, Content: event.Content{VeryRaw: raw}}
	}
	joined := &mautrix.SyncJoinedRoom{}
	joined.State.Events = []*event.Event{memberEvent("m.rtc.member", "_@alice:example.invalid_ALICE", alice.String(), `{"slot_id":"fixture"}`)}
	joined.Timeline.Events = []*event.Event{
		encrypted("$encrypted", event.EventMessage, &event.MessageEventContent{MsgType: event.MsgText, Body: text}),
		encrypted("$ring", rtcNotificationTypes[0], map[string]string{"notification_type": "ring"}),
		memberEvent("m.rtc.member", "_@alice:example.invalid_ALICE", alice.String(), `{}`),
	}
	receiver.notify = func(n model.Notice) {
		if n.Event == "$ring" {
			t.Error("encrypted call history emitted an incoming-call notification")
		}
	}
	resp := &mautrix.RespSync{
		NextBatch:      "next",
		DeviceOTKCount: mautrix.OTKCount{SignedCurve25519: 50},
		ToDevice:       mautrix.SyncEventsList{Events: []*event.Event{{Sender: alice, Type: event.ToDeviceEncrypted, Content: *key}}},
		Rooms:          mautrix.RespSyncRooms{Join: map[id.RoomID]*mautrix.SyncJoinedRoom{room: joined}},
	}
	if err := rc.Syncer.ProcessResponse(ctx, resp, "previous"); err != nil {
		t.Fatal(err)
	}
	timeline := receiver.Timeline(room.String())
	if len(timeline) != 3 || timeline[0].Body != text {
		t.Fatal("the incoming Olm key did not unlock the Megolm message in the same sync")
	}
	if timeline[1].ID != "$ring" || timeline[1].Call == nil || timeline[2].Call == nil || !timeline[2].Call.Ended {
		t.Fatal("sync did not preserve the encrypted call history and its end line")
	}
	if len(resp.ToDevice.Events) != 1 {
		t.Fatal("an app-side sync hook removed the encrypted to-device event")
	}
}

// Just the key upload, lookup, claim and delivery used by the two devices.
// The test calls the clients serially; no server goroutine shares this state.
type cryptoSyncFixture struct {
	keys    map[id.UserID]map[id.DeviceID]mautrix.DeviceKeys
	otks    map[id.UserID]map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey
	pending map[id.UserID]map[id.DeviceID]*event.Content
}

func (s *cryptoSyncFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	var out any
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/keys/upload"):
		var req mautrix.ReqUploadKeys
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		if dk := req.DeviceKeys; dk != nil {
			s.keys[dk.UserID] = map[id.DeviceID]mautrix.DeviceKeys{dk.DeviceID: *dk}
			s.otks[dk.UserID] = map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey{dk.DeviceID: req.OneTimeKeys}
		}
		out = mautrix.RespUploadKeys{OneTimeKeyCounts: mautrix.OTKCount{SignedCurve25519: 50}}
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/keys/query"):
		var req mautrix.ReqQueryKeys
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		keys := map[id.UserID]map[id.DeviceID]mautrix.DeviceKeys{}
		for u := range req.DeviceKeys {
			if list, ok := s.keys[u]; ok {
				keys[u] = list
			}
		}
		out = mautrix.RespQueryKeys{DeviceKeys: keys}
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/keys/claim"):
		var req mautrix.ReqClaimKeys
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		keys := map[id.UserID]map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey{}
		for u, devices := range req.OneTimeKeys {
			keys[u] = map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey{}
			for d := range devices {
				for k, v := range s.otks[u][d] {
					keys[u][d] = map[id.KeyID]mautrix.OneTimeKey{k: v}
					delete(s.otks[u][d], k)
					break
				}
			}
		}
		out = mautrix.RespClaimKeys{OneTimeKeys: keys}
	case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/sendToDevice/m.room.encrypted/"):
		var req mautrix.ReqSendToDevice
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		s.pending = req.Messages
		out = mautrix.RespSendToDevice{}
	default:
		return nil, fmt.Errorf("unexpected fixture request: %s %s", r.Method, r.URL.Path)
	}
	body, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
}
