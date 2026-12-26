package matrix

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"slopement/model"
)

// Exercise mautrix's real request path and Source's writer/dispatcher, with
// a controllable transport so synctest can wait for all work deterministically.
type statusTransport func(*http.Request) (*http.Response, error)

func (f statusTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func statusResponse(r *http.Request, body any) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(b))), Request: r}, nil
}

const (
	ownPresencePath = "/_matrix/client/v3/presence/@me:example.org/status"
	ownStatusPath   = "/_matrix/client/v3/user/@me:example.org/account_data/" + statusData
)

func queuedStatusSource(t *testing.T, transport statusTransport) (*Source, chan func()) {
	t.Helper()
	s, _ := testSynced()
	cli, err := mautrix.NewClient("http://127.0.0.1:1", "@me:example.org", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	cli.Client = &http.Client{Transport: transport}
	s.cli, s.statusContext = cli, t.Context()
	updates := make(chan func(), 32)
	s.SetUpdate(func(fn func()) { updates <- fn })
	return s, updates
}

func drainStatusUpdates(updates chan func()) {
	for {
		synctest.Wait()
		select {
		case fn := <-updates:
			fn()
		default:
			return
		}
	}
}

func syncedStatusText(s *Source, updates chan func(), text string) {
	s.onPresence(s.statusContext, presenceEvent(s.me.ID, event.PresenceUnavailable, text))
	(<-updates)()
}

func syncedStatusData(t *testing.T, s *Source, updates chan func(), st model.Status) {
	t.Helper()
	b, err := json.Marshal(storedStatusOf(st))
	if err != nil {
		t.Fatal(err)
	}
	s.onStatusData(s.statusContext, &event.Event{Content: event.Content{VeryRaw: b}})
	(<-updates)()
}

// The fake commits each PUT before releasing the reply; its GETs are
// independent of whatever snapshots we deliver once via sync.
type statusServer struct {
	t      *testing.T
	text   string
	data   storedStatus
	writes chan string
	hold   func(*http.Request) error
	mode   event.Presence
}

func (m *statusServer) do(r *http.Request) (*http.Response, error) {
	path := r.URL.Path
	if r.Method == http.MethodGet {
		switch path {
		case ownPresencePath:
			return statusResponse(r, mautrix.RespPresence{Presence: event.PresenceOnline, StatusMsg: m.text})
		case ownStatusPath:
			return statusResponse(r, m.data)
		}
	}
	if r.Method != http.MethodPut || (path != ownPresencePath && path != ownStatusPath) {
		m.t.Errorf("unexpected Matrix request: %s %s", r.Method, path)
		return nil, io.ErrUnexpectedEOF
	}
	if path == ownPresencePath {
		var body mautrix.ReqPresence
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		m.text = body.StatusMsg
		m.mode = body.Presence
	} else {
		var data storedStatus
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			return nil, err
		}
		m.data = data
	}
	m.writes <- path
	if m.hold != nil {
		if err := m.hold(r); err != nil {
			return nil, err
		}
	}
	return statusResponse(r, struct{}{})
}

func TestStatusQueueRejectsSameBodyEcho(t *testing.T) {
	for _, tc := range []struct{ name, text string }{{"text A", "A"}, {"empty A", ""}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := model.Status{Text: tc.text}
				if a.Text != "" {
					a.Until = time.Now().Add(time.Hour)
				}
				b := model.Status{Text: "B", Until: time.Now().Add(2 * time.Hour)}
				release := make(chan struct{})
				server := statusServer{t: t, writes: make(chan string, 8)}
				server.hold = func(r *http.Request) error {
					if (r.URL.Path == ownPresencePath && server.text == b.Text) || (r.URL.Path == ownStatusPath && server.data == storedStatusOf(b)) {
						<-release
					}
					return nil
				}
				s, updates := queuedStatusSource(t, server.do)
				s.SetStatus(a)
				drainStatusUpdates(updates)
				s.SetStatus(b)
				synctest.Wait()
				if len(server.writes) != 4 {
					close(release)
					t.Fatalf("first A and B must reach both endpoints: %d PUTs", len(server.writes))
				}
				s.SetStatus(a)
				syncedStatusText(s, updates, a.Text)
				syncedStatusData(t, s, updates, a)
				syncedStatusText(s, updates, b.Text)
				syncedStatusData(t, s, updates, b)
				drainStatusUpdates(updates)
				before, writes := s.Me().Status, len(server.writes)
				close(release)
				drainStatusUpdates(updates)
				if writes != 4 || before != a || s.Me().Status != a || server.text != a.Text || server.data != storedStatusOf(a) {
					t.Fatalf("queued A lost to old echoes: before=%+v after=%+v, before-release PUTs=%d, server=%q/%+v", before, s.Me().Status, writes, server.text, server.data)
				}
				// Even after successful PUT replies, an old event is not causal evidence.
				syncedStatusText(s, updates, b.Text)
				syncedStatusData(t, s, updates, b)
				drainStatusUpdates(updates)
				if got := s.Me().Status; got != a {
					t.Fatalf("delayed post-save echo displayed B: %+v", got)
				}
				server.text, server.data = b.Text, storedStatusOf(b)
				syncedStatusText(s, updates, b.Text)
				syncedStatusData(t, s, updates, b)
				drainStatusUpdates(updates)
				wantRemoteUntil := b.Until
				if a.Text == "" {
					wantRemoteUntil = time.Time{} // the last explicit A confirmed a clear
				}
				if got := s.Me().Status; got.Text != b.Text || !got.Until.Equal(wantRemoteUntil) {
					t.Fatalf("current remote edit was not accepted: %+v", got)
				}
			})
		})
	}
}

func TestStatusQueueStopsWithSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		release := make(chan struct{})
		server := statusServer{t: t, writes: make(chan string, 8)}
		canceled := make(chan string, 2)
		server.hold = func(r *http.Request) error {
			select {
			case <-release:
			case <-r.Context().Done():
				canceled <- r.URL.Path
				return r.Context().Err()
			}
			return nil
		}
		s, updates := queuedStatusSource(t, server.do)
		s.statusContext = ctx
		s.SetStatus(model.Status{Text: "in flight"})
		synctest.Wait()
		started := len(server.writes)
		s.SetStatus(model.Status{Text: "queued"})
		cancel()
		synctest.Wait()
		close(release)
		drainStatusUpdates(updates)
		if started != 2 || len(canceled) != 2 || len(server.writes) != 2 {
			t.Fatalf("session stop did not cancel in-flight requests and discard waiting PUTs: started=%d canceled=%d total=%d", started, len(canceled), len(server.writes))
		}
	})
}

func TestStatusQueueUsesCurrentPresenceMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		server := statusServer{t: t, writes: make(chan string, 4)}
		server.hold = func(r *http.Request) error {
			if r.URL.Path == ownPresencePath && server.text == "First" {
				<-release
			}
			return nil
		}
		s, updates := queuedStatusSource(t, server.do)
		s.SetStatus(model.Status{Text: "First"})
		synctest.Wait()
		firstMode := server.mode
		s.SetStatus(model.Status{Text: "Second"})
		s.SetSyncPresence(model.SyncPresencePassive)
		close(release)
		drainStatusUpdates(updates)
		if firstMode != event.PresenceOnline || server.mode != event.PresenceOffline || server.text != "Second" {
			t.Fatalf("queued PUT used wrong mode: first=%s last=%s/%q", firstMode, server.mode, server.text)
		}
		notices := 0
		s.OnNotify(func(model.Notice) { notices++ })
		s.roomOf("!dm").dm = true
		syncedStatusText(s, updates, "") // stale blank; indicator is still real sync data
		drainStatusUpdates(updates)
		if got := s.Me(); got.Presence != model.Away || got.Status.Text != "Second" || s.SyncPresence() != model.SyncPresencePassive || notices != 0 {
			t.Fatalf("blank sync confused mode, indicator, status or notices: %+v, mode=%v notices=%d", got, s.SyncPresence(), notices)
		}
		s.onMessage(t.Context(), liveMessage("!dm", "$status-test", "@friend:example.org", "DM in Passive", 0, nil))
		drainStatusUpdates(updates)
		if notices != 1 {
			t.Fatalf("Passive changed DM notices: %d", notices)
		}
	})
}

func TestStatusExpiryDoesNotWriteAfterDelayedReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := model.Status{Text: "Old", Until: time.Now().Add(time.Second)}
		remote := model.Status{Text: "Device B", Until: time.Now().Add(time.Hour)}
		release := make(chan struct{})
		server := statusServer{t: t, writes: make(chan string, 8)}
		server.hold = func(r *http.Request) error {
			if (r.URL.Path == ownPresencePath && server.text == old.Text) || (r.URL.Path == ownStatusPath && server.data == storedStatusOf(old)) {
				<-release
			}
			return nil
		}
		s, updates := queuedStatusSource(t, server.do)
		s.SetStatus(old)
		synctest.Wait()
		started := len(server.writes)
		time.Sleep(time.Second)
		drainStatusUpdates(updates)
		hidden := !s.Me().Status.Set(time.Now())
		server.text, server.data = remote.Text, storedStatusOf(remote)
		close(release)
		drainStatusUpdates(updates)
		if started != 2 || !hidden || len(server.writes) != 2 || server.text != remote.Text || server.data != storedStatusOf(remote) {
			t.Fatalf("expiry wrote or failed to hide the expired status: started=%d total=%d hidden=%t, server=%q/%+v", started, len(server.writes), hidden, server.text, server.data)
		}
		if got := s.Me().Status; got.Text != remote.Text || !got.Until.Equal(remote.Until) {
			t.Fatalf("post-queue read did not find B's change: %+v", got)
		}
	})
}

func TestStatusWriteReadsBackAfterLostReply(t *testing.T) {
	for _, path := range []string{ownPresencePath, ownStatusPath} {
		for _, committed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/committed=%t", path, committed), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					initial := model.Status{Text: "Initial", Until: time.Now().Add(time.Hour)}
					edit := model.Status{Text: initial.Text, Until: initial.Until.Add(time.Hour)}
					if path == ownPresencePath {
						edit.Text = "Edited"
					}
					server := statusServer{t: t, text: initial.Text, data: storedStatusOf(initial), writes: make(chan string, 8)}
					attempts, reads := 0, 0
					server.hold = func(r *http.Request) error {
						if r.URL.Path == path {
							return io.ErrUnexpectedEOF
						}
						return nil
					}
					s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
						if r.URL.Path == path {
							if r.Method == http.MethodPut {
								attempts++
								if !committed {
									return nil, io.ErrUnexpectedEOF
								}
							} else if r.Method == http.MethodGet {
								reads++
							}
						}
						return server.do(r)
					})
					s.savedStatus = initial
					s.setPresence(s.me.ID, "Me", model.Online, initial.Text, 0)
					s.SetStatus(edit)
					drainStatusUpdates(updates) // no status or account-data echo
					if got := s.Me().Status; got.Text != server.text || !got.Until.Equal(matchingExpiry(server.text, server.data)) || reads != 1 || attempts != 1 {
						t.Fatalf("lost PUT reply did not reconcile: local=%+v server=%q/%+v reads=%d PUT attempts=%d", got, server.text, server.data, reads, attempts)
					}
				})
			})
		}
	}
}

func TestStatusQueueKeepsLastAcknowledgementPerResource(t *testing.T) {
	for _, failed := range []string{"", ownPresencePath, ownStatusPath} {
		for _, committed := range []bool{false, true} {
			if failed == "" && committed {
				continue
			}
			name := "both acknowledged"
			if failed != "" {
				name = fmt.Sprintf("lost %s reply/committed=%t", failed, committed)
			}
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					first := model.Status{Text: "A", Until: time.Now().Add(time.Hour)}
					latest := model.Status{Text: "B"}
					want := first
					server := statusServer{t: t, writes: make(chan string, 4)}
					if failed == ownPresencePath {
						// The acknowledged metadata matters even when only the
						// previously observed public text can be shown.
						server.text = first.Text
					}
					if failed == ownStatusPath {
						want.Until = time.Time{} // a lost metadata reply is not confirmation
					}
					failLatest := false
					reads := 0
					server.hold = func(r *http.Request) error {
						if r.URL.Path == failed {
							return io.ErrUnexpectedEOF
						}
						return nil
					}
					s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
						if r.Method == http.MethodGet {
							reads++
							return nil, io.ErrUnexpectedEOF
						}
						if failLatest || (r.URL.Path == failed && !committed) {
							return nil, io.ErrUnexpectedEOF
						}
						return server.do(r)
					})
					if server.text != "" {
						syncedStatusText(s, updates, server.text)
					}
					s.SetStatus(first)
					synctest.Wait()
					if len(updates) != 1 {
						t.Fatalf("first completion not queued: %d updates", len(updates))
					}
					older := <-updates
					failLatest = true
					s.SetStatus(latest)
					synctest.Wait()
					if got := s.Me().Status; got != latest {
						t.Fatalf("first completion replaced the optimistic edit: %+v", got)
					}
					// A sync batch can delay the older publication. The worker
					// has already received its results in write order.
					(<-updates)()
					if got := s.Me().Status; got != want {
						t.Errorf("latest failure lost last acknowledgement: local=%+v want=%+v server=%q/%+v", got, want, server.text, server.data)
					}
					older()
					drainStatusUpdates(updates)
					for range 2 {
						time.Sleep(time.Second)
						drainStatusUpdates(updates)
					}
					if got := s.Me().Status; got != want || reads != 6 || s.statusCheck != nil {
						t.Fatalf("unavailable readback did not retain confirmed resources: local=%+v want=%+v reads=%d", got, want, reads)
					}
				})
			})
		}
	}
}

func matchingExpiry(text string, data storedStatus) time.Time {
	st := data.modelStatus()
	if text == statusMessage(st) {
		return st.Until
	}
	return time.Time{}
}

func TestStatusSameTextAfterConfirmedClearDoesNotReuseExpiry(t *testing.T) {
	for _, scenario := range []string{"current metadata", "late metadata", "stale cached metadata"} {
		t.Run(scenario, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := model.Status{Text: "Working", Until: time.Now().Add(time.Hour)}
				server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 4)}
				s, updates := queuedStatusSource(t, server.do)
				syncedStatusText(s, updates, old.Text)
				if scenario != "late metadata" {
					cached := old
					if scenario == "stale cached metadata" {
						cached.Until = old.Until.Add(-time.Minute)
					}
					syncedStatusData(t, s, updates, cached)
					if !s.Me().Status.Until.Equal(cached.Until) {
						t.Fatalf("original deadline did not load: %+v", s.Me().Status)
					}
				}
				server.text = ""
				syncedStatusText(s, updates, "")
				drainStatusUpdates(updates)
				if s.Me().Status.Text != "" {
					t.Fatalf("clear not confirmed: %+v", s.Me().Status)
				}

				server.text = old.Text // a different client sets the same text without expiry
				syncedStatusText(s, updates, old.Text)
				drainStatusUpdates(updates)
				syncedStatusData(t, s, updates, old) // the old metadata arrives (or repeats)
				drainStatusUpdates(updates)
				if got := s.Me().Status; got.Text != old.Text || !got.Until.IsZero() {
					t.Errorf("new status inherited old deadline: %+v", got)
				}
				time.Sleep(time.Hour)
				drainStatusUpdates(updates)
				if !s.Me().Status.Set(time.Now()) || len(server.writes) != 0 || server.data != storedStatusOf(old) {
					t.Fatalf("former deadline hid the new status or wrote to the server: local=%+v, writes=%d", s.Me().Status, len(server.writes))
				}
			})
		})
	}
}

func TestStatusOwnExpiryEditsAfterConfirmedClear(t *testing.T) {
	for _, local := range []bool{false, true} {
		t.Run(fmt.Sprintf("local=%t", local), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := model.Status{Text: "Working", Until: time.Now().Add(time.Hour)}
				server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 4)}
				s, updates := queuedStatusSource(t, server.do)
				syncedStatusData(t, s, updates, old)
				syncedStatusText(s, updates, old.Text)
				server.text = ""
				syncedStatusText(s, updates, "")
				drainStatusUpdates(updates)
				want := old
				if local {
					s.SetStatus(want) // even an identical payload can be a new explicit local save
				} else {
					want.Until = old.Until.Add(time.Hour)
					// This stale metadata event must not change what the server kept.
					syncedStatusData(t, s, updates, want)
					drainStatusUpdates(updates)
					server.text = old.Text
					syncedStatusText(s, updates, old.Text)
					drainStatusUpdates(updates)
					if got := s.Me().Status; got.Text != old.Text || !got.Until.IsZero() {
						t.Errorf("stale account-data event supplied an expiry: %+v", got)
					}
					server.data = storedStatusOf(want)
					syncedStatusData(t, s, updates, want)
				}
				drainStatusUpdates(updates)
				wantDisplay := want
				if !local {
					wantDisplay.Until = time.Time{} // remote metadata cannot prove a new timed status after a clear
				}
				if got := s.Me().Status; got.Text != wantDisplay.Text || !got.Until.Equal(wantDisplay.Until) {
					t.Fatalf("wrong expiry after clear: got %+v, want %+v", got, wantDisplay)
				}
				if !local && len(server.writes) != 0 {
					t.Fatalf("remote expiry was applied via %d unexpected writes", len(server.writes))
				}
			})
		})
	}
}

func TestStatusStartupReadCannotSuppressBlankSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		startup, confirm := make(chan struct{}), make(chan struct{})
		releaseStartup, releaseConfirm := make(chan struct{}), make(chan struct{})
		reads := 0
		s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet || r.URL.Path != ownPresencePath {
				t.Errorf("unexpected Matrix request: %s %s", r.Method, r.URL.Path)
				return nil, io.ErrUnexpectedEOF
			}
			reads++
			if reads == 1 {
				close(startup)
				<-releaseStartup
				return statusResponse(r, mautrix.RespPresence{Presence: event.PresenceOnline, StatusMsg: "Old"})
			}
			close(confirm)
			<-releaseConfirm
			return statusResponse(r, mautrix.RespPresence{Presence: event.PresenceUnavailable})
		})
		s.setPresence(s.me.ID, "Me", model.Online, "Old", 0)
		go s.fetchPresence(t.Context())
		(<-updates)() // snapshot startup revision
		<-startup
		syncedStatusText(s, updates, "")
		<-confirm
		close(releaseStartup)
		(<-updates)() // startup response arrives at the dispatcher first
		close(releaseConfirm)
		drainStatusUpdates(updates)
		if got := s.Me(); got.Status.Text != "" || got.Presence != model.Away || reads != 2 {
			t.Fatalf("startup response suppressed the newer clear: %+v, GETs=%d", got, reads)
		}
	})
}
