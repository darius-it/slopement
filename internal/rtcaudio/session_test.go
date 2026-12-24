package rtcaudio

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
)

func TestSessionWillNotFeedOrPlayBeforeReadiness(t *testing.T) {
	s, err := New(alice)
	must(t, err)
	t.Cleanup(s.Close)
	if s.SendReady() {
		t.Fatal("new session reported ready")
	}
	if err := s.SendPCM(make([]int16, FrameSamples)); !errors.Is(err, ErrNotReady) {
		t.Fatal("accepted audio before transport and key readiness")
	}
	play := func([]int16) { t.Error("played before readiness") }
	if err := s.Receive(context.Background(), bob, play); !errors.Is(err, ErrMember) {
		t.Fatal("accepted an unauthenticated peer")
	}
	must(t, s.Authorize(bob))
	must(t, s.InstallReceive(bob, 1, 7, material(3)))
	if err := s.Receive(context.Background(), bob, play); !errors.Is(err, ErrNotReady) {
		t.Fatal("accepted audio before transport readiness")
	}
	s.Close()
	if err := s.InstallReceive(bob, 2, 8, material(4)); !errors.Is(err, ErrClosed) {
		t.Fatal("closed session accepted a key")
	}
	if err := s.SendPCM(make([]int16, FrameSamples)); !errors.Is(err, ErrClosed) {
		t.Fatal("closed session accepted audio")
	}
}

func TestCanceledJoinCannotPublishLateSuccess(t *testing.T) {
	s, err := New(alice)
	must(t, err)
	t.Cleanup(s.Close)
	enter, release, disposed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- s.startJoin(context.Background(), func(context.Context) (joinedAudio, error) {
			close(enter)
			<-release // transport can return success even after cancellation
			return joinedAudio{close: func() { close(disposed) }}, nil
		})
	}()
	select {
	case <-enter:
	case <-time.After(time.Second):
		t.Fatal("join did not start")
	}
	s.Close()
	select {
	case err := <-result:
		if !errors.Is(err, ErrClosed) {
			t.Fatal("canceled join returned a live session")
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not release the join caller")
	}
	close(release)
	select {
	case <-disposed:
	case <-time.After(time.Second):
		t.Fatal("late join result was not disposed")
	}
	if s.SendReady() {
		t.Fatal("late transport became ready")
	}
}

func TestCancelCallContextClosesJoinedSession(t *testing.T) {
	s, err := New(alice)
	must(t, err)
	t.Cleanup(s.Close)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	closed := make(chan struct{})
	must(t, s.startJoin(ctx, func(context.Context) (joinedAudio, error) {
		return joinedAudio{close: func() { close(closed) }}, nil
	}))
	must(t, s.Authorize(bob)) // returning from Join isn't itself a shutdown
	cancel()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("canceling a joined call did not close the transport")
	}
	if err := s.InstallReceive(bob, 1, 7, material(1)); !errors.Is(err, ErrClosed) {
		t.Fatal("canceled call accepted another media key")
	}
}

func TestRelayRecoveryWaitsForShutdownAfterCallCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := New(alice)
		must(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		invalid := &atomic.Bool{}
		closing, allowClose, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
		var claimed atomic.Bool
		stop := func() {
			// Use channels for the fake disconnect barrier: synctest.Wait
			// can't observe waits on sync.Once's mutex as durable blocking.
			if claimed.CompareAndSwap(false, true) {
				close(closing)
				<-allowClose
				close(closed)
			}
			<-closed
		}
		cb := s.relayCallbacks(invalid, stop)
		must(t, s.startJoin(ctx, func(context.Context) (joinedAudio, error) {
			return joinedAudio{invalid: invalid, close: stop}, nil
		}))
		cancel()
		<-closing // cancellation already claimed teardown; SDK shutdown is not done
		recovered := make(chan bool, 2)
		for _, preRecovery := range []func(){cb.OnSignalReconnecting, cb.OnReconnecting} {
			go func() {
				preRecovery()
				select {
				case <-closed:
					recovered <- true
				default:
					recovered <- false
				}
			}()
		}
		synctest.Wait()
		if !errors.Is(s.Authorize(bob), ErrClosed) {
			t.Error("media authorization reopened while disconnect was pending")
		}
		close(allowClose)
		for range 2 {
			if !<-recovered {
				t.Error("SDK recovery was released before disconnect completed")
			}
		}
	})
}

func TestJoinRejectsInsecureOrCredentialBearingEndpoint(t *testing.T) {
	for _, endpoint := range []string{"ws://127.0.0.1:1", "wss://user@fixture.invalid", "wss://fixture.invalid/?q=x", "wss://fixture.invalid/#x", "https:///"} {
		s, err := New(alice)
		must(t, err)
		err = s.Join(context.Background(), endpoint, "synthetic-invalid-jwt")
		s.Close()
		if !errors.Is(err, ErrJoin) || strings.Contains(err.Error(), endpoint) {
			t.Fatal("invalid destination was not rejected with a redacted error")
		}
	}
}

func TestCloseCancelsInFlightSignalSocket(t *testing.T) {
	upgraded, disconnected := make(chan struct{}), make(chan struct{})
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rtc" {
			w.WriteHeader(http.StatusOK)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error("fixture upgrade failed")
			return
		}
		defer conn.Close()
		defer close(disconnected)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		close(upgraded)
		// A legitimate upgrade where the service hasn't sent its initial
		// join response yet. Keep the client parked until it closes TCP.
		_, _, _ = conn.ReadMessage()
	}))
	defer server.Close()
	s, err := New(alice)
	must(t, err)
	t.Cleanup(s.Close)
	result := make(chan error, 1)
	go func() {
		result <- s.join(context.Background(), "ws"+strings.TrimPrefix(server.URL, "http"), "fixture-token", true)
	}()
	select {
	case <-upgraded:
	case <-time.After(time.Second):
		t.Fatal("join did not reach signaling")
	}
	s.Close()
	select {
	case err := <-result:
		if !errors.Is(err, ErrClosed) {
			t.Fatal("stopped join did not report closed")
		}
	case <-time.After(time.Second):
		t.Fatal("join caller did not cancel")
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("in-flight signaling socket remained open")
	}
	if s.SendReady() {
		t.Fatal("canceled SDK join became ready")
	}
}
