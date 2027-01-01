package matrix

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"golang.org/x/net/http2"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// Private nicknames and notes about people are one account data event,
// com.slopement.person_notes: MXID → {nick, note}. Only the user's own
// sessions read it: nobody else sees what they call someone. (Account data is
// not end-to-end encrypted: the user's homeserver can read it.)

const personNotesData = "com.slopement.person_notes"

var personNotesType = event.Type{Type: personNotesData, Class: event.AccountDataEventType}

type storedNote struct {
	Nick string `json:"nick,omitempty"`
	Note string `json:"note,omitempty"`
}

type personNoteChange struct {
	mxid    string
	edit    model.PersonNoteEdit
	onError func(model.PersonNoteSaveFailure)
}

// personNoteSync serializes reads and writes. Sync events only invalidate the
// data: their snapshots cannot tell us whether they preceded a pending edit.
// The generation also covers callbacks already waiting for the UI thread.
type personNoteSync struct {
	mu         sync.Mutex
	ctx        context.Context // account lifetime, not an individual /sync run
	generation uint64
	running    bool
	edits      []personNoteChange
}

// startPersonNotes fetches notes on resume, even if sync has nothing to send.
func (s *Source) startPersonNotes(ctx context.Context) {
	s.noteSync.mu.Lock()
	s.noteSync.ctx = ctx
	s.noteSync.mu.Unlock()
	s.queuePersonNotes(nil)
}

// PersonNotes is the nicknames and notes the user gave, by MXID. UI thread;
// read only.
func (s *Source) PersonNotes() map[string]model.PersonNote { return s.personNotes }

// EditPersonNote shows the selected changes at once and queues them in the
// order the user saved them. The displayed snapshot is never written back.
func (s *Source) EditPersonNote(mxid string, edit model.PersonNoteEdit) {
	s.EditPersonNoteWithError(mxid, edit, nil)
}

// EditPersonNoteWithError reports sanitized save errors on the UI thread.
func (s *Source) EditPersonNoteWithError(mxid string, edit model.PersonNoteEdit, onError func(model.PersonNoteSaveFailure)) {
	if !edit.SetNick && !edit.SetNote {
		return
	}
	edit.Nick, edit.Note = strings.TrimSpace(edit.Nick), strings.TrimSpace(edit.Note)
	change := personNoteChange{mxid, edit, onError}
	s.queuePersonNotes(&change)
	next := make(map[string]model.PersonNote, len(s.personNotes)+1)
	maps.Copy(next, s.personNotes)
	if n := edit.Apply(next[mxid]); n == (model.PersonNote{}) {
		delete(next, mxid)
	} else {
		next[mxid] = n
	}
	s.personNotes = next
	s.changed()
}

func (s *Source) onPersonNotes(_ context.Context, _ *event.Event) {
	s.queuePersonNotes(nil)
}

func (s *Source) queuePersonNotes(change *personNoteChange) {
	if s.cli == nil {
		return
	}
	q := &s.noteSync
	q.mu.Lock()
	defer q.mu.Unlock()
	ctx := q.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	q.generation++
	if change != nil {
		q.edits = append(q.edits, *change)
	}
	if !q.running {
		q.running = true
		go s.runPersonNotes(ctx)
	}
}

func (s *Source) runPersonNotes(ctx context.Context) {
	// Even an error from the server could echo private note contents.
	ctx = zerolog.New(io.Discard).WithContext(ctx)
	q := &s.noteSync
	var backoff time.Duration
	retriedAuth := false
	// The account owns this worker. On logout there is no next save to run.
	for ctx.Err() == nil {
		q.mu.Lock()
		generation, saving := q.generation, len(q.edits) > 0
		var change personNoteChange
		if saving {
			change = q.edits[0]
		}
		q.mu.Unlock()

		// Read before each queued edit, and again after the last PUT. Matrix
		// offers no compare-and-swap: another device can still write between
		// this GET and our PUT.
		var stored map[string]storedNote
		var err error
		if saving && !validPersonNotesID(change.mxid) {
			err = errors.New("invalid private note target")
		} else {
			stored, err = s.readPersonNotes(ctx)
		}
		if retryPersonNotesRead(err) {
			backoff = nextPersonNotesRetry(backoff)
			if !waitPersonNotesRetry(ctx, backoff) {
				return
			}
			continue
		}

		q.mu.Lock()
		if generation != q.generation {
			q.mu.Unlock()
			continue // a save or sync invalidated this read
		}
		if !saving {
			q.running = false
			q.mu.Unlock()
			s.publishPersonNotes(ctx, generation, stored, err == nil)
			return
		}
		q.mu.Unlock()

		dispatched := false
		if err == nil {
			old := stored[change.mxid]
			n := change.edit.Apply(model.PersonNote{Nick: old.Nick, Note: old.Note})
			if n == (model.PersonNote{}) {
				delete(stored, change.mxid)
			} else {
				stored[change.mxid] = storedNote{Nick: n.Nick, Note: n.Note}
			}
			dispatched, err = s.writePersonNotesOnce(ctx, stored)
			if !dispatched && errors.Is(err, mautrix.ErrFailedToRefreshToken) && retryPersonNotesRead(err) {
				// Preparation failed before the account-data transport ran.
				// Keep the edit; even here the payload needs a fresh rebase.
				backoff = nextPersonNotesRetry(backoff)
				if !waitPersonNotesRetry(ctx, backoff) {
					return
				}
				continue
			}
			var httpErr mautrix.HTTPError
			if dispatched && !retriedAuth && errors.Is(err, mautrix.MUnknownToken) &&
				errors.As(err, &httpErr) && httpErr.IsStatus(http.StatusUnauthorized) {
				// A definite token refusal did not write. Allow one fresh GET
				// and rebase, using the SDK's current or refreshed token.
				retriedAuth = true
				continue
			}
		}
		// An ambiguous write is never retried, but still gets read back.
		retriedAuth = false
		backoff = 0
		if err != nil && ctx.Err() == nil {
			debugf("private nickname or note save did not return success")
			if change.onError != nil {
				result := model.PersonNoteSaveUnconfirmed
				if !dispatched || definitePersonNotesRefusal(err) {
					result = model.PersonNoteNotSaved
				}
				s.post(func() {
					if ctx.Err() == nil {
						change.onError(result)
					}
				})
			}
		}
		q.mu.Lock()
		q.edits[0] = personNoteChange{}
		q.edits = q.edits[1:]
		if len(q.edits) == 0 {
			q.edits = nil
		}
		q.mu.Unlock()
	}
}

func definitePersonNotesRefusal(err error) bool {
	var httpErr mautrix.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Response == nil {
		return false
	}
	switch httpErr.Response.StatusCode {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
		http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusTooManyRequests:
		return true
	default:
		return false
	}
}

func nextPersonNotesRetry(previous time.Duration) time.Duration {
	return min(max(250*time.Millisecond, 2*previous), 4*time.Second)
}

func waitPersonNotesRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

// Only the copied client for this PUT uses this transport. Entering it does
// not prove any bytes arrived, but from here on the mutation is possible.
type personNotesPutTransport struct {
	next       http.RoundTripper
	dispatched bool
}

func (t *personNotesPutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.dispatched = true
	return t.next.RoundTrip(req)
}

func (s *Source) personNotesURL() string {
	return s.cli.BuildClientURL("v3", "user", s.cli.UserID, "account_data", personNotesData)
}

// Both halves of a snapshot edit must address the same resource. A redirect
// can return plausible notes or a 404 for some other resource.
func (s *Source) personNotesClient() http.Client {
	client := *s.cli.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

func (s *Source) writePersonNotesOnce(ctx context.Context, stored map[string]storedNote) (bool, error) {
	payload, err := json.Marshal(stored)
	if err != nil {
		return false, err
	}
	// Also limit the nested refresh to one SDK attempt. If it fails, retry
	// at the edit boundary, not inside the SDK with the old PUT body waiting.
	c, cancel := context.WithTimeout(mautrix.WithMaxRetries(ctx, 0), 30*time.Second)
	defer cancel()
	// Keep the account's transport and the SDK's locked token refresh. A
	// non-rewindable body blocks the SDK's M_UNKNOWN_TOKEN replay (which
	// bypasses MaxAttempts) and prevents net/http replaying a sent body.
	client := s.personNotesClient()
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	transport := &personNotesPutTransport{next: base}
	client.Transport = transport
	_, resp, err := s.cli.MakeFullRequestWithResp(c, mautrix.FullRequest{
		Method:        http.MethodPut,
		URL:           s.personNotesURL(),
		Headers:       http.Header{"Content-Type": {"application/json"}},
		RequestBody:   io.NopCloser(bytes.NewReader(payload)),
		RequestLength: int64(len(payload)),
		MaxAttempts:   1,
		Client:        &client,
	})
	if err == nil && resp.StatusCode != http.StatusOK {
		// Matrix confirms an account-data PUT with 200. In particular,
		// 202 only accepts work; it does not prove it was committed.
		err = errors.New("private notes write was not confirmed")
	}
	return transport.dispatched, err
}

func (s *Source) readPersonNotes(ctx context.Context) (map[string]storedNote, error) {
	c, cancel := context.WithTimeout(mautrix.WithMaxRetries(ctx, 0), 15*time.Second)
	defer cancel()
	client := s.personNotesClient()
	body, resp, err := s.cli.MakeFullRequestWithResp(c, mautrix.FullRequest{
		Method: http.MethodGet, URL: s.personNotesURL(),
		MaxAttempts: 1, Client: &client,
	})
	full := resp != nil && len(resp.Header.Values("Content-Range")) == 0
	if err != nil {
		// The outer response belongs to the no-redirect GET, not a nested
		// token refresh. The SDK's error code alone does not validate its body.
		if full && resp.StatusCode == http.StatusNotFound && personNotesAbsent(body) {
			return make(map[string]storedNote), nil
		}
		return nil, err
	}
	if !full || resp.StatusCode != http.StatusOK {
		return nil, errInvalidPersonNotesSnapshot
	}
	return parsePersonNotesSnapshot(body)
}

func personNotesAbsent(body []byte) bool {
	var missing struct {
		Code    string  `json:"errcode"`
		Message *string `json:"error"`
	}
	return json.Unmarshal(body, &missing) == nil && missing.Code == "M_NOT_FOUND" && missing.Message != nil
}

var errInvalidPersonNotesSnapshot = errors.New("invalid private notes snapshot")

func validPersonNotesID(mxid string) bool {
	// Keep historical localparts, but never accept NUL in an MXID.
	localpart, homeserver, err := id.UserID(mxid).Parse()
	if err != nil || len(mxid) > id.UserIDMaxLength || strings.IndexByte(localpart, 0) >= 0 {
		return false
	}
	server := id.ParseServerName(homeserver)
	if server == nil || server.Port > 65535 {
		return false
	}
	// The SDK's server-name regex checks spelling, not the IP ranges.
	switch server.Type {
	case id.ServerNameIPv6:
		addr, err := netip.ParseAddr(server.Host)
		return err == nil && addr.Is6()
	case id.ServerNameIPv4:
		for part := range strings.SplitSeq(server.Host, ".") {
			if _, err := strconv.ParseUint(part, 10, 8); err != nil {
				return false
			}
		}
	}
	return true
}

func parsePersonNotesSnapshot(body []byte) (map[string]storedNote, error) {
	// JSON v2 rejects duplicate keys and invalid Unicode. Pointers distinguish
	// null fields from strings, and map keys let us reject fields a PUT would lose.
	var records map[string]map[string]*string
	if err := json.Unmarshal(body, &records); err != nil || records == nil {
		return nil, errInvalidPersonNotesSnapshot
	}
	notes := make(map[string]storedNote, len(records))
	for mxid, fields := range records {
		if !validPersonNotesID(mxid) {
			return nil, errInvalidPersonNotesSnapshot
		}
		var note storedNote
		for key, value := range fields {
			if value == nil {
				return nil, errInvalidPersonNotesSnapshot
			}
			switch key {
			case "nick":
				note.Nick = *value
			case "note":
				note.Note = *value
			default:
				return nil, errInvalidPersonNotesSnapshot
			}
		}
		// A record without either value is represented by an absent key.
		if note == (storedNote{}) {
			return nil, errInvalidPersonNotesSnapshot
		}
		notes[mxid] = note
	}
	return notes, nil
}

func retryPersonNotesRead(err error) bool {
	if errors.Is(err, mautrix.ErrOAuthInvalidGrant) || errors.Is(err, mautrix.ErrOAuthInvalidClient) {
		return false
	}
	var httpErr mautrix.HTTPError
	if errors.As(err, &httpErr) && httpErr.Response != nil {
		status := httpErr.Response.StatusCode
		// A known failure status takes precedence over a truncated error body.
		if status < 200 || status >= 300 {
			return status == http.StatusTooManyRequests || status >= 500 && status <= 599
		}
	}
	// A peer can abort one HTTP/2 stream without closing the connection.
	// Match transient reset codes here, not the global network classifier.
	var stream http2.StreamError
	if errors.As(err, &stream) {
		switch stream.Code {
		case http2.ErrCodeInternal, http2.ErrCodeRefusedStream, http2.ErrCodeCancel:
			return true
		}
	}
	// A closed HTTP/1 connection can surface as a wrapped EOF, not a net.Error.
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, context.DeadlineExceeded) || isNetworkError(err)
}

func (s *Source) publishPersonNotes(ctx context.Context, generation uint64, stored map[string]storedNote, confirmed bool) {
	notes := make(map[string]model.PersonNote, len(stored))
	for k, v := range stored {
		notes[k] = model.PersonNote{Nick: v.Nick, Note: v.Note}
	}
	s.post(func() {
		q := &s.noteSync
		q.mu.Lock()
		defer q.mu.Unlock()
		if ctx.Err() != nil || generation != q.generation {
			return
		}
		if confirmed {
			s.confirmedPersonNotes = notes
		}
		s.personNotes = s.confirmedPersonNotes
	})
}

var (
	_ model.PrivateNotes          = (*Source)(nil)
	_ model.PrivateNoteSaveErrors = (*Source)(nil)
)
