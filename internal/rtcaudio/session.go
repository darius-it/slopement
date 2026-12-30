package rtcaudio

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/kazzmir/opus-go/opus"
	"github.com/pion/webrtc/v4/pkg/media"
)

const (
	SampleRate    = 48000
	FrameSamples  = SampleRate / 50 // 20 ms of mono signed PCM
	frameDuration = 20 * time.Millisecond
	joinTimeout   = 8 * time.Second
)

var (
	ErrJoin  = errors.New("RTC media connection failed")
	ErrAudio = errors.New("RTC audio operation failed")
)

// Session is single-use: after cancellation, connection loss, room move or
// Close, acquire fresh authenticated membership/credentials and create another.
// All methods other than Receive's playback callback may be called concurrently.
type Session struct {
	mu              sync.Mutex
	keys            *keyState
	done            chan struct{}
	closed, started bool
	joinCancel      context.CancelFunc
	lifetimeDone    <-chan struct{}
	stopLifetime    func() bool
	audio           joinedAudio
	encoder         *opus.Encoder
	retireTimer     *time.Timer
}

func New(local Member) (*Session, error) {
	keys, err := newKeyState(local)
	if err != nil {
		return nil, err
	}
	return &Session{keys: keys, done: make(chan struct{})}, nil
}

// Authorize installs an exact, current Matrix membership from the trusted
// caller. Never pass identities or membership records learned from the SFU.
func (s *Session) Authorize(member Member) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	return s.keys.authorize(member)
}

// Revoke stops playback for this membership and pauses transmit immediately:
// the departing device may have received our current and staged keys. The
// caller must distribute a fresh epoch only to the remaining members.
func (s *Session) Revoke(member Member) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	if err := s.keys.revoke(member); err != nil {
		return err
	}
	s.closeEncoder()
	s.scheduleExpiry()
	return nil
}

// InstallReceive accepts only a key from the matching authenticated Matrix
// membership. epoch is a trusted monotonic ordering for this membership, not
// the wrapped on-wire KID or the order in which callbacks happened to arrive.
// Key bytes are borrowed for the call; the caller clears its decoded input.
func (s *Session) InstallReceive(member Member, epoch uint64, kid byte, material []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	if err := s.keys.install(member, epoch, kid, material); err != nil {
		return err
	}
	s.scheduleExpiry()
	return nil
}

// StageTransmit prepares one fresh epoch without changing the active sender.
// notBefore is the earliest activation time after authenticated distribution;
// the caller separately confirms successful distribution before activating.
func (s *Session) StageTransmit(epoch uint64, kid byte, material []byte, notBefore time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	return s.keys.stage(epoch, kid, material, notBefore)
}

func (s *Session) ActivateTransmit(epoch uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	return s.keys.activate(epoch, time.Now())
}

// PauseTransmit retires both local epochs (for example, on loss of consent).
// A later resume needs freshly distributed material and a greater epoch.
func (s *Session) PauseTransmit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys.clearTransmit()
	s.closeEncoder()
}

func (s *Session) scheduleExpiry() {
	if s.retireTimer != nil {
		s.retireTimer.Stop()
		s.retireTimer = nil
	}
	if s.closed {
		return
	}
	now := time.Now()
	var next time.Time
	for _, p := range s.keys.peers {
		p.expire(now)
		if p.previous != nil && (next.IsZero() || p.previous.retireAt.Before(next)) {
			next = p.previous.retireAt
		}
	}
	if !next.IsZero() {
		s.retireTimer = time.AfterFunc(next.Sub(now), func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.scheduleExpiry()
		})
	}
}

func (s *Session) startJoin(parent context.Context, connect func(context.Context) (joinedAudio, error)) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	if s.started {
		s.mu.Unlock()
		return ErrJoin
	}
	ctx, cancel := context.WithTimeout(parent, joinTimeout)
	defer cancel()
	s.started, s.joinCancel = true, cancel
	// The shorter context bounds setup only. Keep the joined transport and
	// its keys tied to the caller's lifetime after Join returns.
	s.lifetimeDone = parent.Done()
	s.stopLifetime = context.AfterFunc(parent, s.Close)
	s.mu.Unlock()

	result := make(chan error, 1)
	go func() {
		// The worker exclusively owns the SDK Room until a completed join.
		// In particular Close must not race Disconnect against SDK setup.
		audio, err := connect(ctx)
		s.mu.Lock()
		install := err == nil && ctx.Err() == nil && !s.ended() && (audio.invalid == nil || !audio.invalid.Load())
		if install {
			s.audio = audio
			s.joinCancel = nil
		}
		s.mu.Unlock()
		if install {
			result <- nil
			return
		}
		result <- ErrJoin // redact SDK URLs, response bodies, tokens and identity
		if audio.close != nil {
			audio.close()
		}
	}()

	select {
	case err := <-result:
		if err != nil {
			s.Close()
		}
		if err == nil && parent.Err() != nil {
			s.Close()
			return ErrClosed
		}
		select {
		case <-s.done:
			if err == nil {
				return ErrClosed
			}
		default:
		}
		return err
	case <-s.done:
		return ErrClosed
	case <-ctx.Done():
		select {
		case <-s.done:
			return ErrClosed
		default:
		}
		s.Close()
		return ctx.Err()
	}
}

func (s *Session) SendReady() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sendReady()
}

func (s *Session) sendReady() bool {
	return !s.ended() && s.keys.tx != nil && s.audio.sendReady(s.keys.local) && s.hasParticipant()
}

func (s *Session) hasParticipant() bool {
	for _, peer := range s.keys.peers {
		if _, sid := s.audio.participant(peer); sid != "" {
			peer.sid = sid
			return true
		}
	}
	return false
}

// SendPCM feeds a single 20 ms, 48 kHz, mono PCM frame; the caller controls
// cadence and must never start capture without separate user consent.
func (s *Session) SendPCM(pcm []int16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended() {
		return ErrClosed
	}
	if !s.sendReady() {
		return ErrNotReady
	}
	if len(pcm) != FrameSamples {
		return ErrAudio
	}
	if s.encoder == nil {
		enc, err := opus.NewEncoder(SampleRate, 1, opus.ApplicationVoIP)
		if err != nil {
			return ErrAudio
		}
		s.encoder = enc
	}
	var frame [maxSendOpus]byte
	defer clear(frame[:])
	n, err := s.encoder.Encode(pcm, FrameSamples, frame[:])
	if err != nil || n <= 1 || n > len(frame) {
		return ErrAudio
	}
	if !s.sendReady() {
		return ErrNotReady
	}
	if err := s.audio.track.WriteSample(media.Sample{Data: frame[:n], Duration: frameDuration}, nil); err != nil {
		return ErrAudio
	}
	return nil
}

func (s *Session) closeEncoder() {
	if s.encoder != nil {
		_ = s.encoder.Close()
		s.encoder = nil
	}
}

// Close synchronously revokes all media/key access. SDK disposal runs outside
// the key lock and may finish later, especially during an in-flight join.
func (s *Session) Close() {
	if closeAudio := s.closeMedia(); closeAudio != nil {
		go closeAudio()
	}
}

// ended is called under mu. Refuse new operations as soon as the owner
// cancels, even before its teardown callback can acquire the lock.
func (s *Session) ended() bool {
	select {
	case <-s.lifetimeDone:
		return true
	default:
		return s.closed
	}
}

func (s *Session) closeMedia() func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	close(s.done)
	if s.stopLifetime != nil {
		s.stopLifetime()
		s.stopLifetime = nil
	}
	if s.joinCancel != nil {
		s.joinCancel()
		s.joinCancel = nil
	}
	s.keys.clear()
	s.closeEncoder()
	s.scheduleExpiry()
	closeAudio := s.audio.close
	s.audio = joinedAudio{}
	return closeAudio
}

// transmitFrame is called only by the synchronous encrypted WriteSample above
// (no SDK SampleProvider or raw RTP writer is installed). Session.mu and the
// SDK track lock are held, so don't call back into the track from here.
type transmitFrame struct{ s *Session }

func (f transmitFrame) EncryptFrame(payload []byte) ([]byte, error) {
	if len(payload) <= 1 || len(payload) > maxSendOpus || f.s.ended() || f.s.keys.tx == nil ||
		!f.s.audio.connected(f.s.keys.local) || f.s.audio.pub == nil || f.s.audio.pub.IsMuted() || !f.s.hasParticipant() {
		return nil, ErrNotReady
	}
	return f.s.keys.tx.encryptor.EncryptFrame(payload)
}
