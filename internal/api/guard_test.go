package api_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// The spec-generated guard test (ADR-0015 amendment): every operation of the spec is sent through the real
// handler, so an endpoint added to the spec is covered the moment it lands.
//
//   - An admin-only operation refuses a guest with 401, the CSRF header sent: no cookie, a malformed one, an unknown
//     token, an expired session, an idle one. The admin's session is not refused (any status but 401 and 403).
//   - Every mutation without the CSRF header is 403, for a guest and for the admin.

// realAuth is services/auth on a fresh database with the admin's password set.
type realAuth struct {
	svc   *auth.Service
	store *sqlite.Store
	pw    string
	hash  password.Hash
}

func newRealAuth(t *testing.T) *realAuth {
	t.Helper()
	return newRealAuthOf(t, "guard test password")
}

// newRealAuthOf is newRealAuth with the admin password pw.
func newRealAuthOf(t *testing.T, pw string) *realAuth {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	h, err := password.NewWithParams(pw,
		password.Params{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if _, err := store.SetPassword(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	return &realAuth{svc: auth.NewService(store, auth.Options{}), store: store, pw: pw, hash: h}
}

// adminToken signs in and returns the session token.
func (a *realAuth) adminToken(t *testing.T) string {
	t.Helper()
	is, err := a.svc.Login(t.Context(), "guard-test", a.pw, "")
	if err != nil {
		t.Fatal(err)
	}
	return is.Token
}

// planted stores a session that is past its absolute or its idle expiry and returns its token. Authenticate
// deletes an expired session it sees, so every request gets a new one.
func (a *realAuth) planted(t *testing.T, absolute bool) string {
	t.Helper()
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	sum := sha256.Sum256(raw)
	now := time.Now()
	se := persistence.Session{
		TokenHash: sum[:], CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(auth.AbsoluteTimeout),
		LastSeenAt: now.Add(-time.Hour),
	}
	if absolute {
		se.CreatedAt, se.ExpiresAt, se.LastSeenAt = now.Add(-31*24*time.Hour), now.Add(-time.Hour), now
	} else {
		se.LastSeenAt = now.Add(-auth.IdleTimeout - time.Minute)
		se.CreatedAt = se.LastSeenAt
	}
	if err := a.store.StartSession(t.Context(), se, nil, a.hash); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// guests are the ways a request comes without a live admin session: each returns the cookie value ("" none).
func (a *realAuth) guests(t *testing.T) map[string]func() string {
	t.Helper()
	unknown := make([]byte, 32)
	_, _ = rand.Read(unknown)
	return map[string]func() string{
		"no cookie":         func() string { return "" },
		"a malformed token": func() string { return "not-a-session-token" },
		"an unknown token":  func() string { return base64.RawURLEncoding.EncodeToString(unknown) },
		"an expired session": func() string {
			return a.planted(t, true)
		},
		"an idle session": func() string { return a.planted(t, false) },
	}
}

// operation is one operation of a spec, as a request to send.
type operation struct {
	method, path string
	body         bool
	adminOnly    bool
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// operationsOf lists spec's operations, sorted. Admin-only is read from the spec on its own: an operation without
// security takes the spec's, and only exactly [{session: []}] is admin-only.
func operationsOf(t *testing.T, spec *openapi3.T) []operation {
	t.Helper()
	var ops []operation
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			sec := spec.Security
			if op.Security != nil {
				sec = *op.Security
			}
			ops = append(ops, operation{
				method: method, path: pathParam.ReplaceAllStringFunc(path, pathValue(op)) + requiredQuery(t, op),
				body: op.RequestBody != nil, adminOnly: len(sec) == 1 && isSessionOnly(sec[0]),
			})
		}
	}
	slices.SortFunc(ops, func(a, b operation) int { return strings.Compare(a.method+a.path, b.method+b.path) })
	return ops
}

// pathValue gives a "{name}" of op's path a valid value: an enum's first one, else 1.
func pathValue(op *openapi3.Operation) func(string) string {
	return func(name string) string {
		if p := op.Parameters.GetByInAndName(openapi3.ParameterInPath, strings.Trim(name, "{}")); p != nil && len(p.Schema.Value.Enum) > 0 {
			return fmt.Sprint(p.Schema.Value.Enum[0])
		}
		return "1"
	}
}

// requiredQuery is a query string with a valid value for each required query parameter of op ("" without one): its
// example or an enum's first value, so a request reaches the handler.
func requiredQuery(t *testing.T, op *openapi3.Operation) string {
	t.Helper()
	q := url.Values{}
	for _, ref := range op.Parameters {
		p := ref.Value
		if p == nil || p.In != openapi3.ParameterInQuery || !p.Required {
			continue
		}
		if p.Example != nil {
			q.Set(p.Name, fmt.Sprint(p.Example))
			continue
		}
		if p.Schema == nil || p.Schema.Value == nil || len(p.Schema.Value.Enum) == 0 {
			t.Fatalf("%s: required query parameter %s has neither an example nor an enum: give it one", op.OperationID, p.Name)
		}
		q.Set(p.Name, fmt.Sprint(p.Schema.Value.Enum[0]))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func (o operation) request(t *testing.T, cookieName, token string, csrf bool) *http.Request {
	t.Helper()
	var r *http.Request
	if o.body {
		r = newReq(t, o.method, o.path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = newReq(t, o.method, o.path, nil)
	}
	if csrf {
		r.Header.Set(api.CSRFHeader, "1")
	}
	if token != "" {
		r = withCookie(r, cookieName, token)
	}
	return r
}

func isMutation(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// guardViolations sends spec's operations through h and lists each answer that breaks the rules above; check, if
// not nil, also sees every answer.
func guardViolations(t *testing.T, spec *openapi3.T, h http.Handler, a *realAuth, cookieName string,
	check func(*http.Request, *httptest.ResponseRecorder),
) []string {
	t.Helper()
	var out []string
	send := func(r *http.Request) *httptest.ResponseRecorder {
		rec := serve(t, h, r)
		if check != nil {
			check(r, rec)
		}
		return rec
	}
	admin := a.adminToken(t)
	guests := a.guests(t)
	ops := operationsOf(t, spec)
	adminOnly, mutations := 0, 0
	for _, o := range ops {
		name := o.method + " " + o.path
		if o.adminOnly {
			adminOnly++
			for kind, token := range guests {
				if rec := send(o.request(t, cookieName, token(), true)); rec.Code != http.StatusUnauthorized {
					out = append(out, fmt.Sprintf("%s, %s: %d, want 401", name, kind, rec.Code))
				}
			}
			rec := send(o.request(t, cookieName, admin, true))
			if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
				out = append(out, fmt.Sprintf("%s, the admin: %d, want it not refused", name, rec.Code))
			}
		}
		if isMutation(o.method) {
			mutations++
			for kind, token := range map[string]string{"the admin": admin, "a guest": ""} {
				if rec := send(o.request(t, cookieName, token, false)); rec.Code != http.StatusForbidden {
					out = append(out, fmt.Sprintf("%s, %s without the CSRF header: %d, want 403", name, kind, rec.Code))
				}
			}
		}
	}
	if adminOnly == 0 || mutations == 0 {
		out = append(out, fmt.Sprintf("%d admin-only operations and %d mutations: nothing to check", adminOnly, mutations))
	}
	return out
}

func TestEveryOperationIsGuarded(t *testing.T) {
	t.Parallel()
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for _, secure := range []bool{true, false} {
		t.Run(fmt.Sprint("secure cookies ", secure), func(t *testing.T) {
			t.Parallel()
			a := newRealAuth(t)
			h := api.NewHandler(api.Options{Auth: a.svc, SecureCookies: secure})
			// Every answer, the gate's 401 and 403 included, is one the operation declares (ADR-0004).
			check := func(r *http.Request, rec *httptest.ResponseRecorder) { validateResponse(t, r, rec) }
			for _, v := range guardViolations(t, spec, h, a, api.SessionCookieName(secure), check) {
				t.Error(v)
			}
		})
	}
}

// The guard test fails for an operation the gate doesn't protect: no gate at all, or a gate whose spec says the
// operation is public while the spec under test says it is admin-only.
func TestGuardViolationsFindsAnUnprotectedOperation(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(gateSpec))
	if err != nil {
		t.Fatal(err)
	}
	a := newRealAuth(t)
	if v := guardViolations(t, doc, api.Routed(roleEcho), a, "cassetta_session", nil); len(v) == 0 {
		t.Fatal("no gate: no violation found")
	}

	public := strings.Replace(gateSpec, "      operationId: adminGet\n", "      operationId: adminGet\n      security: []\n", 1)
	gateDoc, err := openapi3.NewLoader().LoadFromData([]byte(public))
	if err != nil {
		t.Fatal(err)
	}
	ew := api.NewErrorWriter(nil)
	v, err := api.NewValidator(gateDoc, ew)
	if err != nil {
		t.Fatal(err)
	}
	g := api.NewGate(v, api.GateOptions{Sessions: a.svc}, ew)
	h := g.Middleware(api.StrictJSON(t.Context(), api.MaxBodyBytes, ew)(v.Middleware(api.Routed(roleEcho))))
	found := guardViolations(t, doc, h, a, "cassetta_session", nil)
	if len(found) == 0 || !strings.Contains(strings.Join(found, "\n"), "GET /api/admin, no cookie: 200, want 401") {
		t.Fatalf("an admin operation the gate thinks public: violations %q", found)
	}
}
