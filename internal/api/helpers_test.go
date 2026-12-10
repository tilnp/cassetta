package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newReq is httptest.NewRequest bound to the test's context.
func newReq(t *testing.T, method, target string, body io.Reader) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), method, target, body)
}

// serve runs one request through h and returns the recorded response.
func serve(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// problemFields lists a 400 problem's errors as path:rule.
func problemFields(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	got := []string{}
	for _, e := range p.Errors {
		got = append(got, e.Path+":"+e.Rule)
	}
	return got
}
