package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/setupcode"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/auth"
	"github.com/tilnp/cassetta/internal/services/setup"
)

const newPassword = "the admin's new password"

// newInstallation is the handler of a new installation with the setup code, and its log.
func newInstallation(t *testing.T) (h http.Handler, store *sqlite.Store, code setupcode.Code, log *bytes.Buffer) {
	t.Helper()
	store, code, log = newStore(t), setupcode.New(), &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return api.NewHandler(api.Options{
		Logger: logger, Setup: setup.NewService(store, nil, logger),
		Auth: auth.NewService(store, auth.Options{SetupCode: code, Logger: logger}),
	}), store, code, log
}

func firstPassword(code, pw string) string {
	b, _ := json.Marshal(map[string]string{"code": code, "password": pw})
	return string(b)
}

// The first password is set over the API with the code, once: the browser that set it is signed in, and no answer or log line holds the code,
// the password or its hash.
func TestTheFirstPasswordThroughTheAPI(t *testing.T) {
	h, store, code, log := newInstallation(t)
	var answers strings.Builder
	post := func(body string) (status int, header http.Header) {
		rec := serve(t, h, jsonPost(t, "/api/setup/password", body))
		answers.WriteString(rec.Body.String())
		return rec.Code, rec.Header()
	}
	if got := setupStatus(t, h); got != `{"complete":false,"passwordNeeded":true,"secureCookies":false}` {
		t.Fatalf("a new installation: %s", got)
	}
	if got, _ := post(firstPassword("0000-0000-0000-0000-0000-0000", newPassword)); got != 401 {
		t.Errorf("a wrong code: %d, want 401", got)
	}
	if got, _ := post(firstPassword(code.Reveal(), "too short")); got != 400 {
		t.Errorf("a short password: %d, want 400", got)
	}
	status, header := post(firstPassword(code.Reveal(), newPassword))
	if status != 200 {
		t.Fatalf("the right code: %d, want 200: %s", status, answers.String())
	}
	cookies := (&http.Response{Header: header}).Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v, want the session cookie", header)
	}
	rec := serve(t, h, withCookie(newReq(t, http.MethodGet, "/api/session", nil), cookies[0].Name, cookies[0].Value))
	if strings.TrimSpace(rec.Body.String()) != `{"role":"admin"}` {
		t.Errorf("the session: %s", rec.Body)
	}
	if got, _ := post(firstPassword(code.Reveal(), newPassword)); got != 409 {
		t.Errorf("a second time: %d, want 409", got)
	}
	if got := setupStatus(t, h); got != `{"complete":false,"passwordNeeded":false,"secureCookies":false}` {
		t.Errorf("with a password and no account: %s", got)
	}
	hash, err := store.Password(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{code.Reveal(), strings.ReplaceAll(code.Reveal(), "-", ""), newPassword, hash.Encode(), hash.Fingerprint(), cookies[0].Value} {
		if strings.Contains(answers.String(), secret) || strings.Contains(log.String(), secret) {
			t.Errorf("an answer or the log holds %q", secret)
		}
	}
}

// Setting the first password has the limits of a sign-in: both are public, and guess at a secret.
func TestTheFirstPasswordHasTheLimitsOfASignIn(t *testing.T) {
	setupHandler, _, code, _ := newInstallation(t)
	admin := newRealAuth(t)
	loginHandler := api.NewHandler(api.Options{Auth: admin.svc})
	for _, op := range []struct {
		name, path   string
		h            http.Handler
		wrong, right string
	}{
		{"sign-in", "/api/session", loginHandler, `{"password":"wrong"}`, `{"password":"` + admin.pw + `"}`},
		{"first password", "/api/setup/password", setupHandler, firstPassword("wrong", newPassword), firstPassword(code.Reveal(), newPassword)},
	} {
		t.Run(op.name, func(t *testing.T) {
			post := func(body string) *http.Request { return jsonPost(t, op.path, body) }
			big := strings.TrimSuffix(op.right, "}") + strings.Repeat(" ", int(api.MaxBodyBytes)+1-len(op.right)) + "}"
			for name, c := range map[string]struct {
				r    *http.Request
				want int
			}{
				"no CSRF header":   {without(post(op.right), api.CSRFHeader), 403},
				"another origin":   {with(post(op.right), "Origin", "https://evil.example"), 403},
				"cross-site":       {with(post(op.right), "Sec-Fetch-Site", "cross-site"), 403},
				"1 MiB and 1 byte": {post(big), 413},
				"the same, no length": {func() *http.Request {
					r := post("")
					r.Body, r.ContentLength = io.NopCloser(strings.NewReader(big)), -1
					return r
				}(), 413},
				"another type":  {with(post(op.right), "Content-Type", "text/plain"), 415},
				"no type":       {without(post(op.right), "Content-Type"), 415},
				"not JSON":      {post("{"), 400},
				"another field": {post(strings.TrimSuffix(op.right, "}") + `,"x":1}`), 400},
			} {
				rec := serve(t, op.h, c.r)
				if rec.Code != c.want {
					t.Errorf("%s: %d, want %d: %s", name, rec.Code, c.want, rec.Body)
				}
				if rec.Header().Get("Set-Cookie") != "" {
					t.Errorf("%s: a session", name)
				}
			}
			for i, want := range []int{401, 401, 401, 401, 401, 429} {
				rec := serve(t, op.h, post(op.wrong))
				if rec.Code != want || (rec.Header().Get("Retry-After") != "") != (want == 429) {
					t.Errorf("attempt %d: %d, Retry-After %q; want %d", i+1, rec.Code, rec.Header().Get("Retry-After"), want)
				}
			}
		})
	}
	// Only the code, which nobody can guess, passes during the wait.
	if rec := serve(t, loginHandler, jsonPost(t, "/api/session", `{"password":"`+admin.pw+`"}`)); rec.Code != 429 {
		t.Errorf("the right password during the wait: %d, want 429", rec.Code)
	}
	if rec := serve(t, setupHandler, jsonPost(t, "/api/setup/password", firstPassword(code.Reveal(), newPassword))); rec.Code != 200 {
		t.Errorf("the right code during the wait: %d, want 200", rec.Code)
	}
}
