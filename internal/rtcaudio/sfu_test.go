package rtcaudio

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

const fixtureURL = "ws://127.0.0.1:17880"

func startFixture(t *testing.T) (*lksdk.RoomServiceClient, func(Member) string) {
	t.Helper()
	binary := os.Getenv("RTCAUDIO_SFU_BINARY")
	if binary == "" {
		t.Skip("use the no-egress namespace runner from README.md")
	}
	ifaces, err := net.Interfaces()
	must(t, err)
	if len(ifaces) != 2 {
		t.Fatal("refusing SFU fixture outside its private network namespace")
	}
	for _, iface := range ifaces {
		if iface.Name != "lo" && iface.Name != "probe0" {
			t.Fatal("unexpected network interface")
		}
	}
	config := os.Getenv("RTCAUDIO_SFU_CONFIG")
	if config == "" {
		t.Fatal("fixture config missing")
	}
	const key = "rtcaudio-disposable-fixture"
	var raw [32]byte
	_, err = rand.Read(raw[:])
	must(t, err)
	signing := hex.EncodeToString(raw[:])
	clear(raw[:])
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binary, "--config", config)
	cmd.Env = []string{"LIVEKIT_KEYS=" + key + ": " + signing}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal("could not start the local SFU fixture")
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	for deadline := time.Now().Add(3 * time.Second); ; {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:17880", 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("local SFU did not listen")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return lksdk.NewRoomServiceClient(fixtureURL, key, signing), func(m Member) string {
		grant := &auth.VideoGrant{RoomJoin: true, Room: m.Call.SFURoom}
		grant.SetCanPublish(true)
		grant.SetCanSubscribe(true)
		grant.SetCanPublishData(false)
		jwt, err := auth.NewAccessToken(key, signing).SetVideoGrant(grant).SetIdentity(m.Identity).SetValidFor(time.Minute).ToJWT()
		if err != nil {
			t.Fatal("could not mint local fixture token")
		}
		return jwt
	}
}

func tone(freq float64, offset int) []int16 {
	pcm := make([]int16, FrameSamples)
	for i := range pcm {
		pcm[i] = int16(16000 * math.Sin(2*math.Pi*freq*float64(offset+i)/SampleRate))
	}
	return pcm
}

func energy(pcm []int16, freq float64) float64 {
	var re, im float64
	for i, sample := range pcm {
		phase := 2 * math.Pi * freq * float64(i) / SampleRate
		re += float64(sample) * math.Cos(phase)
		im += float64(sample) * math.Sin(phase)
	}
	return re*re + im*im
}

func sendTone(t *testing.T, s *Session, freq float64, n int) {
	t.Helper()
	for i := range n {
		must(t, s.SendPCM(tone(freq, i*FrameSamples)))
		time.Sleep(frameDuration)
	}
}

func expectTone(t *testing.T, frames <-chan []int16, want, other float64) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for range 60 {
		select {
		case pcm := <-frames:
			if len(pcm) == FrameSamples && energy(pcm, want) > 1e10 && energy(pcm, want) > 5*energy(pcm, other) {
				return
			}
		case <-deadline:
			t.Fatal("no decoded intended tone")
		}
	}
	t.Fatal("wrong decoded tone")
}

func startReceive(t *testing.T, ctx context.Context, s *Session, peer Member) (<-chan []int16, <-chan error) {
	t.Helper()
	pcmCh := make(chan []int16, 128)
	finished := make(chan error, 1)
	go func() {
		for {
			err := s.Receive(ctx, peer, func(pcm []int16) {
				select {
				case pcmCh <- append([]int16(nil), pcm...): // test observer, not a playback queue
				default:
				}
			})
			if !errors.Is(err, ErrNotReady) || ctx.Err() != nil {
				finished <- err
				return
			}
			select {
			case <-ctx.Done():
				finished <- ctx.Err()
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return pcmCh, finished
}

func TestLocalSFUEncryptedAudio(t *testing.T) {
	admin, mint := startFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	_, err := admin.CreateRoom(ctx, &livekit.CreateRoomRequest{Name: fixtureCall.SFURoom, EmptyTimeout: 20})
	must(t, err)
	newSession := func(ctx context.Context, self Member) *Session {
		s, err := New(self)
		must(t, err)
		t.Cleanup(s.Close)
		must(t, s.join(ctx, fixtureURL, mint(self), true))
		if s.SendReady() {
			t.Fatal("transport alone enabled transmission")
		}
		return s
	}
	// An otherwise valid token for a different SFU participant must not work.
	mismatch, err := New(alice)
	must(t, err)
	t.Cleanup(mismatch.Close)
	bad := alice
	bad.Identity = "fixture-other"
	if err := mismatch.join(ctx, fixtureURL, mint(bad), true); !errors.Is(err, ErrJoin) {
		t.Fatal("joined as unexpected participant")
	}
	callCtxB, endCallB := context.WithCancel(ctx)
	defer endCallB()
	a, b := newSession(ctx, alice), newSession(callCtxB, bob)
	must(t, a.StageTransmit(1, 255, material(1), time.Now()))
	must(t, a.ActivateTransmit(1))
	if a.SendReady() || !errors.Is(a.SendPCM(tone(440, 0)), ErrNotReady) {
		t.Fatal("a connected room and an active key without an authorized participant enabled audio")
	}
	must(t, a.Authorize(bob))
	must(t, b.Authorize(alice))
	must(t, b.StageTransmit(1, 255, material(2), time.Now()))
	must(t, b.ActivateTransmit(1))
	must(t, a.InstallReceive(bob, 1, 255, material(2)))
	must(t, b.InstallReceive(alice, 1, 255, material(1)))
	readCtxA, stopA := context.WithCancel(ctx)
	readCtxB, stopB := context.WithCancel(ctx)
	defer stopA()
	defer stopB()
	framesA, doneA := startReceive(t, readCtxA, a, bob)
	framesB, doneB := startReceive(t, readCtxB, b, alice)
	for i := range 40 {
		must(t, a.SendPCM(tone(440, i*FrameSamples)))
		must(t, b.SendPCM(tone(880, i*FrameSamples)))
		time.Sleep(frameDuration)
	}
	expectTone(t, framesA, 880, 440)
	expectTone(t, framesB, 440, 880)

	// Staging does not switch the active wire key. When activation wraps to
	// zero the new tone cannot reach playback until its matching key arrives.
	must(t, a.StageTransmit(2, 0, material(3), time.Now()))
	sendTone(t, a, 440, 10)
	expectTone(t, framesB, 440, 880)
	must(t, a.ActivateTransmit(2))
	sendTone(t, a, 880, 18)
	select {
	case <-doneB:
		t.Fatal("receiver stopped on a missing KID instead of dropping samples")
	default:
	}
	for len(framesB) != 0 {
		pcm := <-framesB
		if energy(pcm, 880) > 1e10 && energy(pcm, 880) > 5*energy(pcm, 440) {
			t.Fatal("played a frame without the matching epoch")
		}
	}
	must(t, b.InstallReceive(alice, 2, 0, material(3)))
	sendTone(t, a, 880, 20)
	expectTone(t, framesB, 880, 440)

	must(t, b.Revoke(alice))
	if b.SendReady() || !errors.Is(b.SendPCM(tone(440, 0)), ErrNotReady) {
		t.Fatal("revocation left old transmit epoch usable")
	}
	for len(framesB) != 0 {
		<-framesB
	}
	sendTone(t, a, 880, 6)
	if len(framesB) != 0 {
		t.Fatal("receiver delivered PCM after revocation")
	}
	stopA()
	for _, done := range []<-chan error{doneA, doneB} {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("receiver did not stop")
		}
	}
	_, err = admin.RemoveParticipant(ctx, &livekit.RoomParticipantIdentity{Room: fixtureCall.SFURoom, Identity: alice.Identity})
	must(t, err)
	select {
	case <-a.done:
	case <-time.After(2 * time.Second):
		t.Fatal("server-ended transport did not close the audio session")
	}
	if a.SendReady() || !errors.Is(a.SendPCM(tone(440, 0)), ErrClosed) {
		t.Fatal("server-ended transport did not revoke transmission")
	}
	endCallB()
	if b.SendReady() || !errors.Is(b.Authorize(alice), ErrClosed) {
		t.Fatal("canceling the call left media authorization open")
	}
	for deadline := time.Now().Add(3 * time.Second); ; {
		res, err := admin.ListParticipants(ctx, &livekit.ListParticipantsRequest{Room: fixtureCall.SFURoom})
		must(t, err)
		if len(res.Participants) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("SFU retained a fixture participant")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
