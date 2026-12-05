package api_test

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// brokenConn is a ResponseWriter whose body writes fail, as when the client has gone away.
type brokenConn struct {
	header  http.Header
	headers []int
}

func (b *brokenConn) Header() http.Header       { return b.header }
func (b *brokenConn) WriteHeader(code int)      { b.headers = append(b.headers, code) }
func (b *brokenConn) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestFailedWriteOfAStartedResponseIsNotA500(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{Logger: testLogger(&buf), Health: stubHealth{readyReport(true)}})
	for _, path := range []string{"/livez", "/readyz"} {
		buf.Reset()
		w := &brokenConn{header: http.Header{}}
		h.ServeHTTP(w, newReq(t, http.MethodGet, path, nil))
		if len(w.headers) != 1 || w.headers[0] != 200 {
			t.Errorf("%s: WriteHeader calls %v, want exactly [200]", path, w.headers)
		}
		if strings.Contains(buf.String(), `"level":"ERROR"`) || strings.Contains(buf.String(), `"status":500`) {
			t.Errorf("%s: a dropped client was logged as a server error: %s", path, buf.String())
		}
		if !strings.Contains(buf.String(), "response write failed") {
			t.Errorf("%s: the failed write was not logged: %s", path, buf.String())
		}
	}
}
