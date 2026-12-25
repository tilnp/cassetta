package api

import (
	"net/http"

	"github.com/tilnp/cassetta/internal/api/opener"
)

// csp is the strict Content-Security-Policy of ADR-0020. Bootstrap data is JSON in <script type="application/json">,
// so no inline script is needed. A violation in development is a bug to fix, not a reason to relax this.
const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// SecurityHeaders sets the ADR-0020 headers on every response, before the handler runs, so errors and panics get
// them too. HSTS only when secure cookies are on (the deployment is behind TLS).
func SecurityHeaders(hsts bool) func(http.Handler) http.Handler {
	coop := opener.Policy() // empty only in an e2e build, for WebKit
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			if coop != "" {
				h.Set("Cross-Origin-Opener-Policy", coop)
			}
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}
