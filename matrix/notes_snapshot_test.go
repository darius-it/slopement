package matrix

import (
	"io"
	"maps"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"

	"slopement/model"
)

func TestPersonNotesRequiresCompleteSnapshotBeforeWrite(t *testing.T) {
	const found, missing = http.StatusOK, http.StatusNotFound
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		rangePart string
		truncated bool
		empty     bool // no existing notes to preserve
		wantPUT   bool
	}{
		{name: "existing object with optional fields and historical ID", wantPUT: true},
		{name: "empty object", status: found, body: " \n{}\t", empty: true, wantPUT: true},
		{name: "genuine missing", status: missing, body: `{"errcode":"M_NOT_FOUND","error":"Missing","extension":true}`, empty: true, wantPUT: true},
		{name: "null snapshot", status: found, body: `null`},
		{name: "empty body", status: found},
		{name: "non-object", status: found, body: `[]`},
		{name: "truncated JSON", status: found, body: `{"@kai:example.org":{"note":`},
		{name: "truncated response retries from a fresh GET", status: found, body: `{}`, truncated: true, wantPUT: true},
		{name: "trailing JSON", status: found, body: `{} {}`},
		{name: "partial success status", status: http.StatusPartialContent, body: `{}`},
		{name: "200 with partial content header", status: found, body: `{}`, rangePart: "bytes 0-1/100"},
		{name: "null unrelated record", status: found, body: `{"@kai:example.org":{"note":"Untouched note"},"@ada:example.org":null}`},
		{name: "empty record", status: found, body: `{"@ada:example.org":{}}`},
		{name: "record with no saved text", status: found, body: `{"@ada:example.org":{"note":""}}`},
		{name: "non-object record", status: found, body: `{"@ada:example.org":[]}`},
		{name: "non-user key", status: found, body: `{"other":{"note":"Keep me"}}`},
		{name: "NUL in user key", status: found, body: `{"@a\u0000da:example.org":{"note":"Keep me"}}`},
		{name: "bracketed non-IPv6 host", status: found, body: `{"@ada:[face]":{"note":"Malformed record"}}`},
		{name: "out-of-range IPv4 octet", status: found, body: `{"@ada:999.0.0.1":{"note":"Malformed record"}}`},
		{name: "out-of-range port", status: found, body: `{"@ada:example.org:99999":{"note":"Malformed record"}}`},
		{name: "partial record with null field", status: found, body: `{"@kai:example.org":{"note":null,"nick":"Before"}}`},
		{name: "partial record with wrong field type", status: found, body: `{"@ada:example.org":{"note":"Unrelated record","nick":false}}`},
		{name: "unknown field would be discarded", status: found, body: `{"@ada:example.org":{"note":"Unrelated record","extra":"Keep me"}}`},
		{name: "case variant of field", status: found, body: `{"@ada:example.org":{"Note":"Unrelated record"}}`},
		{name: "duplicate user", status: found, body: `{"@ada:example.org":{"note":"First"},"\u0040ada:example.org":{"note":"Second"}}`},
		{name: "duplicate field", status: found, body: `{"@ada:example.org":{"note":"First","\u006eote":"Second"}}`},
		{name: "invalid UTF-8", status: found, body: "{\"@ada:example.org\":{\"note\":\"\xff\"}}"},
		{name: "invalid Unicode escape", status: found, body: `{"@ada:example.org":{"note":"\uD800"}}`},
		{name: "bare 404", status: missing, body: `Not Found`},
		{name: "wrong Matrix code", status: missing, body: `{"errcode":"M_FORBIDDEN","error":"Denied"}`},
		{name: "wrong status with valid Matrix body", status: http.StatusForbidden, body: `{"errcode":"M_NOT_FOUND","error":"Missing"}`},
		{name: "missing error message", status: missing, body: `{"errcode":"M_NOT_FOUND"}`},
		{name: "wrong case error member", status: missing, body: `{"errcode":"M_NOT_FOUND","Error":"Missing"}`},
		{name: "false error message", status: missing, body: `{"errcode":"M_NOT_FOUND","error":false}`},
		{name: "null error message", status: missing, body: `{"errcode":"M_NOT_FOUND","error":null}`},
		{name: "duplicate error code", status: missing, body: `{"errcode":"M_FORBIDDEN","errcode":"M_NOT_FOUND","error":"Missing"}`},
		{name: "trailing error body", status: missing, body: `{"errcode":"M_NOT_FOUND","error":"Missing"} {}`},
		{name: "truncated error with complete JSON prefix", status: missing, body: `{"errcode":"M_NOT_FOUND","error":"Missing"}`, truncated: true},
		{name: "404 with partial content header", status: missing, body: `{"errcode":"M_NOT_FOUND","error":"Missing"}`, rangePart: "bytes 0-46/100"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initial := map[string]storedNote{
				notePerson:            {Nick: "Before", Note: "Untouched note"},
				otherNotePerson:       {Note: "Unrelated note – 日本語"},
				"@Legacy:example.org": {Nick: "Historical record"},
				"@v6:[::1]:8448":      {Nick: "IPv6 record"},
				"@v4:127.0.0.1:8448":  {Nick: "IPv4 record"},
			}
			if tc.empty {
				initial = nil
			}
			var reads, puts atomic.Int32
			cli, observer := noteTestServer(t, initial, func(w http.ResponseWriter, _ *http.Request) bool {
				if reads.Add(1) == 2 && tc.status != 0 {
					if tc.rangePart != "" {
						w.Header().Set("Content-Range", tc.rangePart)
					}
					if tc.truncated {
						w.Header().Set("Content-Length", strconv.Itoa(len(tc.body)+1))
					}
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
					return false
				}
				return true
			}, func(map[string]storedNote) { puts.Add(1) })
			src, posted := noteTestSource(t, cli)
			src.startPersonNotes(t.Context())
			awaitNoteTest(t, posted)()
			var failures []model.PersonNoteSaveFailure
			src.EditPersonNoteWithError(notePerson, model.PersonNoteEdit{Nick: "Local edit", SetNick: true}, func(failure model.PersonNoteSaveFailure) {
				failures = append(failures, failure)
			})
			awaitNoteTest(t, posted)()
			if len(failures) > 0 {
				awaitNoteTest(t, posted)() // allow readback to restore the confirmed state
			}

			want := maps.Clone(initial)
			var wantPUT int32
			if tc.wantPUT {
				wantPUT = 1
				if want == nil {
					want = make(map[string]storedNote)
				}
				entry := want[notePerson]
				entry.Nick = "Local edit"
				want[notePerson] = entry
			}
			if got := readNotesWithObserver(t, observer); !maps.Equal(got, want) || puts.Load() != wantPUT {
				t.Fatalf("fresh observer sees %v after %d PUTs; want %v after %d PUTs", got, puts.Load(), want, wantPUT)
			}
			wantReads := int32(3) // startup, preflight, readback
			if tc.status == found && tc.truncated {
				// A truncated success is a transient transport failure. The
				// next GET must retry rather than use the complete-looking prefix.
				wantReads++
			}
			if reads.Load() != wantReads {
				t.Fatalf("GET count = %d, want %d", reads.Load(), wantReads)
			}
			if tc.wantPUT && len(failures) != 0 || !tc.wantPUT && (len(failures) != 1 || failures[0] != model.PersonNoteNotSaved) {
				t.Fatalf("wrong save outcomes: %v", failures)
			}
			if got, entry := src.PersonNotes()[notePerson], want[notePerson]; got != (model.PersonNote{Nick: entry.Nick, Note: entry.Note}) {
				t.Fatalf("reconciled note = %v, want %v", got, entry)
			}
		})
	}
}

func TestPersonNotesInvalidTargetDoesNotPoisonNextSave(t *testing.T) {
	initial := map[string]storedNote{notePerson: {Nick: "Before", Note: "Untouched note"}}
	var puts atomic.Int32
	cli, observer := noteTestServer(t, initial, nil, func(map[string]storedNote) { puts.Add(1) })
	src, posted := noteTestSource(t, cli)
	src.startPersonNotes(t.Context())
	awaitNoteTest(t, posted)()

	const invalid = "not-an-mxid"
	var failures []model.PersonNoteSaveFailure
	src.EditPersonNoteWithError(invalid, model.PersonNoteEdit{Nick: "Invalid target", SetNick: true}, func(failure model.PersonNoteSaveFailure) {
		failures = append(failures, failure)
	})
	awaitNoteTest(t, posted)() // failure outcome
	awaitNoteTest(t, posted)() // readback restores the confirmed state
	if _, ok := src.PersonNotes()[invalid]; ok {
		t.Fatal("invalid edit persisted in the local snapshot")
	}
	if got := readNotesWithObserver(t, observer); !maps.Equal(got, initial) || puts.Load() != 0 {
		t.Fatalf("invalid edit should not send: observer %v, PUTs %d", got, puts.Load())
	}
	if len(failures) != 1 || failures[0] != model.PersonNoteNotSaved {
		t.Fatalf("invalid edit outcome %v, want one definite refusal", failures)
	}

	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "Valid edit", SetNick: true})
	awaitNoteTest(t, posted)()
	want := map[string]storedNote{notePerson: {Nick: "Valid edit", Note: "Untouched note"}}
	if got := readNotesWithObserver(t, observer); !maps.Equal(got, want) || puts.Load() != 1 {
		t.Fatalf("observer after valid edit = %v, PUTs %d; want %v and one PUT", got, puts.Load(), want)
	}
}

func TestPersonNotesRejectsLossyEditEncoding(t *testing.T) {
	const person = "@a\uFFFD:example.org"
	for _, tc := range []struct {
		name string
		mxid string
		edit model.PersonNoteEdit
	}{
		{"invalid MXID would alias a stored record", "@a\xff:example.org", model.PersonNoteEdit{Nick: "Must not replace", SetNick: true}},
		{"invalid nickname bytes", person, model.PersonNoteEdit{Nick: "new\xffnick", SetNick: true}},
		{"invalid note bytes", person, model.PersonNoteEdit{Note: "new\xffnote", SetNote: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initial := map[string]storedNote{person: {Nick: "Before", Note: "Untouched note"}}
			var puts atomic.Int32
			cli, observer := noteTestServer(t, initial, nil, func(map[string]storedNote) { puts.Add(1) })
			src, posted := noteTestSource(t, cli)
			src.startPersonNotes(t.Context())
			awaitNoteTest(t, posted)()
			var failures []model.PersonNoteSaveFailure
			src.EditPersonNoteWithError(tc.mxid, tc.edit, func(failure model.PersonNoteSaveFailure) {
				failures = append(failures, failure)
			})
			awaitNoteTest(t, posted)()
			if len(failures) != 0 {
				awaitNoteTest(t, posted)()
			}
			if got := readNotesWithObserver(t, observer); !maps.Equal(got, initial) || puts.Load() != 0 {
				t.Fatalf("observer = %v after %d PUTs, want %v after zero PUTs", got, puts.Load(), initial)
			}
			if len(failures) != 1 || failures[0] != model.PersonNoteNotSaved {
				t.Fatalf("save outcomes = %v, want one NotSaved", failures)
			}
		})
	}
}
