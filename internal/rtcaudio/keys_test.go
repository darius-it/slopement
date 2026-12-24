package rtcaudio

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	lksdk "github.com/livekit/server-sdk-go/v2"
)

var (
	fixtureCall = Call{RoomID: "!room:test.invalid", Slot: "m.call", SFURoom: "fixture-room"}
	alice       = Member{Call: fixtureCall, User: "@alice:test.invalid", Device: "ALICE", Membership: "a-session", Identity: "fixture-alice"}
	bob         = Member{Call: fixtureCall, User: "@bob:test.invalid", Device: "BOB", Membership: "b-session", Identity: "fixture-bob"}
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newKeys(t *testing.T) *keyState {
	t.Helper()
	k, err := newKeyState(alice)
	must(t, err)
	t.Cleanup(k.clear)
	return k
}

func material(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func TestTransmitStagingAndWrap(t *testing.T) {
	k := newKeys(t)
	future := time.Now().Add(time.Minute)
	must(t, k.stage(10, 255, material(1), future))
	if err := k.activate(10, future.Add(-time.Second)); !errors.Is(err, ErrNotReady) || k.tx != nil {
		t.Fatal("staged key became active before activation time")
	}
	must(t, k.activate(10, future))
	first := k.tx
	if err := k.stage(11, 255, material(2), future); !errors.Is(err, ErrEpoch) || first != k.tx {
		t.Fatal("allowed same-index replacement of active transmit epoch")
	}
	must(t, k.stage(11, 0, material(2), future))
	if first != k.tx {
		t.Fatal("staging changed active transmit epoch")
	}
	if err := k.activate(10, future); !errors.Is(err, ErrEpoch) {
		t.Fatal("stale activation was accepted")
	}
	must(t, k.activate(11, future))
	if k.tx.kid != 0 || first.key != [16]byte{} || first.encryptor != nil {
		t.Fatal("wrap did not retire old transmit key")
	}
}

func TestReceiveKeysRequireExactMemberAndDoNotOverwrite(t *testing.T) {
	k := newKeys(t)
	if err := k.install(bob, 1, 7, material(1)); !errors.Is(err, ErrMember) {
		t.Fatal("received key before authorization")
	}
	must(t, k.authorize(bob))
	wrongDevice := bob
	wrongDevice.Device = "OTHER"
	wrongRoom := bob
	wrongRoom.Call.RoomID = "!other:test.invalid"
	for _, wrong := range []Member{wrongDevice, wrongRoom} {
		if err := k.install(wrong, 1, 7, material(1)); !errors.Is(err, ErrMember) {
			t.Fatal("authorized a mismatched key sender")
		}
	}
	must(t, k.install(bob, 10, 255, material(1)))
	must(t, k.install(bob, 10, 255, material(1))) // retransmission
	if err := k.install(bob, 10, 255, material(2)); !errors.Is(err, ErrEpoch) {
		t.Fatal("same epoch overwrote key material")
	}
	must(t, k.install(bob, 11, 0, material(2)))
	if err := k.install(bob, 12, 0, material(3)); !errors.Is(err, ErrEpoch) {
		t.Fatal("new epoch overwrote a live receive index")
	}
	p := k.peers[bob.Identity]
	older := p.previous
	must(t, k.install(bob, 12, 1, material(3)))
	if p.current.kid != 1 || p.previous.kid != 0 || older.key != [16]byte{} || older.decryptor != nil {
		t.Fatal("receive window did not evict the third key")
	}
	if err := k.install(bob, 10, 255, material(1)); !errors.Is(err, ErrEpoch) {
		t.Fatal("retired receive key was restored")
	}
}

func TestRevocationRetiresBothDirections(t *testing.T) {
	k := newKeys(t)
	must(t, k.authorize(bob))
	must(t, k.install(bob, 1, 7, material(1)))
	now := time.Now()
	must(t, k.stage(10, 7, material(1), now))
	must(t, k.activate(10, now))
	must(t, k.stage(11, 8, material(2), now))
	rx, tx, staged := k.peers[bob.Identity].current, k.tx, k.staged
	must(t, k.revoke(bob))
	if rx.key != [16]byte{} || tx.key != [16]byte{} || staged.key != [16]byte{} || k.tx != nil || k.staged != nil {
		t.Fatal("revocation retained a key that was available to the departed member")
	}
	if err := k.authorize(bob); !errors.Is(err, ErrMember) {
		t.Fatal("delayed authorization restored a revoked membership")
	}
	if err := k.stage(11, 8, material(2), now); !errors.Is(err, ErrEpoch) {
		t.Fatal("revocation allowed a staged epoch to be restored")
	}
	if err := k.stage(12, 9, material(2), now); !errors.Is(err, ErrEpoch) {
		t.Fatal("revocation allowed previously distributed material in a fresh epoch")
	}
	rebound := bob
	rebound.Identity = "old-membership-new-identity"
	if err := k.authorize(rebound); !errors.Is(err, ErrMember) {
		t.Fatal("revoked membership was bound to a different identity")
	}
	rebound.Membership = "fresh-membership"
	must(t, k.authorize(rebound))
}

func TestOpusEnvelopeGuard(t *testing.T) {
	k := newKeys(t)
	must(t, k.authorize(bob))
	must(t, k.install(bob, 1, 7, material(1)))
	p := k.peers[bob.Identity]
	p.current.decryptor = neverDecrypt{t}
	for _, packet := range [][]byte{nil, {0xf8}, make([]byte, maxEnvelope+1), make([]byte, 32)} {
		if plain := p.decrypt(packet, nil); plain != nil {
			t.Fatal("malformed envelope produced audio")
		}
	}
	packet := make([]byte, 32)
	packet[len(packet)-2] = lksdk.LIVEKIT_IV_LENGTH
	packet[len(packet)-1] = 7
	if plain := p.decrypt(packet, packet[len(packet)-4:]); plain != nil {
		t.Fatal("server-injected frame produced audio")
	}
}

type neverDecrypt struct{ t *testing.T }

func (d neverDecrypt) DecryptFrame([]byte) ([]byte, error) {
	d.t.Fatal("invalid envelope reached a decryptor")
	return nil, nil
}

func TestDecryptChecksPeerAndRetiresExpiredEpoch(t *testing.T) {
	source, receiver := newKeys(t), newKeys(t)
	cara := bob
	cara.User, cara.Device, cara.Membership, cara.Identity = "@cara:test.invalid", "CARA", "c-session", "fixture-cara"
	plain := []byte{0xf8, 0xff, 0xfe} // an Opus silence frame, not a decoded payload here
	now := time.Now()
	must(t, source.stage(1, 7, material(9), now))
	must(t, source.activate(1, now))
	packet, err := source.tx.encryptor.EncryptFrame(plain)
	must(t, err)
	must(t, receiver.authorize(bob))
	must(t, receiver.authorize(cara))
	must(t, receiver.install(bob, 1, 7, material(9)))
	must(t, receiver.install(cara, 1, 7, material(8)))
	p := receiver.peer(bob)
	if got := receiver.peer(cara).decrypt(packet, nil); got != nil {
		t.Fatal("cross-peer playback at the same wire KID")
	}
	if got := p.decrypt(plain, nil); got != nil {
		t.Fatal("plaintext was accepted")
	}
	tampered := bytes.Clone(packet)
	tampered[0] ^= 1
	if got := p.decrypt(tampered, nil); got != nil {
		t.Fatal("unauthenticated TOC was accepted")
	}
	must(t, receiver.install(bob, 2, 8, material(10)))
	if got := p.decrypt(packet, nil); !bytes.Equal(got, plain) {
		t.Fatal("no grace period for the previous epoch")
	}
	previous := p.previous
	p.expire(previous.retireAt)
	if got := p.decrypt(packet, nil); got != nil || previous.key != [16]byte{} || previous.decryptor != nil {
		t.Fatal("expired key still permitted old playback")
	}
}

func TestRejectReusedMaterialWithDifferentLiveKID(t *testing.T) {
	k := newKeys(t)
	must(t, k.authorize(bob))
	must(t, k.install(bob, 1, 7, material(1)))
	if err := k.install(bob, 2, 8, material(1)); !errors.Is(err, ErrEpoch) {
		t.Fatal("allowed the same receive material to authenticate two live KIDs")
	}
	now := time.Now()
	must(t, k.stage(1, 7, material(1), now))
	must(t, k.activate(1, now))
	if err := k.stage(2, 8, material(1), now); !errors.Is(err, ErrEpoch) {
		t.Fatal("allowed a transmit rotation to reuse the same material")
	}
}

func TestReceiveGraceExpiresWithoutPackets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := New(alice)
		must(t, err)
		defer s.Close()
		must(t, s.Authorize(bob))
		must(t, s.InstallReceive(bob, 1, 7, material(1)))
		must(t, s.InstallReceive(bob, 2, 8, material(2)))
		s.mu.Lock()
		p := s.keys.peer(bob)
		old := p.previous
		s.mu.Unlock()
		time.Sleep(receiveGrace - time.Nanosecond)
		synctest.Wait()
		s.mu.Lock()
		retained := p.previous == old
		s.mu.Unlock()
		if !retained {
			t.Fatal("previous key retired too early")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		s.mu.Lock()
		retired := p.previous == nil && old.key == [16]byte{} && old.decryptor == nil
		s.mu.Unlock()
		if !retired {
			t.Fatal("previous key survived its deadline without traffic")
		}
	})
}

func TestMembershipAndStagingHistoryAreBounded(t *testing.T) {
	k := newKeys(t)
	candidate := func(i int) Member {
		p := bob
		p.Identity = fmt.Sprintf("fixture-peer-%d", i)
		p.Membership = p.Identity
		return p
	}
	for i := range maxMembers {
		p := candidate(i)
		must(t, k.authorize(p))
		must(t, k.revoke(p))
	}
	if err := k.authorize(candidate(maxMembers)); !errors.Is(err, ErrLimit) {
		t.Fatal("membership tombstone cap was not enforced")
	}
	now := time.Now()
	for i := range maxTransmitEpochs {
		key := material(42)
		key[0], key[1] = byte(i), byte(i>>8)
		must(t, k.stage(uint64(i+1), byte(i), key, now))
	}
	if err := k.stage(maxTransmitEpochs+1, 0, material(43), now); !errors.Is(err, ErrLimit) {
		t.Fatal("transmit history cap was not enforced")
	}
}
