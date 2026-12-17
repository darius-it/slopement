package login

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"maunium.net/go/mautrix"

	"slopement/kit"
	"slopement/matrix"
)

// fakePasswordServer is a homeserver that takes password logins, with
// ada/hunter2 the one that works.
func fakePasswordServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/_matrix/client/v3/login" && r.Method == http.MethodGet:
			json.NewEncoder(w).Encode(map[string]any{"flows": []map[string]string{{"type": "m.login.password"}}})
		case r.URL.Path == "/_matrix/client/v3/login" && r.Method == http.MethodPost:
			var req map[string]any
			json.NewDecoder(r.Body).Decode(&req)
			ident, _ := req["identifier"].(map[string]any)
			if req["password"] != "hunter2" || ident["user"] != "ada" {
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]any{"errcode": "M_FORBIDDEN", "error": "no"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"user_id": "@ada:example.org", "device_id": "PWDEV", "access_token": "pw-token",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestSignInPassword drives the whole screen: type a server, probe it,
// fill the form, sign in; a wrong password shows one quiet line, the
// right one hands the session over.
func TestSignInPassword(t *testing.T) {
	defer matrix.Isolate(t.TempDir())()
	srv := fakePasswordServer(t)
	l := New()
	posted := make(chan func(), 16)
	l.SetUpdate(func(f func()) { posted <- f })
	signed := make(chan *matrix.Session, 1)
	l.OnSignedIn = func(s *matrix.Session, _ *mautrix.Client) { signed <- s }

	tt := ui.NewTester(l.View, 800, 600)
	tt.Frame()

	// Type the server and probe it.
	focusField(t, tt, "Other server")
	tt.Type(srv.URL)
	tt.Key(0, ui.KeyEnter)
	drain(t, posted, 5*time.Second)
	tt.Frame()
	if !tt.HasText("Username") || !tt.HasText("Password") {
		t.Fatal("the password step did not come up after the probe")
	}

	// A wrong password is one quiet line, and the form stays.
	focusField(t, tt, "Username")
	tt.Type("ada")
	focusField(t, tt, "Password")
	tt.Type("nope")
	tt.Key(0, ui.KeyEnter)
	drain(t, posted, 5*time.Second)
	tt.Frame()
	if !tt.HasText("Wrong username or password.") {
		t.Fatal("the wrong password has no quiet line")
	}

	// The right one signs in.
	l.st.Pass = ""
	focusField(t, tt, "Password")
	tt.Type("hunter2")
	tt.Key(0, ui.KeyEnter)
	drain(t, posted, 5*time.Second)
	tt.Frame()
	select {
	case s := <-signed:
		if s.UserID != "@ada:example.org" || s.DeviceID != "PWDEV" {
			t.Fatalf("session = %+v", s)
		}
	default:
		t.Fatal("the session never came back")
	}
}

func TestResumeUsesLastAccountWithoutPrompt(t *testing.T) {
	defer matrix.Isolate(t.TempDir())()
	srv := fakePasswordServer(t)
	server, err := matrix.Probe(t.Context(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := matrix.LoginPassword(t.Context(), server, "ada", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if err := matrix.SetLastUsed(string(saved.UserID)); err != nil {
		t.Fatal(err)
	}
	l := New()
	posted := make(chan func(), 1)
	l.SetUpdate(func(f func()) { posted <- f })
	var opened *matrix.Session
	var client *mautrix.Client
	l.OnSignedIn = func(s *matrix.Session, cli *mautrix.Client) { opened, client = s, cli }
	if !l.Resume() {
		t.Fatal("startup did not try the saved account")
	}
	select {
	case finish := <-posted:
		finish()
	case <-time.After(5 * time.Second):
		t.Fatal("the saved login did not finish")
	}
	if opened == nil || opened.UserID != saved.UserID || opened.DeviceID != saved.DeviceID || client == nil || client.DeviceID != saved.DeviceID {
		t.Fatalf("wrong startup session: %+v; busy=%v", opened, l.st.Busy)
	}
}

func TestResumeStaysBusyUntilAccountOpens(t *testing.T) {
	defer matrix.Isolate(t.TempDir())()
	srv := fakePasswordServer(t)
	server, err := matrix.Probe(t.Context(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := matrix.LoginPassword(t.Context(), server, "ada", "hunter2"); err != nil {
		t.Fatal(err)
	}
	l := New()
	posted := make(chan func(), 2)
	l.SetUpdate(func(f func()) { posted <- f })
	var openings int
	l.OnSignedIn = func(*matrix.Session, *mautrix.Client) { openings++ }
	if !l.Resume() {
		t.Fatal("no saved login tried")
	}
	select {
	case f := <-posted:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("no saved login returned")
	}
	if openings != 1 || !l.st.Busy || l.Resume() {
		t.Fatal("another sign-in could start before the account opened")
	}
	tt := ui.NewTester(l.View, 800, 600)
	tt.Frame()
	if !tt.HasText("Opening account…") || tt.HasText("Where is your account?") {
		t.Fatal("the chooser should not appear while opening a saved account")
	}
	l.Fail("The keychain is locked")
	(<-posted)()
	tt.Frame()
	if l.st.Busy || !tt.HasText("The keychain is locked") || !tt.HasText("Where is your account?") {
		t.Fatal("could not retry after the account failed to open")
	}
}

// TestContinueWithoutToken is the saved login whose keychain entry is
// gone: the quiet line says to sign in again, and nothing else happens.
func TestContinueWithoutToken(t *testing.T) {
	defer matrix.Isolate(t.TempDir())()
	l := New()
	posted := make(chan func(), 16)
	l.SetUpdate(func(f func()) { posted <- f })
	// A session no tokens were ever saved for.
	l.sessions = append(l.sessions, &matrix.Session{UserID: "@nobody:example.org", DeviceID: "X", ServerName: "example.org"})
	l.st.Saved = append(l.st.Saved, kit.SavedLogin{User: "@nobody:example.org", Server: "example.org"})

	tt := ui.NewTester(l.View, 800, 600)
	tt.Frame()
	if err := tt.Click("@nobody:example.org"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for done := false; !done; {
		select {
		case f := <-posted:
			f()
			tt.Frame()
		case <-time.After(50 * time.Millisecond):
			done = true
		case <-deadline:
			t.Fatal("the continue never came back")
		}
	}
	if !tt.HasText("Sign in again — this login has no token.") {
		t.Fatalf("err line = %q", l.st.Err)
	}
}

// TestBusyIgnoresActions pins the one-sign-in-at-a-time guard: while a
// sign-in is in flight, clicks start nothing.
func TestBusyIgnoresActions(t *testing.T) {
	l := New()
	l.st.Saved = append(l.st.Saved, kit.SavedLogin{User: "@x:example.org", Server: "example.org"})
	var posts int
	l.SetUpdate(func(f func()) { posts++; f() })
	l.st.Busy = true

	tt := ui.NewTester(l.View, 800, 600)
	tt.Frame()
	if err := tt.Click("@x:example.org"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if posts != 0 {
		t.Fatalf("%d sign-ins started while one was already in flight", posts)
	}
}
func focusField(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTextField && a.Name == label {
			tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
			return
		}
	}
	t.Fatalf("no text input named %q", label)
}

// drain applies what the background work posted, until a moment passes
// with nothing new.
func drain(t *testing.T, posted chan func(), within time.Duration) {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case f := <-posted:
			f()
		case <-time.After(50 * time.Millisecond):
			return
		case <-deadline:
			t.Fatal("the background work never came back")
		}
	}
}
