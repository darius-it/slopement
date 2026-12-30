package matrix

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func TestRTCLiveKitParticipantIdentity(t *testing.T) {
	// Published MSC4195 hash-derivation vector, not a Slopement wire format.
	got, err := rtcLiveKitIdentity("@alice:example.com", "memberABC")
	if err != nil || got != "M3VnsLXrkbxIDINXO64u8PZzFyD9ZYFiQULR2dshWYs" {
		t.Fatalf("identity disagrees with MSC4195: %q (%v)", got, err)
	}
	other, err := rtcLiveKitIdentity("@bob:example.com", "memberABC")
	if err != nil || other == "" || other == got {
		t.Fatal("the same member ID must not identify another user")
	}
}

func TestRTCKeyRequiresVerifiedMemberDevice(t *testing.T) {
	t.Cleanup(Isolate(t.TempDir()))
	ctx := t.Context()
	server := &cryptoSyncFixture{
		keys: map[id.UserID]map[id.DeviceID]mautrix.DeviceKeys{},
		otks: map[id.UserID]map[id.DeviceID]map[id.KeyID]mautrix.OneTimeKey{},
	}
	open := func(user id.UserID, device id.DeviceID) *crypto.OlmMachine {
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
		return src.helper.Machine()
	}
	sender := open("@alice:example.invalid", "A")
	receiver := open("@bob:example.invalid", "B")
	peer := *sender.OwnIdentity()
	me := receiver.OwnIdentity()
	setTrust := func(trust id.TrustState) {
		t.Helper()
		peer.Trust = trust
		if err := receiver.CryptoStore.PutDevices(ctx, peer.UserID, map[id.DeviceID]*id.Device{peer.DeviceID: &peer}); err != nil {
			t.Fatal(err)
		}
	}
	setTrust(id.TrustStateVerified)
	const room = id.RoomID("!call:example.invalid")
	const member = "memberABC"
	now := time.Now()
	state := receiver.Client.StateStore
	if err := state.SetEncryptionEvent(ctx, room, &event.EncryptionEventContent{Algorithm: id.AlgorithmMegolmV1}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []id.UserID{peer.UserID, me.UserID} {
		if err := state.SetMembership(ctx, room, who, event.MembershipJoin); err != nil {
			t.Fatal(err)
		}
	}
	if err := sender.ShareGroupSession(ctx, room, []id.UserID{me.UserID}); err != nil {
		t.Fatal(err)
	}
	roomKey := server.pending[me.UserID][me.DeviceID]
	if roomKey == nil {
		t.Fatal("missing encrypted room key")
	}
	outer := &event.Event{Type: event.ToDeviceEncrypted, Sender: peer.UserID, Content: *roomKey}
	if err := outer.Content.ParseRaw(outer.Type); err != nil {
		t.Fatal(err)
	}
	receiver.HandleEncryptedEvent(ctx, outer)
	received := rtcTestMember(t, sender, receiver, room, member, now)
	slot := &event.Event{
		RoomID: room, StateKey: new("m.call#room"), Type: event.Type{Type: "m.rtc.slot", Class: event.StateEventType},
		Content: event.Content{VeryRaw: json.RawMessage(`{"status":"open","application":{"type":"m.call"},"encryption":{"type":"m.per_member"}}`)},
	}
	binding, ok := bindRTCMember(ctx, receiver, slot, received.outer, received.inner, now, now)
	if !ok || binding.device.DeviceID != peer.DeviceID {
		t.Fatal("verified, current MatrixRTC member did not authorize an exact device")
	}
	secret := bytes.Repeat([]byte{0x42}, 32)
	key := rtcKeyContent{Room: room, Member: member, MediaKey: rtcMediaKeyContent{Index: new(uint8), Key: base64.RawStdEncoding.EncodeToString(secret)}}
	send := func(content any) *crypto.DecryptedOlmEvent {
		t.Helper()
		if err := sender.SendEncryptedToDevice(ctx, me, rtcKeyEventType, event.Content{Parsed: content}); err != nil {
			t.Fatal(err)
		}
		c := server.pending[me.UserID][me.DeviceID]
		if c == nil || len(server.pending) != 1 || len(server.pending[me.UserID]) != 1 {
			t.Fatal("expected encrypted event for exactly the receiver")
		}
		e := &event.Event{Type: event.ToDeviceEncrypted, Sender: peer.UserID, Content: *c}
		if err := e.Content.ParseRaw(e.Type); err != nil {
			t.Fatal(err)
		}
		if got := receiver.HandleEncryptedEvent(ctx, e); got != nil {
			return got
		}
		t.Fatal("SDK did not decrypt the standard RTC key event")
		return nil
	}
	decoded := send(key)
	if got, ok := receiveRTCKey(ctx, receiver, binding, decoded, now); !ok || got.index != 0 || !bytes.Equal(got.key, secret) {
		t.Fatal("verified recipient did not obtain the standard MatrixRTC media key")
	}
	t.Run("wrong room, member or device", func(t *testing.T) {
		for _, wrong := range []rtcKeyBinding{
			{room: "!elsewhere:example.invalid", member: member, device: peer, until: binding.until},
			{room: room, member: "different", device: peer, until: binding.until},
			{room: room, member: member, device: *me, until: binding.until},
		} {
			if _, ok := receiveRTCKey(ctx, receiver, wrong, decoded, now); ok {
				t.Fatal("accepted a key for a different membership")
			}
		}
	})
	t.Run("verification revoked after decryption", func(t *testing.T) {
		for _, trust := range []id.TrustState{id.TrustStateBlacklisted, id.TrustStateCrossSignedTOFU} {
			setTrust(trust)
			if _, ok := receiveRTCKey(ctx, receiver, binding, decoded, now); ok {
				t.Fatal("accepted a key after verification was lost")
			}
		}
		setTrust(id.TrustStateVerified)
	})
	t.Run("missing index, short, padded and ambiguous values", func(t *testing.T) {
		for _, bad := range []func(*rtcKeyContent){
			func(v *rtcKeyContent) { v.MediaKey.Index = nil },
			func(v *rtcKeyContent) { v.MediaKey.Key = base64.RawStdEncoding.EncodeToString(secret[:16]) },
			func(v *rtcKeyContent) { v.MediaKey.Key = base64.StdEncoding.EncodeToString(secret) },
			func(v *rtcKeyContent) { v.MediaKey.Key += "\n" },
		} {
			invalid := key
			bad(&invalid)
			if _, ok := receiveRTCKey(ctx, receiver, binding, send(invalid), now); ok {
				t.Fatal("accepted invalid media-key fields")
			}
		}
		raw := json.RawMessage(`{"room_id":"!old:example.invalid","room_id":"!call:example.invalid","member_id":"memberABC","media_key":{"index":0,"key":"` + key.MediaKey.Key + `"}}`)
		if _, ok := receiveRTCKey(ctx, receiver, binding, send(raw), now); ok {
			t.Fatal("accepted duplicate content fields")
		}
	})
	t.Run("no envelope means no key", func(t *testing.T) {
		withoutEnvelope := *decoded
		withoutEnvelope.Source = nil
		if _, ok := receiveRTCKey(ctx, receiver, binding, &withoutEnvelope, now); ok {
			t.Fatal("accepted an event without an Olm envelope")
		}
	})
	t.Run("no sticky lifetime or wrong slot or crypto metadata", func(t *testing.T) {
		for _, alter := range []func(slot, outer, inner *event.Event){
			func(slot, _, _ *event.Event) { slot.StateKey = new("m.call#different") },
			func(slot, _, _ *event.Event) { slot.Content.VeryRaw = json.RawMessage(`{"status":"closed"}`) },
			func(_, outer, _ *event.Event) { outer.Unsigned.StickyDurationTTL.Duration = 0 },
			func(_, _, inner *event.Event) { inner.Mautrix.ForwardedKeys = true },
			func(_, _, inner *event.Event) { inner.Mautrix.EventSource |= sourceHistory },
			func(_, _, inner *event.Event) { inner.Mautrix.WasEncrypted = false },
			func(_, outer, _ *event.Event) { outer.Sender = me.UserID },
		} {
			wrongSlot, wrongOuter, wrongInner := *slot, *received.outer, *received.inner
			alter(&wrongSlot, &wrongOuter, &wrongInner)
			if _, ok := bindRTCMember(ctx, receiver, &wrongSlot, &wrongOuter, &wrongInner, now, now); ok {
				t.Fatal("invalid membership authorized a media key")
			}
		}
	})
	t.Run("expiry uses receipt time and server remaining lifetime", func(t *testing.T) {
		if !binding.until.Equal(now.Add(time.Second)) {
			t.Fatalf("wrong expiry: %v", binding.until.Sub(now))
		}
		if _, ok := bindRTCMember(ctx, receiver, slot, received.outer, received.inner, now, binding.until); ok {
			t.Fatal("expired membership was rebound")
		}
		if _, ok := receiveRTCKey(ctx, receiver, binding, decoded, binding.until); ok {
			t.Fatal("accepted a key after membership expired")
		}
	})
	t.Run("room leave revokes an already bound peer", func(t *testing.T) {
		if err := state.SetMembership(ctx, room, peer.UserID, event.MembershipLeave); err != nil {
			t.Fatal(err)
		}
		if _, ok := receiveRTCKey(ctx, receiver, binding, decoded, now); ok {
			t.Fatal("accepted a key from someone who left the room")
		}
	})
}

type rtcTestEvents struct{ outer, inner *event.Event }

func rtcTestMember(t *testing.T, sender, receiver *crypto.OlmMachine, room id.RoomID, member string, at time.Time) rtcTestEvents {
	t.Helper()
	typ := event.Type{Type: "m.rtc.member", Class: event.MessageEventType}
	content := map[string]any{
		"slot_id": "m.call#room", "sticky_key": member,
		"member":      map[string]string{"id": member, "membership": "join"},
		"application": map[string]string{"type": "m.call", "intent": "m.audio"},
	}
	ciphertext, err := sender.EncryptMegolmEvent(t.Context(), room, typ, content)
	if err != nil {
		t.Fatal(err)
	}
	outer := &event.Event{
		RoomID: room, ID: "$member", Type: event.EventEncrypted, Sender: sender.OwnIdentity().UserID,
		Timestamp: at.Add(-time.Minute).UnixMilli(), Content: event.Content{Parsed: ciphertext},
		Mautrix: event.MautrixInfo{EventSource: event.SourceJoin | event.SourceSticky, ReceivedAt: at},
		Sticky:  &event.Sticky{},
	}
	outer.Sticky.Duration.Duration = time.Hour
	outer.Unsigned.StickyDurationTTL.Duration = time.Second
	inner, err := receiver.DecryptMegolmEvent(t.Context(), outer)
	if err != nil {
		t.Fatal(err)
	}
	return rtcTestEvents{outer, inner}
}
