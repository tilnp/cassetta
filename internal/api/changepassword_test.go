package api_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/services/auth"
)

func passwordChange(current, next string) string {
	b, _ := json.Marshal(map[string]string{"currentPassword": current, "newPassword": next})
	return string(b)
}

// changer sends PUT /api/settings/password to a real installation whose log is at debug, and keeps every answer.
type changer struct {
	*realAuth
	h       http.Handler
	log     bytes.Buffer
	answers strings.Builder
}

func newChanger(t *testing.T) *changer {
	t.Helper()
	c := &changer{realAuth: newRealAuth(t)}
	logger := slog.New(slog.NewJSONHandler(&c.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c.svc = auth.NewService(c.store, auth.Options{Logger: logger})
	c.h = api.NewHandler(api.Options{Auth: c.svc, SecureCookies: true, Logger: logger})
	return c
}

func (c *changer) request(t *testing.T, token, body string) *http.Request {
	t.Helper()
	r := jsonPost(t, "/api/settings/password", body)
	r.Method = http.MethodPut
	return withCookie(r, api.SessionCookieName(true), token)
}

func (c *changer) send(t *testing.T, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := serve(t, c.h, r)
	validateResponse(t, r, rec)
	c.answers.WriteString(rec.Body.String())
	return rec
}

func (c *changer) role(t *testing.T, token string) string {
	t.Helper()
	rec := serve(t, c.h, withCookie(newReq(t, http.MethodGet, "/api/session", nil), api.SessionCookieName(true), token))
	return strings.TrimSpace(rec.Body.String())
}

const (
	adminRole = `{"role":"admin"}`
	guestRole = `{"role":"guest"}`
)

// The admin changes the password: the browser that did gets a new session, every other one ends, its own old cookie included, and no answer or log
// line holds a password, a hash or a token.
func TestChangingThePasswordThroughTheAPI(t *testing.T) {
	c := newChanger(t)
	token, other := c.adminToken(t), c.adminToken(t)
	old := c.hash
	for _, tc := range []struct {
		current, next string
		want          []string
	}{
		{"wrong", newPassword, []string{"/currentPassword:wrongPassword"}},
		{"", newPassword, []string{"/currentPassword:wrongPassword"}},
		{c.pw, "too short", []string{"/newPassword:minLength"}},
		{c.pw, c.pw, []string{"/newPassword:samePassword"}},
	} {
		rec := c.send(t, c.request(t, token, passwordChange(tc.current, tc.next)))
		if rec.Code != 400 || rec.Header().Get("Set-Cookie") != "" || !slices.Equal(problemFields(t, rec), tc.want) {
			t.Errorf("%q to %q: %d %s, want 400 %v and no cookie", tc.current, tc.next, rec.Code, rec.Body, tc.want)
		}
	}
	if c.role(t, token) != adminRole || c.role(t, other) != adminRole {
		t.Fatal("a refused change ended a session")
	}

	rec := c.send(t, c.request(t, token, passwordChange(c.pw, newPassword)))
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != adminRole {
		t.Fatalf("the change: %d %s", rec.Code, rec.Body)
	}
	cookies := (&http.Response{Header: rec.Header()}).Cookies()
	if len(cookies) != 1 || cookies[0].Name != api.SessionCookieName(true) || !cookies[0].HttpOnly || !cookies[0].Secure ||
		cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].MaxAge <= 0 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v, want the session cookie", rec.Header())
	}
	renewed := cookies[0].Value
	if c.role(t, renewed) != adminRole || c.role(t, token) != guestRole || c.role(t, other) != guestRole {
		t.Error("want the new session alone to count")
	}
	// The old cookie is a guest's now, on this operation too, and an answer to it doesn't take the browser's new one away.
	rec = c.send(t, c.request(t, token, passwordChange(newPassword, c.pw)))
	if rec.Code != 401 || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("with the old cookie: %d, headers %v; want 401 and no cookie", rec.Code, rec.Header())
	}
	for pw, want := range map[string]int{c.pw: 401, newPassword: 200} {
		body, _ := json.Marshal(map[string]string{"password": pw})
		if rec := serve(t, c.h, jsonPost(t, "/api/session", string(body))); rec.Code != want {
			t.Errorf("a sign-in with %q: %d, want %d", pw, rec.Code, want)
		}
	}
	hash, err := c.store.Password(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{
		c.pw, newPassword, "too short", old.Encode(), old.Fingerprint(), hash.Encode(), hash.Fingerprint(), "$argon2id", token, other, renewed,
	} {
		if strings.Contains(c.answers.String(), secret) || strings.Contains(c.log.String(), secret) {
			t.Errorf("an answer or the log holds %q", secret)
		}
	}
}

// Nobody but the admin's own page changes the password, and what is refused changes nothing.
func TestWhoMayNotChangeThePassword(t *testing.T) {
	c := newChanger(t)
	token := c.adminToken(t)
	right := passwordChange(c.pw, newPassword)
	request := func() *http.Request { return c.request(t, token, right) }
	for name, tc := range map[string]struct {
		r    *http.Request
		want int
	}{
		"a guest":             {without(request(), "Cookie"), 401},
		"a made-up token":     {with(request(), "Cookie", api.SessionCookieName(true)+"="+strings.Repeat("A", 43)), 401},
		"no CSRF header":      {without(request(), api.CSRFHeader), 403},
		"another origin":      {with(request(), "Origin", "https://evil.example"), 403},
		"cross-site":          {with(request(), "Sec-Fetch-Site", "cross-site"), 403},
		"another type":        {with(request(), "Content-Type", "text/plain"), 415},
		"over the body's cap": {c.request(t, token, strings.TrimSuffix(right, "}")+strings.Repeat(" ", int(api.MaxBodyBytes))+"}"), 413},
		"another field":       {c.request(t, token, strings.TrimSuffix(right, "}")+`,"x":1}`), 400},
	} {
		rec := c.send(t, tc.r)
		if rec.Code != tc.want || rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: %d, headers %v; want %d and no cookie", name, rec.Code, rec.Header(), tc.want)
		}
	}
	if h, err := c.store.Password(t.Context()); err != nil || h.Encode() != c.hash.Encode() || c.role(t, token) != adminRole {
		t.Errorf("a refused request changed the password or ended the session: %v", err)
	}
}

// Wrong current passwords are limited together with the sign-in's.
func TestThePasswordChangeIsLimited(t *testing.T) {
	c := newChanger(t)
	token := c.adminToken(t)
	for i, want := range []int{400, 400, 400, 400, 400, 429} {
		rec := c.send(t, c.request(t, token, passwordChange("wrong", newPassword)))
		if rec.Code != want || (rec.Header().Get("Retry-After") != "") != (want == 429) {
			t.Errorf("attempt %d: %d, Retry-After %q; want %d", i+1, rec.Code, rec.Header().Get("Retry-After"), want)
		}
	}
	if rec := c.send(t, c.request(t, token, passwordChange(c.pw, newPassword))); rec.Code != 429 {
		t.Errorf("the right password during the wait: %d, want 429", rec.Code)
	}
	if rec := serve(t, c.h, jsonPost(t, "/api/session", `{"password":"`+c.pw+`"}`)); rec.Code != 429 {
		t.Errorf("a sign-in during the wait: %d, want 429", rec.Code)
	}
	if c.role(t, token) != adminRole {
		t.Error("the limit ended the session")
	}
}
