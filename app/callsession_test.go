package app

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"slopement/calls"
	"slopement/model"
)

// The page's address carries what Element Call needs as a widget, and the
// host page forwards only the call origin's messages.
func TestCallWidgetURL(t *testing.T) {
	u := callWidgetURL(model.CallIdentity{UserID: "@me:x", DeviceID: "D", BaseURL: "https://x"}, "!r:x", "w1", "start_call", true)
	if !strings.HasPrefix(u, callOrigin+"/room#?") {
		t.Fatalf("url %s", u)
	}
	q, err := url.ParseQuery(strings.TrimPrefix(u, callOrigin+"/room#?"))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"embed": "true", "widgetId": "w1", "roomId": "!r:x", "userId": "@me:x", "deviceId": "D",
		"baseUrl": "https://x", "parentUrl": callHostURL, "skipLobby": "true", "confineToRoom": "true", "intent": "start_call"} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if lobby := callWidgetURL(model.CallIdentity{}, "!r", "w", "start_call", false); !strings.Contains(lobby, "skipLobby=false") {
		t.Fatalf("with the lobby on the page is not told to skip it: %s", lobby)
	}
	page := callHostPage(u, false)
	if !strings.Contains(page, "e.origin !== ORIGIN") || !strings.Contains(page, "e.source !== f.contentWindow") {
		t.Fatal("the host page does not check where messages come from")
	}
	if strings.Contains(page, "CallBridge.Log") {
		t.Fatal("the click trace is in a page made without debug")
	}
	// With debug the page traces where clicks go.
	traced := callHostPage(u, true)
	for _, want := range []string{"CallBridge.Log", `addEventListener("blur"`, "pointerdown", "the call page loaded"} {
		if !strings.Contains(traced, want) {
			t.Errorf("the debug page has no %q", want)
		}
	}
}

func TestDisabledCallPermissionsRefuseMedia(t *testing.T) {
	for _, origin := range []string{callOrigin, callOrigin + "/", callHostOrigin, callHostOrigin + "/"} {
		req := mygo.PermissionRequest{Origin: origin, Permissions: []mygo.Permission{mygo.PermissionMicrophone, mygo.PermissionCamera}}
		if allowCallPermission(req) {
			t.Errorf("camera and microphone granted to disabled call origin %q", origin)
		}
	}
}

func TestCallPermissionsRejectOtherOriginsAndNonMedia(t *testing.T) {
	for _, req := range []mygo.PermissionRequest{
		{Origin: callOrigin + "/"}, // Android's host may strip unrecognized resources
		{Origin: callHostOrigin, Permissions: []mygo.Permission{mygo.PermissionCamera, "unknown"}},
		{Origin: callOrigin + ".example/", Permissions: []mygo.Permission{mygo.PermissionMicrophone}},
		{Origin: callOrigin + "/room", Permissions: []mygo.Permission{mygo.PermissionCamera}},
		{Origin: callOrigin + ":8443/", Permissions: []mygo.Permission{mygo.PermissionCamera}},
		{Origin: "http://call.element.io/", Permissions: []mygo.Permission{mygo.PermissionMicrophone}},
		{Origin: callOrigin + "/", Permissions: []mygo.Permission{mygo.PermissionMicrophone, mygo.PermissionGeolocation}},
		{Origin: callHostOrigin, Permissions: []mygo.Permission{mygo.PermissionNotifications}},
	} {
		if allowCallPermission(req) {
			t.Errorf("unexpected grant for %+v", req)
		}
	}
}

// Even an active session cannot make the disabled bridge answer.
func TestDisabledCallBridgeDoesNotRoute(t *testing.T) {
	var b CallBridge
	activeCall.Store(nil)
	if got := b.Post(context.Background(), `{}`); got != nil {
		t.Fatal("answered with no call")
	}
	s := &callSession{host: calls.NewHost("w", nil)}
	activeCall.Store(s)
	defer activeCall.Store(nil)
	got := b.Post(context.Background(), `{"api":"fromWidget","requestId":"1","action":"supported_api_versions","widgetId":"w","data":{}}`)
	if got != nil {
		t.Fatalf("disabled session answered: %v", got)
	}
}
