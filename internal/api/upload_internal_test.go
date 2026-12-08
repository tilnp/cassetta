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
