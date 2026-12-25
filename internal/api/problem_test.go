package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

type problemBody struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	RequestID string `json:"requestId"`
	Errors    []struct {
		Path string `json:"path"`
		Rule string `json:"rule"`
	} `json:"errors"`
}

// decodeProblem checks the content type and the request id and returns the body.
func decodeProblem(t *testing.T, header http.Header, body []byte) problemBody {
	t.Helper()
	if ct := header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	var p problemBody
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("problem body %q: %v", body, err)
	}
	if p.RequestID == "" || p.RequestID != header.Get("X-Request-Id") {
		t.Fatalf("requestId %q, X-Request-Id %q: want equal and non-empty", p.RequestID, header.Get("X-Request-Id"))
	}
	if p.Type != "about:blank" || p.Title == "" || p.Detail == "" {
		t.Fatalf("problem = %+v, want type about:blank and a generic title and detail", p)
	}
	return p
}

// errorHandler serves err through the ErrorWriter behind the RequestID middleware.
func errorHandler(ew *api.ErrorWriter, err error) http.Handler {
	return api.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ew.Write(w, r, err) }))
}

func TestTypedErrorsMapToTheirStatus(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{errs.ErrNotFound, 404},
		{errs.ErrConflict, 409},
		{errs.ErrUnauthorized, 401},
		{errs.ErrForbidden, 403},
		{errs.ErrTooLarge, 413},
		{errs.ErrUnsupported, 415},
		{errs.ErrUnavailable, 503},
		{&errs.ValidationError{Fields: []errs.FieldError{{Path: "/name", Rule: "maxLength"}}}, 400},
		{&errs.RateLimitedError{RetryAfter: 1500 * time.Millisecond}, 429},
		{errors.New("disk on fire at /data/cassetta.db"), 500},
		{fmt.Errorf("load user %q: %w", "alice", errs.ErrNotFound), 404},
	}
	ew := api.NewErrorWriter(nil)
	titles := map[int]string{}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.err), func(t *testing.T) {
			rec := serve(t, errorHandler(ew, tc.err), newReq(t, http.MethodGet, "/", nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
			if p.Status != tc.status {
				t.Fatalf("body status = %d, want %d", p.Status, tc.status)
			}
			if prev, ok := titles[tc.status]; ok && prev != p.Title {
				t.Fatalf("status %d has two titles: %q and %q (must be generic per status)", tc.status, prev, p.Title)
			}
			titles[tc.status] = p.Title
			for _, leak := range []string{"alice", "/data", "disk", "fire"} {
				if bytes.Contains(rec.Body.Bytes(), []byte(leak)) {
					t.Fatalf("body %s leaks %q", rec.Body, leak)
				}
			}
		})
	}
}

func TestFixed5xxSet(t *testing.T) {
	ew := api.NewErrorWriter(nil)
	for status, title := range map[int]string{500: "Something went wrong", 503: "Service temporarily unavailable"} {
		err := errors.New("boom")
		if status == 503 {
			err = errs.ErrUnavailable
		}
		rec := serve(t, errorHandler(ew, err), newReq(t, http.MethodGet, "/", nil))
		if p := decodeProblem(t, rec.Header(), rec.Body.Bytes()); p.Title != title {
			t.Errorf("%d title = %q, want %q", status, p.Title, title)
		}
	}
	for _, status := range []int{501, 502, 504, 599, 418, 0} {
		rec := serve(t, api.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ew.WriteStatus(w, r, status)
		})), newReq(t, http.MethodGet, "/", nil))
		if rec.Code != 500 {
			t.Errorf("WriteStatus(%d) = %d, want 500 (outside the fixed set)", status, rec.Code)
		}
	}
}

func TestValidationErrorListsFieldsAndRules(t *testing.T) {
	err := &errs.ValidationError{Fields: []errs.FieldError{{Path: "/name", Rule: "maxLength"}, {Path: "limit", Rule: "maximum"}}}
	rec := serve(t, errorHandler(api.NewErrorWriter(nil), err), newReq(t, http.MethodGet, "/", nil))
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	got := []string{}
	for _, e := range p.Errors {
		got = append(got, e.Path+":"+e.Rule)
	}
	if !slices.Equal(got, []string{"/name:maxLength", "limit:maximum"}) {
		t.Fatalf("errors = %v", got)
	}
}

// A ValidationError of a problem type of its own is sent as that type, with its fixed title and detail, and keeps
// its errors list.
func TestValidationErrorCanBeOfItsOwnProblemType(t *testing.T) {
	err := &errs.ValidationError{
		Type:   errs.ProblemUsernameMismatch,
		Fields: []errs.FieldError{{Path: "confirmUsernameMismatch", Rule: "usernameMismatch"}},
	}
	rec := serve(t, errorHandler(api.NewErrorWriter(nil), err), newReq(t, http.MethodPost, "/", nil))
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status %d, Content-Type %q: want 400 application/problem+json", rec.Code, rec.Header().Get("Content-Type"))
	}
	var p problemBody
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	type head struct {
		Type, Title     string
		Status          int
		Detail, Request string
	}
	want := head{
		Type:   "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#username-mismatch",
		Title:  "Username mismatch",
		Status: http.StatusBadRequest,
		Detail: "The file is of another ListenBrainz user than the account's. Upload it again with " +
			"confirmUsernameMismatch=true to use it anyway.",
		Request: rec.Header().Get("X-Request-Id"),
	}
	got := head{p.Type, p.Title, p.Status, p.Detail, p.RequestID}
	if got != want || want.Request == "" {
		t.Fatalf("problem = %+v\nwant %+v", got, want)
	}
	if len(p.Errors) != 1 || p.Errors[0].Path != "confirmUsernameMismatch" || p.Errors[0].Rule != "usernameMismatch" {
		t.Fatalf("errors = %+v", p.Errors)
	}
}

// A conflict the client can act on is of its own problem type (ADR-0025), with a fixed title and detail and nothing of
// the error's text; any other conflict stays generic (TestTypedErrorsMapToTheirStatus).
func TestConflictsOfTheirOwnProblemType(t *testing.T) {
	for _, tc := range []struct {
		err                 error
		name, title, detail string
	}{
		{
			errs.ErrBusy, "job-running", "Another job is running",
			"An upload, an import, a restore, a sync, a timezone change or the work after a start is running. " +
				"Try again when it ends.",
		},
		{
			errs.ErrSetupRequired, "setup-required", "Setup required",
			"No ListenBrainz account is set up yet. Finish the setup first.",
		},
		{
			errs.ErrAccountChanged, "account-changed", "Account changed",
			"The ListenBrainz account changed during the upload. Nothing else was changed; upload the file again.",
		},
		{
			errs.ErrNotEnoughSpace, "not-enough-space", "Not enough disk space",
			"The disk has too little free space for the restore. Nothing was changed; free some space, then try again.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := fmt.Errorf("user alice at /data/cassetta.lock: %w", tc.err)
			rec := serve(t, errorHandler(api.NewErrorWriter(nil), err), newReq(t, http.MethodPost, "/", nil))
			if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusConflict || ct != "application/problem+json" {
				t.Fatalf("status %d, Content-Type %q: want 409 application/problem+json", rec.Code, ct)
			}
			want := fmt.Sprintf(`{"type":%q,"title":%q,"status":409,"detail":%q,"requestId":%q}`,
				problemURI(tc.name), tc.title, tc.detail, rec.Header().Get("X-Request-Id"))
			if !sameJSON(t, rec.Body.String(), want) {
				t.Fatalf("body = %s\nwant %s", rec.Body, want)
			}
		})
	}
}

// problemURI is the URI of the problem type named name (docs/api/problems.md).
func problemURI(name string) string {
	return "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#" + name
}

// A type the api does not know is sent as the generic 400: never a URI made of an unlisted name.
func TestAnUnknownProblemTypeStaysGeneric(t *testing.T) {
	err := &errs.ValidationError{Type: "no-such-type", Fields: []errs.FieldError{{Path: "q", Rule: "invalid"}}}
	rec := serve(t, errorHandler(api.NewErrorWriter(nil), err), newReq(t, http.MethodGet, "/", nil))
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	if p.Status != http.StatusBadRequest || p.Title != "Bad request" || len(p.Errors) != 1 {
		t.Fatalf("problem = %+v, want the generic 400 with its errors", p)
	}
}

func TestRateLimitedSetsRetryAfter(t *testing.T) {
	rec := serve(t, errorHandler(api.NewErrorWriter(nil), &errs.RateLimitedError{RetryAfter: 1500 * time.Millisecond}),
		newReq(t, http.MethodGet, "/", nil))
	if got := rec.Header().Get("Retry-After"); got != "2" {
		t.Fatalf("Retry-After = %q, want 2 (rounded up)", got)
	}
}

// representationHeaders describe a response body; a problem replaces that body, so none of them may survive.
var representationHeaders = map[string]string{
	"Content-Encoding":    "gzip",
	"Content-Disposition": `attachment; filename="backup.zip"`,
	"Content-Range":       "bytes 0-9/100",
	"Content-Language":    "sl",
	"Content-Location":    "/elsewhere",
	"ETag":                `"v1"`,
	"Last-Modified":       "Mon, 01 Jan 2024 00:00:00 GMT",
	"Accept-Ranges":       "bytes",
	"Expires":             "Mon, 01 Jan 2124 00:00:00 GMT",
}

func setRepresentationHeaders(w http.ResponseWriter) {
	for k, v := range representationHeaders {
		w.Header().Set(k, v)
	}
}

func assertNoRepresentationHeaders(t *testing.T, h http.Header) {
	t.Helper()
	for k := range representationHeaders {
		if v := h.Get(k); v != "" {
			t.Errorf("problem carries %s: %q", k, v)
		}
	}
}

// A handler that set headers for its own body and then fails: the problem must not be labelled with them.
func TestProblemDropsTheHandlersRepresentationHeaders(t *testing.T) {
	ew := api.NewErrorWriter(nil)
	for _, tc := range []struct {
		name string
		h    http.Handler
	}{
		{"error", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			setRepresentationHeaders(w)
			w.Header().Set("Allow", "GET") // a header of the problem itself stays
			ew.Write(w, r, errs.ErrNotFound)
		})},
		{"panic", api.Recover(ew)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			setRepresentationHeaders(w)
			w.Header().Set("Allow", "GET")
			panic("boom")
		}))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, api.RequestID(tc.h), newReq(t, http.MethodGet, "/", nil))
			decodeProblem(t, rec.Header(), rec.Body.Bytes())
			assertNoRepresentationHeaders(t, rec.Header())
			if rec.Header().Get("Allow") != "GET" {
				t.Errorf("Allow = %q, want it kept", rec.Header().Get("Allow"))
			}
		})
	}
}

// Retry-After is at least 1: 0 invites a tight retry loop and a negative value is invalid (RFC 9110).
func TestRetryAfterIsAtLeastOneSecond(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Second, -time.Nanosecond, time.Nanosecond} {
		rec := serve(t, errorHandler(api.NewErrorWriter(nil), &errs.RateLimitedError{RetryAfter: d}),
			newReq(t, http.MethodGet, "/", nil))
		if got := rec.Header().Get("Retry-After"); got != "1" {
			t.Errorf("RetryAfter %v: Retry-After = %q, want 1", d, got)
		}
	}
}
