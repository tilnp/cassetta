package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/services/auth"
)

const issuedToken = "issued-token"

// fakeAuth signs in with "right"; "limited" is rate limited, "busy" unavailable, "hangup" waits for the request to
// end (as Login does while it waits for a verification slot) and returns its cancellation, "canceled inside" returns
// a cancellation of the server's own; anything else fails with a text that names the password (the API must not pass
// it on).
type fakeAuth struct {
	mu      sync.Mutex
	logins  []string // client|password|previous
	logouts []string
	entered chan struct{} // "hangup" sends on it, if set, before it waits
}

func (f *fakeAuth) Authenticate(_ context.Context, token string) (access.Role, error) {
	if token == issuedToken {
		return access.Admin, nil
	}
	return access.Guest, nil
}

func (f *fakeAuth) Login(ctx context.Context, client, pw, previous string) (auth.Issued, error) {
	f.mu.Lock()
	f.logins = append(f.logins, client+"|"+pw+"|"+previous)
	f.mu.Unlock()
	switch pw {
	case "right":
		return auth.Issued{Token: issuedToken, ExpiresAt: time.Now().Add(auth.AbsoluteTimeout)}, nil
	case "limited":
		return auth.Issued{}, &errs.RateLimitedError{RetryAfter: 1500 * time.Millisecond}
	case "busy":
		return auth.Issued{}, fmt.Errorf("auth: no verification slot: %w", errs.ErrUnavailable)
	case "hangup":
		if f.entered != nil {
			f.entered <- struct{}{}
		}
		<-ctx.Done()
		return auth.Issued{}, ctx.Err()
	case "canceled inside":
		return auth.Issued{}, fmt.Errorf("auth: a job of the server's own: %w", context.Canceled)
	default:
		return auth.Issued{}, fmt.Errorf("auth: %q is wrong: %w", pw, errs.ErrUnauthorized)
	}
}

func (f *fakeAuth) PasswordNeeded(context.Context) (bool, error) { return false, nil }

func (f *fakeAuth) SetFirstPassword(context.Context, string, string, string) (auth.Issued, error) {
	return auth.Issued{}, errs.ErrConflict
}

func (f *fakeAuth) ChangePassword(context.Context, string, string, string, string) (auth.Issued, error) {
	return auth.Issued{}, errs.ErrUnavailable
}

func (f *fakeAuth) Logout(_ context.Context, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logouts = append(f.logouts, token)
	if token == "fail" {
		return errors.New("database is locked")
	}
	return nil
}

func loginReq(t *testing.T, body string) *http.Request {
	t.Helper()
	return jsonPost(t, "/api/session", body)
}

// sessionCookie returns the response's one Set-Cookie, parsed.
func sessionCookie(t *testing.T, h http.Header) *http.Cookie {
	t.Helper()
	if n := len(h.Values("Set-Cookie")); n != 1 {
		t.Fatalf("%d Set-Cookie headers, want 1: %v", n, h.Values("Set-Cookie"))
	}
	c, err := http.ParseSetCookie(h.Get("Set-Cookie"))
	if err != nil {
		t.Fatalf("Set-Cookie %q: %v", h.Get("Set-Cookie"), err)
	}
	return c
}

func TestLoginSetsTheSessionCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(fmt.Sprint("secure ", secure), func(t *testing.T) {
			f := &fakeAuth{}
			h := api.NewHandler(api.Options{Auth: f, SecureCookies: secure})
			r := withCookie(loginReq(t, `{"password":"right"}`), api.SessionCookieName(secure), "old-token")
			rec := serve(t, h, r)
			if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"role":"admin"}` {
				t.Fatalf("login = %d %s, want 200 admin", rec.Code, rec.Body)
			}
			c := sessionCookie(t, rec.Header())
			if c.Name != api.SessionCookieName(secure) || c.Value != issuedToken || !c.HttpOnly || c.Secure != secure ||
				c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" ||
				c.MaxAge != int(auth.AbsoluteTimeout/time.Second) {
				t.Fatalf("cookie = %q", rec.Header().Get("Set-Cookie"))
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
			}
			// The client key is the peer address; the cookie sent along is the session to end.
			if len(f.logins) != 1 || f.logins[0] != "192.0.2.1|right|old-token" {
				t.Fatalf("Login got %q", f.logins)
			}
		})
	}
}

var requestIDField = regexp.MustCompile(`"requestId":"[^"]*"`)

// ADR-0025: every failed sign-in is the same 401, byte for byte apart from the request id, without a cookie.
func TestEveryFailedLoginIsTheSame401(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	var first string
	for _, pw := range []string{"wrong", "", "Right", strings.Repeat("x", 1024)} {
		body, _ := json.Marshal(map[string]string{"password": pw})
		rec := serve(t, h, loginReq(t, string(body)))
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%q: %d Set-Cookie %q, want 401 without a cookie", pw, rec.Code, rec.Header().Get("Set-Cookie"))
		}
		got := requestIDField.ReplaceAllString(rec.Body.String(), "")
		if first == "" {
			first = got
		} else if got != first {
			t.Fatalf("%q: body %s differs from %s", pw, got, first)
		}
		if strings.Contains(rec.Body.String(), "wrong") {
			t.Fatalf("the body names the password: %s", rec.Body)
		}
	}
}

func TestRateLimitedLoginIs429WithRetryAfter(t *testing.T) {
	rec := serve(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), loginReq(t, `{"password":"limited"}`))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("got %d Retry-After %q, want 429 and 2", rec.Code, rec.Header().Get("Retry-After"))
	}
	decodeProblem(t, rec.Header(), rec.Body.Bytes())
}

func TestLoginWithoutAVerificationSlotIs503(t *testing.T) {
	rec := serve(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), loginReq(t, `{"password":"busy"}`))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "slot") {
		t.Fatalf("got %d %s, want the generic 503", rec.Code, rec.Body)
	}
}

// ADR-0015 amendment: an over-long password is a failed sign-in like any other, the same 401 through the real
// service, not a 400 that says why.
func TestAnOverLongPasswordIsTheSame401(t *testing.T) {
	a := newRealAuth(t)
	h := api.NewHandler(api.Options{Auth: a.svc})
	var first string
	for _, pw := range []string{"wrong", strings.Repeat("x", password.MaxChars+1), strings.Repeat("\u00e9", 5000)} {
		body, _ := json.Marshal(map[string]string{"password": pw})
		r := loginReq(t, string(body))
		rec := serve(t, h, r)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%.20s…: %d %s, want 401", pw, rec.Code, rec.Body)
		}
		validateResponse(t, r, rec)
		got := requestIDField.ReplaceAllString(rec.Body.String(), "")
		if first == "" {
			first = got
		} else if got != first {
			t.Fatalf("%.20s…: body %s differs from %s", pw, got, first)
		}
	}
}

// A body of the wrong shape is 400 and never reaches the sign-in (nothing counted against the client).
func TestLoginBodyIsValidated(t *testing.T) {
	f := &fakeAuth{}
	h := api.NewHandler(api.Options{Auth: f})
	for _, body := range []string{
		`{}`, `{"password":1}`, `{"password":"right","x":1}`,
	} {
		if rec := serve(t, h, loginReq(t, body)); rec.Code != http.StatusBadRequest {
			t.Errorf("%.40s: %d, want 400", body, rec.Code)
		}
	}
	if len(f.logins) != 0 {
		t.Fatalf("Login ran for an invalid body: %d", len(f.logins))
	}
}

func TestLoginWithoutAnAuthServiceIs503(t *testing.T) {
	if rec := serve(t, api.NewHandler(api.Options{}), loginReq(t, `{"password":"right"}`)); rec.Code != 503 {
		t.Fatalf("got %d, want 503", rec.Code)
	}
}

func logoutReq(t *testing.T) *http.Request {
	t.Helper()
	return with(newReq(t, http.MethodDelete, "/api/session", nil), api.CSRFHeader, "1")
}

func TestLogoutEndsTheSessionAndClearsTheCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(fmt.Sprint("secure ", secure), func(t *testing.T) {
			f := &fakeAuth{}
			h := api.NewHandler(api.Options{Auth: f, SecureCookies: secure})
			rec := serve(t, h, withCookie(logoutReq(t), api.SessionCookieName(secure), issuedToken))
			if rec.Code != http.StatusNoContent {
				t.Fatalf("logout = %d, want 204", rec.Code)
			}
			c := sessionCookie(t, rec.Header())
			if c.Name != api.SessionCookieName(secure) || c.Value != "" || c.MaxAge >= 0 || !c.HttpOnly ||
				c.Secure != secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
				t.Fatalf("cookie = %q, want it cleared", rec.Header().Get("Set-Cookie"))
			}
			if len(f.logouts) != 1 || f.logouts[0] != issuedToken {
				t.Fatalf("Logout got %q", f.logouts)
			}
		})
	}
}

// A guest's sign-out is a 204 that clears the cookie and ends nothing.
func TestLogoutOfAGuest(t *testing.T) {
	f := &fakeAuth{}
	rec := serve(t, api.NewHandler(api.Options{Auth: f}), logoutReq(t))
	if rec.Code != http.StatusNoContent || sessionCookie(t, rec.Header()).MaxAge >= 0 {
		t.Fatalf("logout = %d %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}
	if len(f.logouts) != 0 {
		t.Fatalf("Logout ran without a cookie: %q", f.logouts)
	}
}

func TestLogoutFailureIs500(t *testing.T) {
	r := withCookie(logoutReq(t), "cassetta_session", "fail")
	rec := serve(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), r)
	if rec.Code != 500 || rec.Header().Get("Set-Cookie") != "" || strings.Contains(rec.Body.String(), "locked") {
		t.Fatalf("got %d %q %s, want the generic 500 without a cookie", rec.Code, rec.Header().Get("Set-Cookie"),
			rec.Body)
	}
}

func TestGetSessionSaysTheRole(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	for _, tc := range []struct {
		token, want string
	}{{"", "guest"}, {"unknown", "guest"}, {issuedToken, "admin"}} {
		r := newReq(t, http.MethodGet, "/api/session", nil)
		if tc.token != "" {
			r = withCookie(r, "cassetta_session", tc.token)
		}
		rec := serve(t, h, r)
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"role":"`+tc.want+`"}` {
			t.Fatalf("token %q: %d %s, want %s", tc.token, rec.Code, rec.Body, tc.want)
		}
	}
}

// ADR-0015 (the owner's decision on M4 question 21): the password is compared in NFC, so the admin signs in whichever
// form their keyboard sends; the spec's description says so.
func TestALoginTypedDecomposedSignsIn(t *testing.T) {
	a := newRealAuthOf(t, "klju\u010d za \u010dasovnik")
	h := api.NewHandler(api.Options{Auth: a.svc})
	body, err := json.Marshal(map[string]string{"password": "kljuc\u030c za c\u030casovnik"})
	if err != nil {
		t.Fatal(err)
	}
	r := loginReq(t, string(body))
	rec := serve(t, h, r)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"role":"admin"}` {
		t.Fatalf("login = %d %s, want 200 admin", rec.Code, rec.Body)
	}
	validateResponse(t, r, rec)
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	desc := spec.Components.Schemas["LoginRequest"].Value.Properties["password"].Value.Description
	if !strings.Contains(desc, "NFC") || strings.Contains(desc, "no normalization") {
		t.Fatalf("the spec's password description doesn't say it is normalized to NFC: %q", desc)
	}
}
