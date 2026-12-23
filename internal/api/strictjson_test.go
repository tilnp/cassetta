package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/services/auth"
)

func strictChain(t testing.TB, limit int64) http.Handler {
	t.Helper()
	v, err := api.NewValidator(loadTestSpec(t), api.NewErrorWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	ew := api.NewErrorWriter(nil)
	return api.RequestID(api.StrictJSON(t.Context(), limit, ew)(v.Middleware(echo)))
}

func TestStrictJSON(t *testing.T) {
	h := strictChain(t, 64)
	cases := []struct {
		name, body string
		status     int
		rule       string
	}{
		{"valid", `{"name":"ok"}`, 200, ""},
		{"valid with whitespace after", "{\"name\":\"ok\"}\n  ", 200, ""},
		{"trailing data", `{"name":"ok"}{"name":"x"}`, 400, "trailingData"},
		{"trailing garbage", `{"name":"ok"} zz`, 400, "trailingData"},
		{"invalid JSON", `{"name":`, 400, "parse"},
		{"unknown field", `{"name":"ok","admin":true}`, 400, "additionalProperties"},
		{"over the cap", `{"name":"` + strings.Repeat("a", 100) + `"}`, 413, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, h, postThing(t, tc.body))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.status, rec.Body)
			}
			if tc.status == 200 {
				if rec.Body.String() != tc.body {
					t.Fatalf("handler got %q, want the body unchanged", rec.Body)
				}
				return
			}
			p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
			if tc.rule != "" && !slices.ContainsFunc(p.Errors, func(e struct {
				Path string `json:"path"`
				Rule string `json:"rule"`
			},
			) bool {
				return e.Rule == tc.rule
			}) {
				t.Fatalf("errors = %+v, want rule %s", p.Errors, tc.rule)
			}
		})
	}
}

func TestStrictJSONCapsNonJSONBodiesToo(t *testing.T) {
	r := newReq(t, http.MethodPost, "/things", strings.NewReader(strings.Repeat("x", 100)))
	r.Header.Set("Content-Type", "text/plain")
	if rec := serve(t, strictChain(t, 64), r); rec.Code != 413 {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestStrictJSONLeavesBodilessRequestsAlone(t *testing.T) {
	if rec := serve(t, strictChain(t, 64), newReq(t, http.MethodGet, "/things/1", nil)); rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestHandlerCapsBodies(t *testing.T) {
	r := newReq(t, http.MethodPost, "/api/session", strings.NewReader(strings.Repeat("x", int(api.MaxBodyBytes)+1)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	if rec := serve(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), r); rec.Code != 413 {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

// The gate answers an /api/ path outside the spec before the body is read: no 1 MiB read for a request that goes
// nowhere.
func TestHandlerDoesntReadBodiesOfUnknownAPIPaths(t *testing.T) {
	body := &countingReader{r: strings.NewReader(strings.Repeat("x", int(api.MaxBodyBytes)+1))}
	r := newReq(t, http.MethodPost, "/api/anything", body)
	r.Header.Set("Content-Type", "application/json")
	if rec := serve(t, api.NewHandler(api.Options{}), r); rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if body.n != 0 {
		t.Fatalf("%d body bytes read", body.n)
	}
}

// Nor is a body read that comes with a page of the web app, a file of it or a path that is nothing (ADR-0020).
func TestHandlerDoesntReadBodiesOutsideTheAPI(t *testing.T) {
	h := api.NewHandler(api.Options{SPA: spaFS()})
	for _, path := range []string{"/", "/settings", "/assets/index-abc123.js", "/no/such/file.js", "/apis"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			body := &countingReader{r: strings.NewReader(`"` + strings.Repeat("x", int(api.MaxBodyBytes)/2) + `"`)}
			r := newReq(t, method, path, body)
			r.Header.Set("Content-Type", "application/json")
			rec := serve(t, h, r)
			if rec.Code >= 500 {
				t.Errorf("%s %s: status %d", method, path, rec.Code)
			}
			if body.n != 0 {
				t.Errorf("%s %s: %d body bytes read (status %d)", method, path, body.n, rec.Code)
			}
		}
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// lintRequestBodies reports every object schema in a JSON request body that doesn't set additionalProperties: false,
// so unknown fields are rejected by request validation (ADR-0020: strict decoding).
func lintRequestBodies(doc *openapi3.T) []string {
	var out []string
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if op.RequestBody == nil || op.RequestBody.Value == nil {
				continue
			}
			for ct, mt := range op.RequestBody.Value.Content {
				if mt.Schema != nil {
					lintSchema(mt.Schema.Value, fmt.Sprintf("%s %s %s", method, path, ct), &out, map[*openapi3.Schema]bool{})
				}
			}
		}
	}
	return out
}

func lintSchema(s *openapi3.Schema, where string, out *[]string, seen map[*openapi3.Schema]bool) {
	if s == nil || seen[s] {
		return
	}
	seen[s] = true
	isObject := (s.Type != nil && s.Type.Includes("object")) || len(s.Properties) > 0
	closed := s.AdditionalProperties.Has != nil && !*s.AdditionalProperties.Has
	typedMap := s.AdditionalProperties.Schema != nil // a map: any key, values of one schema
	if isObject && !closed && !typedMap {
		*out = append(*out, where+": object without additionalProperties: false (or a schema for a map)")
	}
	if typedMap {
		lintSchema(s.AdditionalProperties.Schema.Value, where+"/*", out, seen)
	}
	for name, p := range s.Properties {
		lintSchema(p.Value, where+"/"+name, out, seen)
	}
	if s.Items != nil {
		lintSchema(s.Items.Value, where+"/items", out, seen)
	}
	for _, group := range []openapi3.SchemaRefs{s.AllOf, s.OneOf, s.AnyOf} {
		for _, r := range group {
			lintSchema(r.Value, where, out, seen)
		}
	}
}

func TestSpecRequestBodiesRejectUnknownFields(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range lintRequestBodies(spec) {
		t.Error(problem)
	}
}

func TestSpecLintCatchesAnOpenObject(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.1.0
info: {title: t, version: "0"}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              properties:
                inner: {type: object, properties: {a: {type: string}}}
      responses: {"200": {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}
	got := lintRequestBodies(doc)
	if len(got) != 1 || !strings.Contains(got[0], "/inner") {
		t.Fatalf("lint = %v, want one finding at /inner", got)
	}
	// The test spec used by the validation tests is closed, so it passes.
	if got := lintRequestBodies(loadTestSpec(t)); len(got) != 0 {
		t.Fatalf("lint of the closed test spec = %v", got)
	}
}

// u is the JSON escape of a UTF-16 code unit, built so no editor or tool turns it into the character.
func u(hex string) string { return `\` + "u" + hex }

// RFC 8259 §8.1 (UTF-8 only) and RFC 7493 §2.1 (no lone surrogates): encoding/json would turn either into U+FFFD
// and the handler would store a string nobody sent. A body with one is a 400 "parse"; valid escapes pass.
func TestStrictJSONRefusesInvalidUnicode(t *testing.T) {
	h := strictChain(t, 1024)
	body := func(s string) string { return `{"name":"` + s + `"}` }
	for name, b := range map[string]string{
		"an invalid byte":                  body("a\xffb"),
		"an overlong encoding":             body("a\xc0\xafb"),
		"an encoded surrogate":             body("a\xed\xa0\x80b"),
		"a lone high surrogate":            body("a" + u("d800") + "b"),
		"a lone high surrogate, uppercase": body(u("DBFF")),
		"a lone low surrogate":             body(u("dc00")),
		"a high surrogate before a letter": body(u("d800") + u("0041")),
		"a reversed pair":                  body(u("dc00") + u("d800")),
		"a high surrogate at the end":      body("ab" + u("d83d")),
		"a lone surrogate in a key":        `{"` + u("d800") + `":"x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(t, h, postThing(t, b))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"rule":"parse"`) {
				t.Fatalf("got %d %s, want 400 parse", rec.Code, rec.Body)
			}
		})
	}
	for name, b := range map[string]string{
		"a surrogate pair":                    body(u("d83d") + u("de00")),
		"an escaped backslash before u":       `{"name":"ok","labels":{"` + `\\` + "ud800" + `":"x"}}`,
		"a raw four-byte character":           body("\xf0\x9f\x98\x80"),
		"a BMP escape":                        body(u("00e9")),
		"a pair after an escaped backslash":   body(`\\` + u("d83d") + u("de00")),
		"an escaped quote before a surrogate": body(`\"` + u("d83d") + u("de00")),
	} {
		t.Run(name, func(t *testing.T) {
			if rec := serve(t, h, postThing(t, b)); rec.Code != 200 {
				t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
			}
		})
	}
}

// No body makes the strict check panic (it indexes ahead in escapes) or answer anything but 200, 400 or 413.
func FuzzStrictJSON(f *testing.F) {
	for _, seed := range []string{
		`{"name":"ok"}`, `{"name":"` + u("d83d") + u("de00") + `"}`, `{"name":"` + u("d800") + `"}`,
		`{"name":"` + `\\` + `"}`, `"` + u("d800") + `"`, `"` + u("dbff") + `\\"`, "{\"name\":\"\xff\"}", `[]`,
	} {
		f.Add(seed)
	}
	h := strictChain(f, 1024)
	f.Fuzz(func(t *testing.T, body string) {
		switch rec := serve(t, h, postThing(t, body)); rec.Code {
		case 200, 400, 413:
		default:
			t.Fatalf("%q: %d", body, rec.Code)
		}
	})
}

// The strict check runs on every body a validator could read as JSON: kin-openapi lowercases and trims the
// Content-Type and cuts it at ';', so a parameter mime.ParseMediaType refuses must not skip the check.
func TestStrictJSONChecksEveryJSONContentType(t *testing.T) {
	h := strictChain(t, 1024)
	bad := map[string]string{
		"a lone surrogate": `{"name":"` + u("d800") + `"}`,
		"trailing data":    `{"name":"ok"} x`,
		"an invalid byte":  "{\"name\":\"\xff\"}",
	}
	for _, ct := range []string{
		"application/json; charset", "application/json; a=1; a=2", "Application/JSON; x", "APPLICATION/JSON",
		" application/json ", "application/json; charset=utf-8, text/plain", "application/json;", "application/json ;x",
		"application/problem+json; =", "",
	} {
		for name, body := range bad {
			t.Run(fmt.Sprintf("%q %s", ct, name), func(t *testing.T) {
				r := postThing(t, body)
				r.Header.Set("Content-Type", ct)
				if ct == "" {
					r.Header.Del("Content-Type")
				}
				rec := serve(t, h, r)
				if rec.Code != http.StatusBadRequest ||
					!strings.Contains(rec.Body.String(), `"rule":"parse"`) && !strings.Contains(rec.Body.String(), `"rule":"trailingData"`) {
					t.Fatalf("got %d %s, want 400 parse or trailingData", rec.Code, rec.Body)
				}
			})
		}
	}
}

// readerFunc is a body whose every read is the function's.
type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// A body that ends just as the server begins to stop is the 503 of one still being received (ADR-0020), never an aborted
// request; a read that fails with the server running stays the 400 "read".
func TestStrictJSONAtAShutdown(t *testing.T) {
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Stopping: stopping})
	post := func(read readerFunc) *httptest.ResponseRecorder {
		r := jsonPost(t, "/api/session", "")
		r.Body, r.ContentLength = io.NopCloser(read), -1
		return serve(t, h, r)
	}
	rec := post(func([]byte) (int, error) { return 0, os.ErrDeadlineExceeded })
	if got := problemFields(t, rec); rec.Code != http.StatusBadRequest || !slices.Equal(got, []string{":read"}) {
		t.Fatalf("a read that failed: %d %v, want the 400 read", rec.Code, got)
	}
	rec = post(func(p []byte) (int, error) {
		stop()
		return copy(p, `{"password":"right"}`), io.EOF
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a body that ended as the server stopped: %d, want 503", rec.Code)
	}
	decodeProblem(t, rec.Header(), rec.Body.Bytes())
}

// slowAuth is an Authenticator whose sign-in takes a while, as one that waits for a verification slot.
type slowAuth struct {
	*fakeAuth
	takes time.Duration
}

func (s slowAuth) Login(ctx context.Context, client, pw, previous string) (auth.Issued, error) {
	time.Sleep(s.takes)
	return s.fakeAuth.Login(ctx, client, pw, previous)
}

// The time to answer starts when the body has been read: a slow body doesn't use it up, so a sign-in that then waits still
// gets its cookie.
func TestASlowBodyLeavesTimeForTheAnswer(t *testing.T) {
	url := uploadServer(t, api.NewHandler(api.Options{Auth: slowAuth{&fakeAuth{}, 600 * time.Millisecond}}), time.Second)
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte(`{"password":`))
		time.Sleep(600 * time.Millisecond)
		_, _ = pw.Write([]byte(`"right"}`))
		_ = pw.Close()
	}()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/api/session", pr)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || len(resp.Cookies()) != 1 {
		t.Fatalf("%d with cookies %v, want 200 with the session's", resp.StatusCode, resp.Cookies())
	}
}
