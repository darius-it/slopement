package matrix

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"maunium.net/go/mautrix"
)

func TestRTCDiscoverLiveKitFromHomeserver(t *testing.T) {
	for _, tc := range []struct {
		name, versions, path, reply, want string
	}{
		{
			name: "stable v1.20", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports",
			reply: `{"transports":[{"type":"org.example.future"},{"type":"m.livekit","url":"wss://sfu.example.invalid/rtc-service"},{"type":"m.livekit","url":"wss://later.example.invalid"}]}`,
			want:  "wss://sfu.example.invalid/rtc-service",
		},
		{
			name: "prefer stable when advertised", versions: `{"versions":["v1.19"],"unstable_features":{"org.matrix.msc4143":true,"org.matrix.msc4143.stable":true}}`,
			path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"wss://sfu.example.invalid"}]}`, want: "wss://sfu.example.invalid",
		},
		{
			name: "advertised MSC endpoint", versions: `{"versions":["v1.19"],"unstable_features":{"org.matrix.msc4143":true}}`,
			path:  "/_matrix/client/unstable/org.matrix.msc4143/rtc/transports",
			reply: `{"rtc_transports":[{"type":"livekit","url":"wss://sfu.example.invalid"}]}`, want: "wss://sfu.example.invalid",
		},
		{
			name: "stable transport name on the MSC endpoint", versions: `{"versions":["v1.17"],"unstable_features":{"org.matrix.msc4143":true}}`,
			path:  "/_matrix/client/unstable/org.matrix.msc4143/rtc/transports",
			reply: `{"rtc_transports":[{"type":"m.livekit","url":"wss://relay.example.invalid"}]}`, want: "wss://relay.example.invalid",
		},
		{name: "no server capability", versions: `{"versions":["v1.19"]}`},
		{
			name: "legacy OpenID issuer is not an SFU", versions: `{"versions":["v1.19"],"unstable_features":{"org.matrix.msc4143":true}}`,
			path:  "/_matrix/client/unstable/org.matrix.msc4143/rtc/transports",
			reply: `{"rtc_transports":[{"type":"livekit","livekit_service_url":"https://issuer.example.invalid"}]}`,
		},
		{name: "plaintext SFU", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"ws://sfu.example.invalid"}]}`},
		{name: "userinfo", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"wss://sfu.example.invalid@other.example.invalid"}]}`},
		{name: "query", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"wss://sfu.example.invalid?extra=1"}]}`},
		{name: "fragment", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"wss://sfu.example.invalid#"}]}`},
		{
			name: "no downgrade on incompatible stable response", versions: `{"versions":["v1.20"],"unstable_features":{"org.matrix.msc4143":true}}`,
			path: "/_matrix/client/v1/rtc/transports", reply: `{"rtc_transports":[{"type":"livekit","url":"wss://sfu.example.invalid"}]}`,
		},
		{name: "duplicate fields", versions: `{"versions":["v1.20"]}`, path: "/_matrix/client/v1/rtc/transports", reply: `{"transports":[{"type":"m.livekit","url":"wss://wrong.example.invalid","url":"wss://sfu.example.invalid"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			serve := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer fixture" {
					t.Error("invalid discovery request")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch r.URL.Path {
				case "/_matrix/client/versions":
					fmt.Fprint(w, tc.versions)
				case tc.path:
					fmt.Fprint(w, tc.reply)
				default:
					t.Errorf("unexpected homeserver endpoint: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer serve.Close()
			cli, err := mautrix.NewClient(serve.URL, "@caller:example.invalid", "fixture")
			if err != nil {
				t.Fatal(err)
			}
			cli.Client = serve.Client()
			cli.SpecVersions = &mautrix.RespVersions{}
			got, err := discoverRTCLiveKit(t.Context(), cli)
			if tc.want != "" && (err != nil || got.url != tc.want) {
				t.Fatalf("expected homeserver's compatible SFU, got %q (%v)", got.url, err)
			}
			if tc.want == "" && (err == nil || got.url != "") {
				t.Fatal("incompatible reply authorized a transport")
			}
			wantRequests := int32(2)
			if tc.path == "" {
				wantRequests = 1
			}
			if requests.Load() != wantRequests || len(cli.SpecVersions.Versions) != 0 {
				t.Fatal("discovery retried unexpectedly or updated the shared SDK version cache")
			}
		})
	}
}

func TestRTCDiscoveryRejectsRedirectOrOversizedResponse(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		t.Run(fmt.Sprintf("oversized=%v", oversized), func(t *testing.T) {
			var forwarded atomic.Int32
			target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				forwarded.Add(1)
				fmt.Fprint(w, `{"transports":[{"type":"m.livekit","url":"wss://other.example.invalid"}]}`)
			}))
			defer target.Close()
			serve := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/_matrix/client/versions" {
					fmt.Fprint(w, `{"versions":["v1.20"]}`)
					return
				}
				if oversized {
					fmt.Fprint(w, strings.Repeat(" ", 65536)+`{"transports":[{"type":"m.livekit","url":"wss://sfu.example.invalid"}]}`)
					return
				}
				http.Redirect(w, r, target.URL+"/unexpected", http.StatusTemporaryRedirect)
			}))
			defer serve.Close()
			cli, err := mautrix.NewClient(serve.URL, "@caller:example.invalid", "fixture")
			if err != nil {
				t.Fatal(err)
			}
			cli.Client = serve.Client()
			if got, err := discoverRTCLiveKit(t.Context(), cli); err == nil || got.url != "" || forwarded.Load() != 0 {
				t.Fatal("discovery accepted a non-authoritative response or followed a redirect")
			}
		})
	}
}

func TestRTCCanceledAndNonHTTPSDiscoveryNeverRequests(t *testing.T) {
	var requests atomic.Int32
	serve := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer serve.Close()
	cli, err := mautrix.NewClient(serve.URL, "@caller:example.invalid", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := discoverRTCLiveKit(t.Context(), cli); err == nil {
		t.Fatal("insecure homeserver allowed")
	}
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer tlsServer.Close()
	cli, err = mautrix.NewClient(tlsServer.URL, "@caller:example.invalid", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	cli.Client = tlsServer.Client()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := discoverRTCLiveKit(ctx, cli); err == nil || requests.Load() != 0 {
		t.Fatal("discovery contacted an insecure or canceled homeserver")
	}
}
