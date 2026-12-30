package matrix

import (
	"bytes"
	"time"
)

// How far an upload is, for the message that is waiting on it: counted as the
// request body is read onto the network. The screen hears of it a few times a
// second at most, not once per packet.

const (
	progressEvery = 100 * time.Millisecond
	progressStep  = 0.02
	// progressMost is as far as a body can say: the rest is the server's
	// answer, and a ring that is full but stays would look stuck.
	progressMost = 0.99
)

// progressBody is an upload's request body. It can seek, so a request that is
// retried starts over (and so does what it reports).
type progressBody struct {
	*bytes.Reader
	report func(float32)
	last   float32
	at     time.Time
}

func (p *progressBody) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	if size := p.Size(); n > 0 && size > 0 {
		done := min(float32(size-int64(p.Len()))/float32(size), progressMost)
		moved := done - p.last
		if moved < 0 || (moved >= progressStep && time.Since(p.at) >= progressEvery) || (done == progressMost && moved > 0) {
			p.last, p.at = done, time.Now()
			p.report(done)
		}
	}
	return n, err
}

// Close does nothing: it makes the body one mautrix keeps open to retry.
func (p *progressBody) Close() error { return nil }

// beginUpload is a file going up, from its start: also on another try.
func (r *room) beginUpload(local string) {
	if i := r.indexOf(local); i >= 0 && r.events[i].Pending {
		r.events[i].Uploading, r.events[i].Uploaded = true, 0
	}
}

// setUpload says how far the file of a message still being sent is. A report
// that arrives after the upload ended changes nothing.
func (r *room) setUpload(local string, done float32) {
	if i := r.indexOf(local); i >= 0 && r.events[i].Uploading {
		r.events[i].Uploaded = done
	}
}

// endUpload is the file arrived (or given up on): no more ring.
func (r *room) endUpload(local string) {
	if i := r.indexOf(local); i >= 0 {
		r.events[i].Uploading, r.events[i].Uploaded = false, 0
	}
}
