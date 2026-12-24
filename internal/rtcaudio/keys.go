// Package rtcaudio carries encrypted Opus over LiveKit for one MatrixRTC call.
// It neither authenticates Matrix events nor obtains SFU credentials. The
// Matrix caller must provide exact, current membership and device bindings
// from authenticated state and pass media keys only from verified Olm events.
package rtcaudio

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"time"
	"unicode/utf8"

	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/livekit/server-sdk-go/v2/e2ee/types"
)

var (
	ErrClosed   = errors.New("RTC audio session closed")
	ErrNotReady = errors.New("RTC audio is not ready")
	ErrMember   = errors.New("RTC membership not authorized")
	ErrEpoch    = errors.New("RTC media key epoch rejected")
	ErrKey      = errors.New("invalid RTC media key")
	ErrLimit    = errors.New("RTC audio resource limit")
)

const (
	// Limit includes tombstones so a delayed authorization cannot silently
	// become valid again. Create a new call session if the budget is exhausted.
	maxMembers        = 32
	maxTransmitEpochs = 2048 // bounded, includes potentially distributed staged epochs
	maxIDBytes        = 1024
	// Keep the outgoing GCM frame inside the SDK's 1200-byte RTP budget.
	maxSendOpus = 1100
	// One authenticated Opus packet, not an arbitrary input to the codec.
	maxReceiveOpus = 1276
	gcmOverhead    = 16 + lksdk.LIVEKIT_IV_LENGTH + 2
	maxEnvelope    = maxReceiveOpus + gcmOverhead
	receiveGrace   = 10 * time.Second
)

// Call binds the Matrix room/slot to the exact provisioned LiveKit room name.
// This type is descriptive, not evidence of authorization.
type Call struct {
	RoomID, Slot, SFURoom string
}

// Member names one authenticated Matrix membership and its provisioned SFU
// identity. User/device alone are insufficient: Membership must identify
// this particular join, not the device or its reusable state key.
type Member struct {
	Call                               Call
	User, Device, Membership, Identity string
}

func (m Member) valid() bool {
	for _, s := range []string{m.Call.RoomID, m.Call.Slot, m.Call.SFURoom, m.User, m.Device, m.Membership, m.Identity} {
		if s == "" || len(s) > maxIDBytes || !utf8.ValidString(s) {
			return false
		}
	}
	return true
}

// fixedKey is the SDK's KeyProvider, not an implementation of the KDF,
// cipher, or frame format. Each epoch owns a fresh SDK cryptor and provider;
// an SDK cache cannot keep a second retired KID reachable through it.
type fixedKey struct {
	kid byte
	key [lksdk.LIVEKIT_KEY_SIZE_BYTES]byte
}

func (k *fixedKey) CurrentKeyIndex() uint32 { return uint32(k.kid) }

func (k *fixedKey) GetKey(index uint32) ([]byte, error) {
	if index != uint32(k.kid) {
		return nil, ErrKey
	}
	return k.key[:], nil
}

type epochKey struct {
	fixedKey
	epoch     uint64
	notBefore time.Time
	retireAt  time.Time
	encryptor types.FrameEncryptor
	decryptor types.FrameDecryptor
}

func derive(epoch uint64, kid byte, material []byte) (*epochKey, error) {
	// Support the verified 32-byte MatrixRTC and legacy 16-byte inputs only;
	// pass the entire decoded input to the SDK's HKDF, not a truncated key.
	if len(material) != 32 && len(material) != 16 {
		return nil, ErrKey
	}
	key, err := lksdk.DeriveKeyFromBytes(material)
	if err != nil {
		return nil, ErrKey
	}
	e := &epochKey{epoch: epoch, fixedKey: fixedKey{kid: kid}}
	copy(e.key[:], key)
	clear(key)
	return e, nil
}

func (e *epochKey) clear() {
	if e != nil {
		clear(e.key[:])
		// The SDK/Go don't expose zeroization of expanded cipher state.
		e.encryptor, e.decryptor = nil, nil
	}
}

func (e *epochKey) sameMaterial(other *epochKey) bool {
	return other != nil && subtle.ConstantTimeCompare(e.key[:], other.key[:]) == 1
}

type peerKeys struct {
	member            Member
	current, previous *epochKey
	sid               string
	reading, revoked  bool
}

func (p *peerKeys) expire(now time.Time) {
	if p.previous != nil && !now.Before(p.previous.retireAt) {
		p.previous.clear()
		p.previous = nil
	}
}

func (p *peerKeys) clear() {
	p.current.clear()
	p.previous.clear()
	p.current, p.previous = nil, nil
}

// decrypt checks only the supported SDK envelope, not the authenticity of
// the clear Opus TOC. Only the SDK's GCM success can authorize plaintext.
func (p *peerKeys) decrypt(packet, sif []byte) []byte {
	if len(packet) <= 1+gcmOverhead || len(packet) > maxEnvelope ||
		packet[len(packet)-2] != lksdk.LIVEKIT_IV_LENGTH || (len(sif) != 0 && bytes.HasSuffix(packet, sif)) {
		return nil
	}
	kid := packet[len(packet)-1]
	for _, key := range [...]*epochKey{p.current, p.previous} {
		if key != nil && key.kid == kid {
			plain, err := key.decryptor.DecryptFrame(packet)
			if err == nil && len(plain) > 1 && len(plain) <= maxReceiveOpus {
				return plain
			}
			return nil
		}
	}
	return nil
}

// All key operations, including calls into the SDK cryptors, are serialized
// by Session.mu. No SDK callback owns an epoch independent of this state.
type keyState struct {
	local      Member
	peers      map[string]*peerKeys
	tx, staged *epochKey
	txHigh     uint64
	txUsed     map[[sha256.Size]byte]struct{}
}

func newKeyState(local Member) (*keyState, error) {
	if !local.valid() {
		return nil, ErrMember
	}
	return &keyState{local: local, peers: make(map[string]*peerKeys), txUsed: make(map[[sha256.Size]byte]struct{})}, nil
}

func (k *keyState) authorize(member Member) error {
	if !member.valid() || member.Call != k.local.Call || member.Identity == k.local.Identity ||
		(member.User == k.local.User && member.Device == k.local.Device) {
		return ErrMember
	}
	if p := k.peers[member.Identity]; p != nil {
		if !p.revoked && p.member == member {
			return nil
		}
		return ErrMember
	}
	for _, p := range k.peers {
		if p.member.User == member.User && p.member.Device == member.Device &&
			(!p.revoked || p.member.Membership == member.Membership) {
			return ErrMember // do not relabel a membership or replace it without revocation
		}
	}
	if len(k.peers) == maxMembers {
		return ErrLimit
	}
	k.peers[member.Identity] = &peerKeys{member: member}
	return nil
}

func (k *keyState) peer(member Member) *peerKeys {
	p := k.peers[member.Identity]
	if p == nil || p.revoked || p.member != member {
		return nil
	}
	return p
}

func (k *keyState) revoke(member Member) error {
	p := k.peer(member)
	if p == nil {
		return ErrMember
	}
	p.revoked = true
	p.clear()
	k.clearTransmit() // the departing member may know both local epochs
	return nil
}

func (k *keyState) install(member Member, epoch uint64, kid byte, material []byte) error {
	p := k.peer(member)
	if p == nil {
		return ErrMember
	}
	now := time.Now()
	p.expire(now)
	if epoch == 0 || (p.current != nil && epoch < p.current.epoch) {
		return ErrEpoch
	}
	key, err := derive(epoch, kid, material)
	if err != nil {
		return err
	}
	if p.current != nil && (epoch == p.current.epoch || kid == p.current.kid) {
		ok := epoch == p.current.epoch && kid == p.current.kid && key.sameMaterial(p.current)
		key.clear()
		if ok {
			return nil // exact authenticated retransmission
		}
		return ErrEpoch
	}
	if key.sameMaterial(p.current) || key.sameMaterial(p.previous) || (p.previous != nil && kid == p.previous.kid) {
		key.clear()
		return ErrEpoch
	}
	// Filter SIF outside the SDK, against the exact current room trailer.
	key.decryptor, err = lksdk.NewFrameDecryptor(&key.fixedKey, lksdk.CodecOpus, nil)
	if err != nil {
		key.clear()
		return ErrKey
	}
	p.previous.clear()
	p.previous, p.current = p.current, key
	if p.previous != nil {
		p.previous.retireAt = now.Add(receiveGrace)
	}
	return nil
}

func (k *keyState) stage(epoch uint64, kid byte, material []byte, notBefore time.Time) error {
	if epoch <= k.txHigh || (k.tx != nil && k.tx.kid == kid) || notBefore.IsZero() {
		return ErrEpoch
	}
	if len(k.txUsed) == maxTransmitEpochs {
		return ErrLimit
	}
	key, err := derive(epoch, kid, material)
	if err != nil {
		return err
	}
	// Retain only a bounded fingerprint of high-entropy local material.
	// An aborted stage may already have been distributed, so it also counts.
	fingerprint := sha256.Sum256(key.key[:])
	if _, seen := k.txUsed[fingerprint]; seen {
		key.clear()
		return ErrEpoch
	}
	k.txUsed[fingerprint] = struct{}{}
	k.staged.clear()
	key.notBefore = notBefore
	k.staged, k.txHigh = key, epoch
	return nil
}

func (k *keyState) activate(epoch uint64, now time.Time) error {
	if k.staged == nil || k.staged.epoch != epoch {
		return ErrEpoch
	}
	if now.Before(k.staged.notBefore) {
		return ErrNotReady
	}
	enc, err := lksdk.NewFrameEncryptor(&k.staged.fixedKey, lksdk.CodecOpus)
	if err != nil {
		return ErrKey
	}
	k.tx.clear()
	k.tx, k.staged = k.staged, nil
	k.tx.encryptor = enc
	return nil
}

func (k *keyState) clearTransmit() {
	k.tx.clear()
	k.staged.clear()
	k.tx, k.staged = nil, nil
}

func (k *keyState) clear() {
	k.clearTransmit()
	clear(k.txUsed)
	for _, p := range k.peers {
		p.clear()
	}
	clear(k.peers)
}
