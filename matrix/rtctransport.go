package matrix

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"maunium.net/go/mautrix"
)

type rtcLiveKitTransport struct {
	url string
}

var (
	errRTCUnavailable = errors.New("no compatible MatrixRTC transport on this homeserver")
	matrixRTCVersion  = mautrix.MustParseSpecVersion("v1.20")
)

// discoverRTCLiveKit reads the local homeserver's MatrixRTC transports. It
// does not contact the SFU, request credentials, start a call or open devices.
func discoverRTCLiveKit(ctx context.Context, cli *mautrix.Client) (rtcLiveKitTransport, error) {
	if cli == nil || cli.Client == nil || !rtcURL(cli.HomeserverURL, "https") || ctx.Err() != nil {
		return rtcLiveKitTransport{}, errRTCUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := *cli.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	logger := zerolog.New(io.Discard)
	ctx = logger.WithContext(ctx)
	get := func(out any, path ...any) bool {
		body, resp, err := cli.MakeFullRequestWithResp(ctx, mautrix.FullRequest{
			Method: http.MethodGet, URL: cli.BuildClientURL(path...), Client: &client,
			MaxAttempts: 1, ResponseSizeLimit: 64 << 10, Logger: &logger,
		})
		return err == nil && resp != nil && resp.StatusCode == http.StatusOK &&
			ctx.Err() == nil && json.Unmarshal(body, out) == nil
	}

	// The current SDK's RTCTransports response only decodes the MSC shape
	// and omits the SFU URL. Reuse its feature flags and request/auth code,
	// but decode the v1.20 or advertised MSC schema without mutating cli.
	var versions mautrix.RespVersions
	if !get(&versions, "versions") {
		return rtcLiveKitTransport{}, errRTCUnavailable
	}
	type transport struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	var transports []transport
	const liveKit = "m.livekit"
	legacy := false
	switch {
	case versions.ContainsGreaterOrEqual(matrixRTCVersion) || versions.Supports(mautrix.FeatureStableMatrixRTC):
		var stable struct {
			Transports []transport `json:"transports"`
		}
		if !get(&stable, "v1", "rtc", "transports") {
			return rtcLiveKitTransport{}, errRTCUnavailable
		}
		transports = stable.Transports
	case versions.Supports(mautrix.FeatureUnstableMatrixRTC):
		var proposal struct {
			Transports []transport `json:"rtc_transports"`
		}
		if !get(&proposal, "unstable", "org.matrix.msc4143", "rtc", "transports") {
			return rtcLiveKitTransport{}, errRTCUnavailable
		}
		transports, legacy = proposal.Transports, true
	}
	for _, tr := range transports {
		// The MSC endpoint can return the stable transport name too (as
		// Synapse does when both endpoint versions share the same config).
		if tr.Type != liveKit && !(legacy && tr.Type == string(mautrix.RTCTransportTypeLivekit)) {
			continue
		}
		if strings.Contains(tr.URL, "#") {
			continue
		}
		u, err := url.Parse(tr.URL)
		if err == nil && rtcURL(u, "wss") && ctx.Err() == nil {
			return rtcLiveKitTransport{url: tr.URL}, nil
		}
	}
	return rtcLiveKitTransport{}, errRTCUnavailable
}

func rtcURL(u *url.URL, scheme string) bool {
	return u != nil && u.Scheme == scheme && u.Hostname() != "" && u.Opaque == "" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}
