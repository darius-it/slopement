package matrix

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/crypto/canonicaljson"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

var rtcKeyEventType = event.Type{Type: "m.rtc.encryption_key", Class: event.ToDeviceEventType}

// rtcKeyBinding comes from the active slot's resolved, decrypted membership,
// never an untrusted key event. The caller must check that the membership is
// live, not forwarded, and still current before installing the returned key.
type rtcKeyBinding struct {
	room   id.RoomID
	member string
	device id.Device
	until  time.Time
}

type rtcKeyContent struct {
	Room     id.RoomID          `json:"room_id"`
	Member   string             `json:"member_id"`
	MediaKey rtcMediaKeyContent `json:"media_key"`
}

type rtcMediaKeyContent struct {
	Index *uint8 `json:"index"`
	Key   string `json:"key"`
}

type rtcMediaKey struct {
	index uint8
	key   []byte
}

// rtcLiveKitIdentity is the pseudonymous MSC4195 identity, not a raw MXID or
// a LiveKit participant ID supplied by a server or in a member's content.
func rtcLiveKitIdentity(sender id.UserID, member string) (string, error) {
	canonical, err := canonicaljson.Marshal([2]string{sender.String(), member})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(canonical)
	return base64.RawStdEncoding.EncodeToString(digest[:]), nil
}

// receiveRTCKey takes only an event from mautrix's Olm handler. Match the
// device to the supplied active membership and check its trust again using
// the current store, not the snapshot at the time of event decryption.
func receiveRTCKey(ctx context.Context, mach *crypto.OlmMachine, expected rtcKeyBinding, msg *crypto.DecryptedOlmEvent, now time.Time) (rtcMediaKey, bool) {
	peer := expected.device
	if mach == nil || ctx.Err() != nil || expected.room == "" || expected.member == "" ||
		peer.UserID == "" || peer.DeviceID == "" || peer.IdentityKey == "" || peer.SigningKey == "" ||
		msg == nil || msg.Source == nil || msg.Source.Type != event.ToDeviceEncrypted || msg.Type != rtcKeyEventType ||
		msg.Source.Sender != peer.UserID || msg.Sender != peer.UserID || msg.SenderKey != peer.IdentityKey || msg.Keys.Ed25519 != peer.SigningKey ||
		!rtcSameDevice(msg.SenderDevice, peer) {
		return rtcMediaKey{}, false
	}
	own := mach.OwnIdentity()
	if msg.Recipient != own.UserID || msg.RecipientKeys.Ed25519 != own.SigningKey {
		return rtcMediaKey{}, false
	}
	var content rtcKeyContent
	if !rtcDecodeContent(msg.Content.VeryRaw, &content) ||
		content.Room != expected.room || content.Member != expected.member || content.MediaKey.Index == nil {
		return rtcMediaKey{}, false
	}
	if !expected.authorized(ctx, mach, now) {
		return rtcMediaKey{}, false
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(content.MediaKey.Key)
	if err != nil || len(key) < 32 || base64.RawStdEncoding.EncodeToString(key) != content.MediaKey.Key {
		clear(key)
		return rtcMediaKey{}, false
	}
	return rtcMediaKey{index: *content.MediaKey.Index, key: key}, true
}

func rtcSameDevice(got *id.Device, expected id.Device) bool {
	return got != nil && !got.Deleted && got.UserID == expected.UserID && got.DeviceID == expected.DeviceID &&
		got.IdentityKey == expected.IdentityKey && got.SigningKey == expected.SigningKey
}
