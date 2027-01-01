package matrix

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix"
	"slopement/model"
)

// B confirms a clear and pauses. A can then save a timed status, or save it,
// clear it again, and reuse the text from a client that writes only presence.
// When B next polls, both endpoints and the delivered events are identical.
func TestStatusAfterConfirmedClearCannotProveRemoteDeadline(t *testing.T) {
	for _, text := range []string{"Working", "Different text"} {
		t.Run(text, func(t *testing.T) {
			var traces [2][]byte
			type observation struct {
				status     model.Status
				stillShown bool
				wrote      bool
			}
			var results [2]observation
			for i, presenceOnlyReplacement := range []bool{false, true} {
				synctest.Test(t, func(t *testing.T) {
					old := model.Status{Text: "Working", Until: time.Now().Add(time.Hour)}
					renewed := model.Status{Text: text, Until: old.Until.Add(time.Hour)}
					server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 8)}
					var trace bytes.Buffer
					observer, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
						switch r.URL.Path {
						case ownPresencePath:
							fmt.Fprintf(&trace, "%s presence %q\n", r.Method, server.text)
						case ownStatusPath:
							fmt.Fprintf(&trace, "%s metadata %+v\n", r.Method, server.data)
						}
						return server.do(r)
					})
					writer, writerUpdates := queuedStatusSource(t, server.do)
					writer.cli.DeviceID, writer.cli.AccessToken = "DEVICE_A", "fixture-A"
					observer.cli.DeviceID, observer.cli.AccessToken = "DEVICE_B", "fixture-B"
					syncedStatusText(observer, updates, old.Text)
					syncedStatusData(t, observer, updates, old)
					presenceOnly := func(msg string) {
						t.Helper()
						if err := writer.cli.SetPresence(t.Context(), mautrix.ReqPresence{Presence: "online", StatusMsg: msg}); err != nil {
							t.Fatal(err)
						}
					}
					presenceOnly("")
					syncedStatusText(observer, updates, "")
					drainStatusUpdates(updates)
					if got := observer.Me().Status; got.Text != "" {
						t.Fatalf("B didn't see the first clear: %+v", got)
					}

					// Simulate a single later sync of the latest values. A really
					// saves via the production path; the second clear/reuse can
					// take place entirely between B's polls.
					writer.SetStatus(renewed)
					drainStatusUpdates(writerUpdates)
					if presenceOnlyReplacement {
						presenceOnly("")
						presenceOnly(text)
					}
					explicitWrites := len(server.writes)
					fmt.Fprintf(&trace, "sync %q %+v\n", server.text, server.data)
					syncedStatusText(observer, updates, server.text)
					drainStatusUpdates(updates)
					syncedStatusData(t, observer, updates, renewed)
					drainStatusUpdates(updates)
					observed := observer.Me().Status
					time.Sleep(time.Until(renewed.Until))
					drainStatusUpdates(updates)
					results[i] = observation{
						status:     observed,
						stillShown: observer.Me().Status.Set(time.Now()),
						wrote:      len(server.writes) != explicitWrites || server.text != text || server.data != storedStatusOf(renewed),
					}
					traces[i] = trace.Bytes()
				})
			}
			if !bytes.Equal(traces[0], traces[1]) {
				t.Errorf("B could distinguish two histories by the requests or responses:\ngenuine:\n%s\nreplacement:\n%s", traces[0], traces[1])
			} else {
				t.Logf("B saw the same responses for a timed save and for a presence-only replacement:\n%s", traces[0])
			}
			for i, result := range results {
				if result.status.Text != text || !result.status.Until.IsZero() || !result.stillShown || result.wrote {
					t.Errorf("presence-only replacement=%t: B showed %+v, still visible after deadline=%t, wrote=%t", i == 1, result.status, result.stillShown, result.wrote)
				}
			}
		})
	}
}
