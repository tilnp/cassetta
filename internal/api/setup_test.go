package api_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/setup"
)

// newStore is the store of a fresh database.
func newStore(t *testing.T) *sqlite.Store {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	return sqlite.NewStore(db, sqlite.EmbeddedMigrations())
}

// setupHandler is the handler with a real setup service on a fresh database; issuedToken is the admin's session.
func setupHandler(t *testing.T) (http.Handler, *sqlite.Store) {
	t.Helper()
	store := newStore(t)
	return api.NewHandler(api.Options{Auth: &fakeAuth{}, Setup: setup.NewService(store, nil, nil)}), store
}

func asAdminReq(r *http.Request) *http.Request { return withCookie(r, "cassetta_session", issuedToken) }

func setupStatus(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := serve(t, h, newReq(t, http.MethodGet, "/api/setup", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /api/setup = %d", rec.Code)
	}
	return strings.TrimSpace(rec.Body.String())
}

func TestSetupThroughTheAPI(t *testing.T) {
	h, store := setupHandler(t)
	if got := setupStatus(t, h); got != `{"complete":false,"passwordNeeded":false,"secureCookies":false}` {
		t.Fatalf("a fresh installation: %s", got)
	}
	rec := serve(t, h, asAdminReq(jsonPost(t, "/api/setup", `{"lbUsername":"rob"}`)))
	if rec.Code != http.StatusCreated || strings.TrimSpace(rec.Body.String()) != `{"lbUsername":"rob"}` {
		t.Fatalf("setup = %d %s, want 201", rec.Code, rec.Body)
	}
	if got := setupStatus(t, h); got != `{"complete":true,"passwordNeeded":false,"secureCookies":false}` {
		t.Fatalf("after setup: %s", got)
	}
	rec = serve(t, h, asAdminReq(jsonPost(t, "/api/setup", `{"lbUsername":"other"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("a second setup = %d, want 409", rec.Code)
	}
	decodeProblem(t, rec.Header(), rec.Body.Bytes()) // the generic conflict, of no type of its own (ADR-0025)
	if cur, err := store.CurrentAccount(t.Context()); err != nil || cur.LBUsername != "rob" {
		t.Fatalf("current = %+v, %v", cur, err)
	}
}

// No first visitor claims a fresh installation: a guest's setup is 401, whatever its body.
func TestSetupRefusesAGuest(t *testing.T) {
	h, store := setupHandler(t)
	for _, body := range []string{`{"lbUsername":"rob"}`, `{"lbUsername":""}`, `{`} {
		if rec := serve(t, h, jsonPost(t, "/api/setup", body)); rec.Code != http.StatusUnauthorized {
			t.Fatalf("a guest's setup %s = %d, want 401", body, rec.Code)
		}
	}
	if _, err := store.CurrentAccount(t.Context()); err == nil {
		t.Fatal("a guest's setup created an account")
	}
}

func TestConcurrentSetupsThroughTheAPI(t *testing.T) {
	h, _ := setupHandler(t)
	const n = 8
	codes := make(chan int, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		r := asAdminReq(jsonPost(t, "/api/setup", `{"lbUsername":"user`+string(rune('a'+i))+`"}`))
		wg.Go(func() {
			<-start
			codes <- serve(t, h, r).Code
		})
	}
	close(start)
	wg.Wait()
	close(codes)
	created := 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Fatalf("a concurrent setup: %d, want 201 or 409", c)
		}
	}
	if created != 1 {
		t.Fatalf("%d setups got 201, want 1", created)
	}
}

func TestSetupValidatesTheUsernameThroughTheAPI(t *testing.T) {
	h, store := setupHandler(t)
	for _, name := range []string{"", strings.Repeat("x", 65), " rob", "rob ", "ro\u0007b", "ro\u200bb", "ro\u202eb"} {
		body, _ := json.Marshal(map[string]string{"lbUsername": name})
		rec := serve(t, h, asAdminReq(jsonPost(t, "/api/setup", string(body))))
		var p struct {
			Errors []struct{ Path, Rule string } `json:"errors"`
		}
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &p) != nil || len(p.Errors) != 1 ||
			p.Errors[0].Path != "/lbUsername" {
			t.Fatalf("%q: %d %s, want 400 naming /lbUsername", name, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "rob") {
			t.Fatalf("the problem holds the value: %s", rec.Body)
		}
	}
	if _, err := store.CurrentAccount(t.Context()); err == nil {
		t.Fatal("an invalid setup created an account")
	}
}

// A name the JSON decoder would store altered (an invalid byte, a lone surrogate escape becomes U+FFFD) is refused
// before it reaches the service; setup can't be redone, so it would stay.
func TestSetupRefusesInvalidUnicode(t *testing.T) {
	h, store := setupHandler(t)
	for _, body := range []string{`{"lbUsername":"ro` + u("d800") + `b"}`, "{\"lbUsername\":\"ro\xffb\"}"} {
		if rec := serve(t, h, asAdminReq(jsonPost(t, "/api/setup", body))); rec.Code != http.StatusBadRequest {
			t.Fatalf("%q: %d %s, want 400", body, rec.Code, rec.Body)
		}
	}
	if _, err := store.CurrentAccount(t.Context()); err == nil {
		t.Fatal("an invalid name created an account")
	}
}

// The same through a Content-Type whose parameter mime.ParseMediaType refuses (pass 2 of the M4 review).
func TestSetupRefusesInvalidUnicodeWhateverTheContentType(t *testing.T) {
	h, store := setupHandler(t)
	for _, ct := range []string{"application/json; charset", "Application/JSON; x", "application/json; a=1; a=2"} {
		r := asAdminReq(jsonPost(t, "/api/setup", `{"lbUsername":"ro`+u("d800")+`b"}`))
		r.Header.Set("Content-Type", ct)
		if rec := serve(t, h, r); rec.Code != http.StatusBadRequest {
			t.Fatalf("%q: %d %s, want 400", ct, rec.Code, rec.Body)
		}
	}
	if _, err := store.CurrentAccount(t.Context()); err == nil {
		t.Fatal("an invalid name created an account")
	}
}

// The setup page warns over plain HTTP only when the session cookie needs HTTPS.
func TestSetupStatusSaysWhetherCookiesAreSecure(t *testing.T) {
	h := api.NewHandler(api.Options{SecureCookies: true, Auth: &fakeAuth{}, Setup: setup.NewService(newStore(t), nil, nil)})
	if got := setupStatus(t, h); got != `{"complete":false,"passwordNeeded":false,"secureCookies":true}` {
		t.Fatalf("with secure cookies: %s", got)
	}
}

func TestSetupWithoutAServiceIs503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if rec := serve(t, h, newReq(t, http.MethodGet, "/api/setup", nil)); rec.Code != 503 {
		t.Fatalf("GET = %d, want 503", rec.Code)
	}
	if rec := serve(t, h, asAdminReq(jsonPost(t, "/api/setup", `{"lbUsername":"rob"}`))); rec.Code != 503 {
		t.Fatalf("POST = %d, want 503", rec.Code)
	}
}
