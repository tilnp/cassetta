package api

import (
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// An upload past its absolute limit between two reads fails as a deadline, the same error the connection gives when
// the limit ends a read: the service answers both with a 400, never as a client's hang-up.
func TestUploadBodyPastItsEndIsADeadline(t *testing.T) {
	u := newUploadBody(httptest.NewRecorder(), io.NopCloser(strings.NewReader("PK\x03\x04")), uploadLimits{max: 10, idle: time.Second, total: -time.Second})
	if _, err := u.Read(make([]byte, 4)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("err = %v, want os.ErrDeadlineExceeded", err)
	}
}

// deadlineWriter records the connection deadlines set through http.ResponseController.
type deadlineWriter struct {
	*httptest.ResponseRecorder
	read, write time.Time
}

func (d *deadlineWriter) SetReadDeadline(t time.Time) error  { d.read = t; return nil }
func (d *deadlineWriter) SetWriteDeadline(t time.Time) error { d.write = t; return nil }

// When the body ends, the write deadline moves to cover the service's checks and its wait for the job lock, then
// the answer: an upload that ends at its absolute limit still gets its answer after a full wait. Reads after the end
// move nothing back.
func TestTheBodysEndMovesTheWriteDeadline(t *testing.T) {
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	l := uploadLimits{max: 100, idle: time.Second, total: 2 * time.Second, check: time.Hour}
	u := newUploadBody(w, io.NopCloser(strings.NewReader("PK\x03\x04 the rest")), l)
	start := time.Now()
	if _, err := io.Copy(io.Discard, u); err != nil {
		t.Fatal(err)
	}
	if want := start.Add(time.Hour + WriteTimeout); w.write.Before(want) {
		t.Fatalf("write deadline %v after the body's end, want at least %v", w.write.Sub(start), want.Sub(start))
	}
	write := w.write
	if n, err := u.Read(make([]byte, 4)); n != 0 || !errors.Is(err, io.EOF) || !w.write.Equal(write) {
		t.Fatalf("a read after the end: %d, %v; write deadline moved by %v", n, err, w.write.Sub(write))
	}
}
