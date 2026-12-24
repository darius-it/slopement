package matrix

import (
	"context"
	json "encoding/json/v2"
	"time"

	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

const rtcCallSlotID = "m.call#room" // MSC4196

var (
	rtcSlotType   = event.Type{Type: "m.rtc.slot", Class: event.StateEventType}
	rtcMemberType = event.Type{Type: "m.rtc.member", Class: event.MessageEventType}
)

type rtcTypeField struct {
	Type string `json:"type"`
}

type rtcSlotContent struct {
	Status      string       `json:"status"`
	Application rtcTypeField `json:"application"`
	Encryption  rtcTypeField `json:"encryption"`
}

type rtcMemberContent struct {
	SlotID      string       `json:"slot_id"`
	StickyKey   string       `json:"sticky_key"`
	Application rtcTypeField `json:"application"`
	Member      struct {
		ID         string           `json:"id"`
		Membership event.Membership `json:"membership"`
	} `json:"member"`
}

// bindRTCMember checks one remote member of the already-resolved current
// slot. Pass the winning sticky event from live sync and its actual SDK
// decryption, never an independently relayed event or an event from cache.
// The owner still needs to discard the binding on replacement/slot close.
func bindRTCMember(ctx context.Context, mach *crypto.OlmMachine, slot, outer, inner *event.Event, received, now time.Time) (rtcKeyBinding, bool) {
	if mach == nil || ctx.Err() != nil || slot == nil || slot.Type != rtcSlotType || slot.GetStateKey() != rtcCallSlotID ||
		outer == nil || inner == nil || outer.Type != event.EventEncrypted || outer.StateKey != nil ||
		inner.Type != rtcMemberType || inner.StateKey != nil || outer.ID == "" || inner.ID != outer.ID ||
		outer.RoomID == "" || inner.RoomID != outer.RoomID || slot.RoomID != outer.RoomID || inner.Sender != outer.Sender ||
		outer.Unsigned.RedactedBecause != nil || slot.Unsigned.RedactedBecause != nil {
		return rtcKeyBinding{}, false
	}
	meta := inner.Mautrix
	source := meta.EventSource
	peer := meta.TrustSource
	const decryptedJoin = event.SourceJoin | event.SourceDecrypted
	if !meta.WasEncrypted || meta.ForwardedKeys || !rtcVerified(meta.TrustState) || source&sourceHistory != 0 || source&decryptedJoin != decryptedJoin ||
		source&(event.SourceSticky|event.SourceTimeline) == 0 || source&(event.SourceLeave|event.SourceInvite|event.SourceState) != 0 ||
		peer == nil || peer.UserID != inner.Sender || peer.DeviceID == "" || peer.IdentityKey == "" || peer.SigningKey == "" || peer.Deleted {
		return rtcKeyBinding{}, false
	}
	until, ok := rtcStickyUntil(outer, received, now)
	if !ok {
		return rtcKeyBinding{}, false
	}
	var slotData rtcSlotContent
	var member rtcMemberContent
	if !rtcDecodeContent(slot.Content.VeryRaw, &slotData) || slotData.Status != "open" || slotData.Application.Type != "m.call" || slotData.Encryption.Type != "m.per_member" ||
		!rtcDecodeContent(inner.Content.VeryRaw, &member) || member.SlotID != rtcCallSlotID || member.Application.Type != slotData.Application.Type ||
		member.Member.ID == "" || len(member.Member.ID) > 255 || member.StickyKey != member.Member.ID || member.Member.Membership != event.MembershipJoin {
		return rtcKeyBinding{}, false
	}
	binding := rtcKeyBinding{room: outer.RoomID, member: member.Member.ID, device: *peer, until: until}
	if !binding.authorized(ctx, mach, now) {
		return rtcKeyBinding{}, false
	}
	return binding, true
}

func rtcStickyUntil(outer *event.Event, received, now time.Time) (time.Time, bool) {
	// The pinned SDK only decodes the advertised MSC sticky fields. Stable
	// v1.20 needs a corresponding wire decoder before the app uses this
	// path. Never infer remaining lifetime from the sender's timestamp.
	remaining := outer.Unsigned.StickyDurationTTL.Duration
	duration := outer.Sticky.GetDuration()
	if remaining <= 0 || remaining > duration || received.IsZero() || received.After(now) {
		return time.Time{}, false
	}
	until := received.Add(remaining)
	return until, until.After(now)
}

func rtcDecodeContent(raw []byte, out any) bool {
	const maxRTCContent = 4096
	return len(raw) != 0 && len(raw) <= maxRTCContent && json.Unmarshal(raw, out) == nil
}

func (binding rtcKeyBinding) authorized(ctx context.Context, mach *crypto.OlmMachine, now time.Time) bool {
	if !binding.until.After(now) || ctx.Err() != nil || mach.Client == nil || mach.Client.StateStore == nil || mach.StateStore == nil {
		return false
	}
	state := mach.Client.StateStore
	enc, err := mach.StateStore.GetEncryptionEvent(ctx, binding.room)
	if err != nil || enc == nil || enc.Algorithm != id.AlgorithmMegolmV1 || !state.IsInRoom(ctx, binding.room, mach.Client.UserID) || !state.IsInRoom(ctx, binding.room, binding.device.UserID) {
		return false
	}
	current, err := mach.CryptoStore.GetDevice(ctx, binding.device.UserID, binding.device.DeviceID)
	if err != nil || !rtcSameDevice(current, binding.device) {
		return false
	}
	trust, err := mach.ResolveTrustContext(ctx, current)
	return err == nil && rtcVerified(trust) && ctx.Err() == nil
}

func rtcVerified(trust id.TrustState) bool {
	return trust == id.TrustStateCrossSignedVerified || trust == id.TrustStateVerified
}
