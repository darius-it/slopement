package rtcaudio

import (
	"context"
	"net"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/livekit/protocol/livekit"
	"github.com/livekit/protocol/logger"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/webrtc/v4"
)

const maxTokenBytes = 16 * 1024
const maxSIFBytes = 64

// Limit pending SDK connects process-wide, even if their callers cancel.
var joinWorkers = make(chan struct{}, 4)

// SDK v2.20.1's Pion transports capture the SDK-wide logger before the
// per-room override reaches them. This internal package owns SDK logging;
// do not forward signaling bodies, endpoint URLs or ICE details to app logs.
func init() { lksdk.SetLogger(logger.GetDiscardLogger()) }

// The SDK honors context during its WebSocket handshake but not while
// waiting for its first message. Gorilla reports the actual connection via
// httptrace. We can close just that socket on cancellation without racing SDK
// Room setup against Disconnect, or replacing global network transports.
type signalSocket struct {
	mu     sync.Mutex
	conn   net.Conn
	closed bool
}

func (s *signalSocket) gotConn(info httptrace.GotConnInfo) {
	conn := info.Conn
	if tlsConn, ok := conn.(interface{ NetConn() net.Conn }); ok {
		conn = tlsConn.NetConn() // interrupt I/O without waiting for TLS close-notify
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		_ = conn.Close()
		return
	}
	s.conn = conn
}

func (s *signalSocket) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
}

type joinedAudio struct {
	room              *lksdk.Room
	roomSID, localSID string
	pc                *webrtc.PeerConnection
	track             *lksdk.LocalTrack
	pub               *lksdk.LocalTrackPublication
	invalid           *atomic.Bool
	sif               []byte
	close             func()
}

func (s *Session) relayCallbacks(invalid *atomic.Bool, stopSDK func()) *lksdk.RoomCallback {
	invalidate := func() {
		invalid.Store(true)
		s.Close()
	}
	beforeRecovery := func() {
		invalidate()
		// v2.20.1 continues into resume/restart as soon as this callback
		// returns. Both paths refuse to plan another connection once the
		// SDK is closed. Wait even if cancellation already detached audio.
		stopSDK()
	}
	cb := lksdk.NewRoomCallback()
	cb.OnDisconnected = func() {
		// The SDK is about to clean up. In particular, its signaling
		// reader must not wait for an SDK close that can wait for that reader.
		invalid.Store(true)
		s.closeMedia()
	}
	cb.OnReconnecting = beforeRecovery
	cb.OnSignalReconnecting = beforeRecovery
	cb.OnRoomMoved = func(string, string) { invalidate() }
	cb.OnLocalTrackUnpublished = func(*lksdk.LocalTrackPublication, *lksdk.LocalParticipant) { invalidate() }
	return cb
}

// Join connects to the authenticated endpoint provisioned by the Matrix
// caller. It does not discover endpoints or decide whether a server is trusted.
// No device is opened, and the encrypted publication starts without samples.
// Use the call's context: canceling it also shuts down a successfully joined call.
func (s *Session) Join(ctx context.Context, endpoint, token string) error {
	return s.join(ctx, endpoint, token, false)
}

func (s *Session) join(ctx context.Context, endpoint, token string, loopbackFixture bool) error {
	if len(endpoint) > 2048 || token == "" || len(token) > maxTokenBytes || strings.ContainsAny(token, "\r\n\t ") {
		return ErrJoin
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.ForceQuery || u.RawQuery != "" || strings.Contains(endpoint, "#") {
		return ErrJoin
	}
	if u.Scheme != "wss" && u.Scheme != "https" && !(loopbackFixture && u.Scheme == "ws" && u.Hostname() == "127.0.0.1") {
		return ErrJoin
	}
	return s.startJoin(ctx, func(ctx context.Context) (joinedAudio, error) {
		return s.joinLiveKit(ctx, endpoint, token)
	})
}

func (s *Session) joinLiveKit(ctx context.Context, endpoint, token string) (audio joinedAudio, err error) {
	select {
	case joinWorkers <- struct{}{}:
		defer func() { <-joinWorkers }()
	case <-ctx.Done():
		return audio, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return audio, err
	}
	socket := &signalSocket{}
	// Bound SDK connect (including its first response), not just the caller's
	// wait. Publish/negotiation can use the remainder of the join budget.
	signalCtx, cancelSignal := context.WithTimeout(ctx, 4*time.Second)
	stopSignal := context.AfterFunc(signalCtx, socket.close)
	traced := httptrace.WithClientTrace(signalCtx, &httptrace.ClientTrace{GotConn: socket.gotConn})

	invalid := &atomic.Bool{}
	audio.invalid = invalid
	setupDone := make(chan struct{})
	defer close(setupDone)
	var room *lksdk.Room
	var track *lksdk.LocalTrack
	audio.close = sync.OnceFunc(func() {
		// Cancellation interrupts setup first; do not race Disconnect
		// against the SDK's Join/Publish or read a half-installed track.
		<-setupDone
		// Give a live SDK room time to send its normal leave message;
		// interrupt the socket if that write stalls.
		timer := time.AfterFunc(250*time.Millisecond, socket.close)
		defer timer.Stop()
		defer socket.close()
		room.Disconnect()
		if track != nil {
			_ = track.Close()
		}
	})
	room = lksdk.NewRoom(s.relayCallbacks(invalid, audio.close))
	audio.room = room
	err = room.JoinWithContextAndToken(traced, endpoint, token,
		lksdk.WithLogger(logger.GetDiscardLogger()), lksdk.WithAutoSubscribe(false),
		lksdk.WithDisableRegionDiscovery(), lksdk.WithDisableTURN(), lksdk.WithConnectTimeout(4*time.Second))
	stopSignal()
	cancelSignal()
	if err != nil {
		return audio, ErrJoin
	}
	stop := context.AfterFunc(ctx, socket.close)
	defer stop()
	local := s.keys.local // immutable
	audio.sif = room.SifTrailer()
	if ctx.Err() != nil || room.Name() != local.Call.SFURoom || room.LocalParticipant.Identity() != local.Identity || len(audio.sif) > maxSIFBytes {
		return audio, ErrJoin
	}
	audio.localSID = room.LocalParticipant.SID()
	if audio.localSID == "" || len(audio.localSID) > maxIDBytes {
		return audio, ErrJoin
	}
	// SDK SID() can block if the initial response omitted it. Disconnect
	// releases that wait; never hold the Session lock around it.
	sid := make(chan string, 1)
	go func() { sid <- room.SID() }()
	select {
	case audio.roomSID = <-sid:
		if audio.roomSID == "" || len(audio.roomSID) > maxIDBytes {
			return audio, ErrJoin
		}
	case <-ctx.Done():
		return audio, ErrJoin
	}
	track, err = lksdk.NewLocalSampleTrack(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeOpus, ClockRate: SampleRate, Channels: 2,
	}, lksdk.WithFrameEncryptor(transmitFrame{s}))
	if err != nil {
		return audio, ErrJoin
	}
	track.SetLogger(logger.GetDiscardLogger())
	audio.track = track
	if ctx.Err() != nil {
		return audio, ErrJoin
	}
	audio.pub, err = room.LocalParticipant.PublishTrack(track, &lksdk.TrackPublicationOptions{
		Name: "audio", Source: livekit.TrackSource_MICROPHONE, DisableDTX: true,
		Encryption: livekit.Encryption_GCM,
	})
	if err != nil || !gcmAudio(audio.pub) {
		return audio, ErrJoin
	}
	audio.pc = room.LocalParticipant.GetPublisherPeerConnection()
	if audio.pc == nil {
		return audio, ErrJoin
	}

	// Connected and a publication acknowledgment alone don't mean Pion has
	// started SRTP. Wait for the exact bound sender's SRTP/SRTCP stream.
	if err := waitSender(ctx, audio.pc, track); err != nil || !audio.sendReady(local) {
		return audio, ErrJoin
	}
	return audio, nil
}

func waitSender(ctx context.Context, pc *webrtc.PeerConnection, track *lksdk.LocalTrack) error {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if pc.ConnectionState() == webrtc.PeerConnectionStateConnected && track.IsBound() {
			for _, sender := range pc.GetSenders() {
				if sender.Track() != track {
					continue
				}
				// Send (which installed srtpWriterFuture) holds this sender's
				// lock until complete. Track() acquires it before this call.
				ready := make(chan error, 1)
				go func() { ready <- sender.SetReadDeadline(time.Time{}) }()
				select {
				case err := <-ready:
					return err
				case <-ctx.Done():
					return ctx.Err() // caller disposes the Room, releasing Pion's wait
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func (a joinedAudio) connected(local Member) bool {
	return a.room != nil && a.roomSID != "" && a.localSID != "" &&
		a.invalid != nil && !a.invalid.Load() &&
		a.room.ConnectionState() == lksdk.ConnectionStateConnected &&
		a.room.Name() == local.Call.SFURoom && a.room.SID() == a.roomSID &&
		a.room.LocalParticipant.Identity() == local.Identity && a.room.LocalParticipant.SID() == a.localSID
}

func (a joinedAudio) sendReady(local Member) bool {
	return a.connected(local) && a.pc != nil && a.pc.ConnectionState() == webrtc.PeerConnectionStateConnected &&
		a.track != nil && a.track.IsBound() && a.pub != nil && !a.pub.IsMuted()
}

func (a joinedAudio) participant(peer *peerKeys) (*lksdk.RemoteParticipant, string) {
	if peer.revoked {
		return nil, ""
	}
	rp := a.room.GetParticipantByIdentity(peer.member.Identity)
	if rp == nil || rp.Identity() != peer.member.Identity {
		return nil, ""
	}
	sid := rp.SID()
	if sid == "" || len(sid) > maxIDBytes || (peer.sid != "" && peer.sid != sid) {
		return nil, ""
	}
	return rp, sid
}

func gcmAudio(pub lksdk.TrackPublication) bool {
	info := pub.TrackInfo()
	return info != nil && len(info.GetSid()) > 0 && len(info.GetSid()) <= maxIDBytes &&
		info.GetType() == livekit.TrackType_AUDIO && info.GetSource() == livekit.TrackSource_MICROPHONE &&
		info.GetEncryption() == livekit.Encryption_GCM && len(info.GetPacketTrailerFeatures()) == 0
}
