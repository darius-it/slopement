package rtcaudio

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/kazzmir/opus-go/opus"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/webrtc/v4"
)

const mediaPoll = 100 * time.Millisecond

// Receive subscribes to the current GCM Opus microphone publication of exactly
// member. It blocks and uses at most one decoder per authorized member. The
// caller can retry ErrNotReady for a not-yet-published track; it must cancel
// the context to stop this invocation, and revoke membership on Matrix leave.
// play runs synchronously at the last authorization/readiness check. It must
// consume (not retain/queue) PCM immediately, not block, and not call Session
// methods. On return from Revoke or Close no new playback can begin.
func (s *Session) Receive(ctx context.Context, member Member, play func([]int16)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if play == nil {
		return ErrAudio
	}

	s.mu.Lock()
	if s.ended() {
		s.mu.Unlock()
		return ErrClosed
	}
	peer := s.keys.peer(member)
	if peer == nil {
		s.mu.Unlock()
		return ErrMember
	}
	audio := s.audio
	if peer.current == nil || peer.reading || !audio.connected(s.keys.local) {
		s.mu.Unlock()
		return ErrNotReady
	}
	rp, sid := audio.participant(peer)
	if rp == nil {
		s.mu.Unlock()
		return ErrNotReady
	}
	pub, _ := rp.GetTrackPublication(livekit.TrackSource_MICROPHONE).(*lksdk.RemoteTrackPublication)
	pc := audio.room.LocalParticipant.GetSubscriberPeerConnection()
	if pub == nil || pc == nil || !gcmAudio(pub) {
		s.mu.Unlock()
		return ErrNotReady
	}
	peer.sid, peer.reading = sid, true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		peer.reading = false
		s.mu.Unlock()
	}()

	// SDK signaling can block. Never hold the key lock while sending it.
	if err := pub.SetSubscribed(true); err != nil {
		return ErrAudio
	}
	defer func() { _ = pub.SetSubscribed(false) }()

	var track *webrtc.TrackRemote
	for track == nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.mu.Lock()
		ok := s.receiveReady(peer, rp, pub, pc)
		s.mu.Unlock()
		if !ok {
			return ErrNotReady
		}
		track = pub.TrackRemote()
		if track == nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-s.done:
				return ErrClosed
			case <-time.After(mediaPoll):
			}
		}
	}

	// Opus uses one codec packet per RTP payload (RFC 7587). Read through Pion
	// rather than buffering a sample builder per remote track; the SDK frame
	// decryptor still owns the authenticated LiveKit envelope and HKDF.
	var dec *opus.Decoder
	var lastEpoch *epochKey
	defer func() { _ = dec.Close() }()
	var pcm [SampleRate * 120 / 1000]int16 // Opus maximum packet duration
	defer clear(pcm[:])
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.mu.Lock()
		ok := s.receiveReady(peer, rp, pub, pc) && pub.TrackRemote() == track
		s.mu.Unlock()
		if !ok {
			return ErrNotReady
		}
		if err := track.SetReadDeadline(time.Now().Add(mediaPoll)); err != nil {
			return ErrAudio
		}
		packet, _, err := track.ReadRTP()
		if err != nil {
			var timed net.Error
			if errors.As(err, &timed) && timed.Timeout() {
				continue
			}
			return ErrAudio
		}
		codec := track.Codec()
		if !strings.EqualFold(codec.MimeType, webrtc.MimeTypeOpus) || codec.ClockRate != SampleRate || codec.Channels != 2 || packet.PayloadType != uint8(codec.PayloadType) {
			return ErrAudio
		}
		s.mu.Lock()
		if ctx.Err() == nil && s.receiveReady(peer, rp, pub, pc) && pub.TrackRemote() == track && !pub.IsMuted() {
			peer.expire(time.Now())
			plain := peer.decrypt(packet.Payload, audio.sif)
			if plain != nil {
				key := peer.current
				if key.kid != packet.Payload[len(packet.Payload)-1] {
					key = peer.previous
				}
				if key != lastEpoch {
					_ = dec.Close()
					dec, lastEpoch = nil, key
				}
				if dec == nil {
					dec, err = opus.NewDecoder(SampleRate, 1)
				}
				if err == nil {
					var n int
					n, err = dec.Decode(plain, pcm[:], len(pcm), false)
					if err == nil && n > 0 && n <= len(pcm) && ctx.Err() == nil && s.receiveReady(peer, rp, pub, pc) && pub.TrackRemote() == track && !pub.IsMuted() {
						play(pcm[:n:n])
						clear(pcm[:n])
					}
				}
				clear(plain)
			}
		}
		s.mu.Unlock()
	}
}

// This checks the exact connection, participant object/SID and current
// publication again at decryption and delivery, not just on subscription.
func (s *Session) receiveReady(p *peerKeys, rp *lksdk.RemoteParticipant, pub *lksdk.RemoteTrackPublication, pc *webrtc.PeerConnection) bool {
	if s.ended() || s.keys.peer(p.member) != p || p.current == nil || !s.audio.connected(s.keys.local) ||
		pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
		return false
	}
	current, sid := s.audio.participant(p)
	return current == rp && sid == p.sid && rp.GetTrackPublication(livekit.TrackSource_MICROPHONE) == pub && gcmAudio(pub)
}
