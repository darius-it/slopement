package matrix

import (
	"bytes"
	"io"
	"testing"

	"slopement/model"
)

// The body says how far it has been read, never "all of it" before the server
// has answered, and starts over when the request is retried.
func TestUploadProgressBody(t *testing.T) {
	var got []float32
	data := make([]byte, 1000)
	p := &progressBody{Reader: bytes.NewReader(data), report: func(v float32) { got = append(got, v) }}
	buf := make([]byte, 400)
	for {
		p.at = p.at.Add(-progressEvery) // as if time had passed between reads
		if _, err := p.Read(buf); err == io.EOF {
			break
		}
	}
	if len(got) != 3 || got[0] != 0.4 || got[1] != 0.8 || got[2] != progressMost {
		t.Fatalf("reported %v", got)
	}
	got = nil
	if _, err := p.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	_, _ = p.Read(buf[:100])
	if len(got) != 1 || got[0] != 0.1 {
		t.Fatalf("after a retry: %v", got)
	}
}

// A report that comes after the upload ended does not bring the ring back.
func TestUploadProgressEnds(t *testing.T) {
	r := &room{events: []model.Event{{ID: "local", Pending: true, Uploading: true}}}
	r.setUpload("local", 0.5)
	if r.events[0].Uploaded != 0.5 {
		t.Fatalf("%+v", r.events[0])
	}
	r.endUpload("local")
	r.setUpload("local", 0.9)
	if r.events[0].Uploading || r.events[0].Uploaded != 0 {
		t.Fatalf("%+v", r.events[0])
	}
}
