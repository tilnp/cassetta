package api_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/access"
)

// gateSpec has an admin-only operation (no security: the top-level default), a public one, a mixed one and one
// with a scheme the gate doesn't know.
const gateSpec = `
openapi: 3.1.0
info: {title: test, version: "0"}
security:
  - session: []
components:
  securitySchemes:
    session: {type: apiKey, in: cookie, name: cassetta_session}
    other: {type: apiKey, in: header, name: X-Other}
paths:
  /api/admin:
    get:
      operationId: adminGet
      responses: {"200": {description: ok}}
    post:
      operationId: adminPost
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [name]
              properties: {name: {type: string, maxLength: 5}}
      responses: {"200": {description: ok}}
  /api/public:
    get:
      operationId: publicGet
      security: []
      responses: {"200": {description: ok}}
  /api/mixed:
    get:
      operationId: mixedGet
      security: [{}, {session: []}]
      responses: {"200": {description: ok}}
  /api/other:
    get:
      operationId: otherGet
      security: [{other: []}]
      responses: {"200": {description: ok}}
`

const adminToken = "admin-token"

// stubSessions resolves adminToken to the admin, "boom" to an error, anything else to a guest; it counts lookups.
type stubSessions struct{ lookups atomic.Int64 }

func (s *stubSessions) Authenticate(_ context.Context, token string) (access.Role, error) {
	s.lookups.Add(1)
	switch token {
	case adminToken:
		return access.Admin, nil
	case "boom":
		return access.Guest, errors.New("database is locked at /data/cassetta.db")
	default:
		return access.Guest, nil
	}
}

// roleEcho answers 200 with the role the request carries and whatever body it got.
var roleEcho = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	_, _ = io.WriteString(w, access.RoleOf(r.Context()).String()+string(b))
})

func gated(t *testing.T, sessions api.SessionResolver, secure bool, logBuf *bytes.Buffer) http.Handler {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(gateSpec))
	if err != nil {
		t.Fatal(err)
	}
	ew := api.NewErrorWriter(testLogger(logBuf))
	v, err := api.NewValidator(doc, ew)
	if err != nil {
		t.Fatal(err)
	}
	g := api.NewGate(v, api.GateOptions{Sessions: sessions, SecureCookies: secure}, ew)
	return api.RequestID(api.AccessLog(testLogger(logBuf))(g.Middleware(api.StrictJSON(api.MaxBodyBytes, ew)(v.Middleware(api.Routed(roleEcho))))))
}

// withCookie adds a request cookie: its attributes don't travel in a request.
func withCookie(r *http.Request, name, value string) *http.Request {
	r.AddCookie(&http.Cookie{Name: name, Value: value}) //nolint:gosec // a request's Cookie header has no attributes
	return r
}

func jsonPost(t *testing.T, path, body string) *http.Request {
	t.Helper()
	r := newReq(t, http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// An admin-only operation answers a guest 401 before validation: an invalid body is no 400 for a guest.
func TestGateRefusesAGuestAnAdminOperation(t *testing.T) {
	var logBuf bytes.Buffer
	sessions := &stubSessions{}
	h := gated(t, sessions, false, &logBuf)
	for name, r := range map[string]*http.Request{
		"GET, no cookie":           newReq(t, http.MethodGet, "/api/admin", nil),
		"GET, unknown token":       withCookie(newReq(t, http.MethodGet, "/api/admin", nil), "cassetta_session", "nope"),
		"POST, invalid body":       jsonPost(t, "/api/admin", `{"name":"far too long","x":1}`),
		"POST, malformed JSON":     jsonPost(t, "/api/admin", `{"name":`),
		"unknown scheme, no token": newReq(t, http.MethodGet, "/api/other", nil),
		"another cookie's name":    withCookie(newReq(t, http.MethodGet, "/api/admin", nil), "__Host-cassetta_session", adminToken),
		"HEAD":                     newReq(t, http.MethodHead, "/api/admin", nil),
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(t, h, r)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status %d, want 401; body %s", rec.Code, rec.Body)
			}
			if r.Method != http.MethodHead {
				decodeProblem(t, rec.Header(), rec.Body.Bytes())
			}
		})
	}
	if !strings.Contains(logBuf.String(), `"route":"GET /api/admin"`) {
		t.Fatalf("the access log doesn't name the route of a refused request: %s", logBuf.String())
	}
}

func TestGateLetsTheAdminThrough(t *testing.T) {
	var logBuf bytes.Buffer
	h := gated(t, &stubSessions{}, false, &logBuf)
	admin := func(r *http.Request) *http.Request { return withCookie(r, "cassetta_session", adminToken) }
	if rec := serve(t, h, admin(newReq(t, http.MethodGet, "/api/admin", nil))); rec.Code != 200 || rec.Body.String() != "admin" {
		t.Fatalf("GET = %d %q, want 200 admin", rec.Code, rec.Body)
	}
	rec := serve(t, h, admin(jsonPost(t, "/api/admin", `{"name":"far too long"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("the admin's invalid body = %d, want 400 (validation reached)", rec.Code)
	}
	if rec := serve(t, h, admin(jsonPost(t, "/api/admin", `{"name":"ok"}`))); rec.Code != 200 || rec.Body.String() != `admin{"name":"ok"}` {
		t.Fatalf("POST = %d %q, want 200 with the body intact", rec.Code, rec.Body)
	}
	if !strings.Contains(logBuf.String(), `"route":"POST /api/admin"`) {
		t.Fatalf("the access log doesn't name the route: %s", logBuf.String())
	}
}

// With secure cookies the session cookie is __Host-cassetta_session, and only that name counts.
func TestGateReadsTheSecureCookieName(t *testing.T) {
	h := gated(t, &stubSessions{}, true, &bytes.Buffer{})
	r := withCookie(newReq(t, http.MethodGet, "/api/admin", nil), "__Host-cassetta_session", adminToken)
	if rec := serve(t, h, r); rec.Code != 200 {
		t.Fatalf("the secure cookie: %d, want 200", rec.Code)
	}
	r = withCookie(newReq(t, http.MethodGet, "/api/admin", nil), "cassetta_session", adminToken)
	if rec := serve(t, h, r); rec.Code != 401 {
		t.Fatalf("the plain cookie name with secure cookies on: %d, want 401", rec.Code)
	}
	if api.SessionCookieName(true) != "__Host-cassetta_session" || api.SessionCookieName(false) != "cassetta_session" {
		t.Fatal("cookie names")
	}
}

func TestGateMixedOperationServesBothRoles(t *testing.T) {
	h := gated(t, &stubSessions{}, false, &bytes.Buffer{})
	if rec := serve(t, h, newReq(t, http.MethodGet, "/api/mixed", nil)); rec.Code != 200 || rec.Body.String() != "guest" {
		t.Fatalf("a guest: %d %q", rec.Code, rec.Body)
	}
	r := withCookie(newReq(t, http.MethodGet, "/api/mixed", nil), "cassetta_session", adminToken)
	if rec := serve(t, h, r); rec.Code != 200 || rec.Body.String() != "admin" {
		t.Fatalf("the admin: %d %q", rec.Code, rec.Body)
	}
}

// A public operation never looks a session up: the role it sees is a guest's.
func TestGatePublicOperationLooksNothingUp(t *testing.T) {
	sessions := &stubSessions{}
	h := gated(t, sessions, false, &bytes.Buffer{})
	r := withCookie(newReq(t, http.MethodGet, "/api/public", nil), "cassetta_session", adminToken)
	if rec := serve(t, h, r); rec.Code != 200 || rec.Body.String() != "guest" {
		t.Fatalf("public: %d %q", rec.Code, rec.Body)
	}
	if sessions.lookups.Load() != 0 {
		t.Fatal("a public operation looked a session up")
	}
}

// A failed lookup is the generic 500, never the admin's role; the log has the detail.
func TestGateLookupFailureIs500(t *testing.T) {
	var logBuf bytes.Buffer
	h := gated(t, &stubSessions{}, false, &logBuf)
	for _, path := range []string{"/api/admin", "/api/mixed"} {
		r := withCookie(newReq(t, http.MethodGet, path, nil), "cassetta_session", "boom")
		rec := serve(t, h, r)
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "locked") {
			t.Fatalf("%s: %d %s, want the generic 500", path, rec.Code, rec.Body)
		}
	}
	if !strings.Contains(logBuf.String(), "database is locked") {
		t.Fatalf("the log lacks the error: %s", logBuf.String())
	}
}

// Fail closed: an /api/ path that is no spec operation never reaches the router, so a route registered outside the
// spec can't skip the gate. A spec path with another method is 405 with the spec's methods.
func TestGateAPIPathsOutsideTheSpec(t *testing.T) {
	h := gated(t, &stubSessions{}, false, &bytes.Buffer{})
	for _, path := range []string{"/api", "/api/", "/api/nope", "/api/admin/x"} {
		if rec := serve(t, h, newReq(t, http.MethodGet, path, nil)); rec.Code != 404 {
			t.Errorf("GET %s = %d %q, want 404", path, rec.Code, rec.Body)
		}
	}
	if rec := serve(t, h, jsonPost(t, "/api/nope", `{"name":"x"}`)); rec.Code != 404 {
		t.Errorf("POST /api/nope = %d, want 404", rec.Code)
	}
	rec := serve(t, h, newReq(t, http.MethodDelete, "/api/public", nil))
	if rec.Code != 405 || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("DELETE /api/public = %d Allow %q, want 405 GET, HEAD", rec.Code, rec.Header().Get("Allow"))
	}
	rec = serve(t, h, newReq(t, http.MethodPut, "/api/admin", nil))
	if rec.Code != 405 || rec.Header().Get("Allow") != "GET, HEAD, POST" {
		t.Fatalf("PUT /api/admin = %d Allow %q, want 405 GET, HEAD, POST", rec.Code, rec.Header().Get("Allow"))
	}
	// Anything else (the SPA) passes through.
	if rec := serve(t, h, newReq(t, http.MethodGet, "/stats/artists", nil)); rec.Code != 200 || rec.Body.String() != "guest" {
		t.Fatalf("GET /stats/artists = %d %q, want it passed on", rec.Code, rec.Body)
	}
}

// Without a session resolver everyone is a guest.
func TestGateWithoutSessionsEveryoneIsAGuest(t *testing.T) {
	h := gated(t, nil, false, &bytes.Buffer{})
	r := withCookie(newReq(t, http.MethodGet, "/api/admin", nil), "cassetta_session", adminToken)
	if rec := serve(t, h, r); rec.Code != 401 {
		t.Fatalf("no resolver: %d, want 401", rec.Code)
	}
}
