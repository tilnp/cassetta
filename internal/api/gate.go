package api

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// SessionResolver resolves a session cookie's token to a role; services/auth implements it. An error means the
// lookup failed (never "no session"), and the request fails with it.
type SessionResolver interface {
	Authenticate(ctx context.Context, token string) (access.Role, error)
}

// SessionCookieName is the session cookie's name (ADR-0015 amendment): with secure cookies the __Host- prefix makes
// browsers refuse it unless it is Secure, for this host only and for every path; without them the prefix can't be
// used.
func SessionCookieName(secure bool) string {
	if secure {
		return "__Host-cassetta_session"
	}
	return "cassetta_session"
}

// CSRFHeader must be "1" on every mutation (ADR-0015 amendment). A cross-site page can't set a custom header without
// a CORS preflight, which the server never grants.
const CSRFHeader = "X-Cassetta-CSRF"

// GateOptions configure a Gate.
type GateOptions struct {
	Sessions       SessionResolver // nil: every request is a guest's
	SecureCookies  bool            // picks the cookie name
	TrustedProxies []netip.Prefix  // proxies whose X-Forwarded-For counts (ClientIP)
}

// Gate decides who may call a spec operation before anything else runs: it refuses a mutation without the CSRF
// header or from another origin (403), then resolves the session cookie to a role and refuses an admin-only operation
// without the admin's session (401), before the body is read or validated.
// An /api/ path that is no spec operation ends here too (404, or 405 for another method of a spec path), so a route
// registered outside the spec can't skip it.
type Gate struct {
	v      *Validator
	access map[string]level // by route pattern
	opts   GateOptions
	cookie string
	origin *http.CrossOriginProtection
	ew     *ErrorWriter
}

// level is who may call an operation.
type level int

const (
	levelAdmin  level = iota // the admin session is required; also any security the gate doesn't know
	levelPublic              // security: []
	levelMixed               // security: [{}, {session: []}]: guests and the admin
)

// NewGate classifies every operation of v's spec by its security (the operation's, else the spec's).
func NewGate(v *Validator, opts GateOptions, ew *ErrorWriter) *Gate {
	g := &Gate{
		v: v, access: map[string]level{}, opts: opts, cookie: SessionCookieName(opts.SecureCookies),
		origin: http.NewCrossOriginProtection(), ew: ew,
	}
	for pattern, route := range v.routes {
		sec := route.Spec.Security
		if route.Operation.Security != nil {
			sec = *route.Operation.Security
		}
		g.access[pattern] = classify(sec)
	}
	return g
}

// classify reads a security requirement list. Anything but the three known forms is admin-only (fail closed).
func classify(sec openapi3.SecurityRequirements) level {
	isSession := func(r openapi3.SecurityRequirement) bool {
		_, ok := r["session"]
		return ok && len(r) == 1
	}
	switch {
	case len(sec) == 0:
		return levelPublic
	case len(sec) == 2 && (len(sec[0]) == 0 && isSession(sec[1]) || isSession(sec[0]) && len(sec[1]) == 0):
		return levelMixed
	default:
		return levelAdmin
	}
}

type gateKey int

const (
	sessionTokenKey gateKey = iota
	clientKeyKey
)

// Middleware applies the gate.
func (g *Gate) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, _, ok := g.v.FindRoute(r)
		if !ok {
			if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
				g.outsideSpec(w, r)
				return
			}
			ignoreBody(r)
			next.ServeHTTP(w, r)
			return
		}
		pattern := route.Method + " " + route.Path
		notePattern(r, pattern)
		if route.Operation.RequestBody == nil {
			ignoreBody(r)
		}
		if err := g.checkCSRF(r); err != nil {
			g.ew.Write(w, r, err)
			return
		}
		var token string
		if c, err := r.Cookie(g.cookie); err == nil {
			token = c.Value
		}
		role := access.Guest
		lvl := g.access[pattern]
		if lvl != levelPublic && token != "" && g.opts.Sessions != nil {
			var err error
			role, err = g.opts.Sessions.Authenticate(r.Context(), token)
			if err != nil {
				g.ew.Write(w, r, err)
				return
			}
		}
		if lvl == levelAdmin && role != access.Admin {
			g.ew.Write(w, r, errs.ErrUnauthorized)
			return
		}
		ctx := access.WithRole(r.Context(), role)
		ctx = context.WithValue(ctx, sessionTokenKey, token)
		ctx = context.WithValue(ctx, clientKeyKey, RateLimitKey(ClientIP(r, g.opts.TrustedProxies)))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// checkCSRF refuses a mutation (any method but GET, HEAD and OPTIONS) without CSRFHeader "1" or that a browser marks
// as cross-origin or same-site (http.CrossOriginProtection). The error says why for the debug log, never with the
// header values.
func (g *Gate) checkCSRF(r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if r.Header.Get(CSRFHeader) != "1" {
		return fmt.Errorf("%w: the CSRF header is missing", errs.ErrForbidden)
	}
	if g.origin.Check(r) != nil {
		return fmt.Errorf("%w: a cross-origin request", errs.ErrForbidden)
	}
	return nil
}

// outsideSpec answers an /api/ request that matches no operation: 405 with the spec's methods for the path, else 404.
func (g *Gate) outsideSpec(w http.ResponseWriter, r *http.Request) {
	if allow := allowedMethods(g.v.lookup, r); len(allow) > 0 {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		g.ew.WriteStatus(w, r, http.StatusMethodNotAllowed)
		return
	}
	g.ew.WriteStatus(w, r, http.StatusNotFound)
}

// sessionToken is the session cookie's value the gate saw ("" without one).
func sessionToken(ctx context.Context) string {
	t, _ := ctx.Value(sessionTokenKey).(string)
	return t
}

// clientKey is the request's rate-limit key (RateLimitKey).
func clientKey(ctx context.Context) string {
	k, _ := ctx.Value(clientKeyKey).(string)
	return k
}

// ignoreBody hides the body of a request that takes none, a page of the web app included: it is never read, so it gets no
// 400 or 413 and the answer doesn't wait for it.
func ignoreBody(r *http.Request) { r.Body, r.ContentLength, r.GetBody = http.NoBody, 0, nil }
