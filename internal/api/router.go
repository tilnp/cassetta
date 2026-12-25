package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/tilnp/cassetta/internal/api/gen"
)

// fallbackPattern catches everything the generated routes don't match.
const fallbackPattern = "/"

// methods are probed to build a 405's Allow header.
var methods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
}

// newRouter registers the generated operations on a standard ServeMux, plus the fallback, behind checkTarget. v gives the body schemas
// that binding errors are reported against.
func newRouter(ss strictServer, app http.Handler, ew *ErrorWriter, v *Validator) http.Handler {
	mux := http.NewServeMux()
	// What the validator accepted and the generated code can't bind or decode (6.0 for an integer) is a client
	// error naming the field; a failure while responding is ours.
	clientError := func(w http.ResponseWriter, r *http.Request, err error) {
		ew.Write(w, r, bindingError(err, v.bodySchema(r)))
	}
	strict := gen.NewStrictHandlerWithOptions(ss, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  clientError,
		ResponseErrorHandlerFunc: ew.Write,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		BaseRouter: mux,
		// API and health answers describe the current state: never cached by a browser or proxy.
		Middlewares:      []gen.MiddlewareFunc{noStore, withHead},
		ErrorHandlerFunc: clientError, // parameter binding
	})
	mux.Handle(fallbackPattern, fallback(mux, app, ew))
	return checkTarget(mux, ew)
}

// checkTarget answers the request targets the ServeMux would answer itself, not with a problem: "*", which only an
// OPTIONS request may have (RFC 9112 section 3.2.4), is an empty 200 for that one and a 400 for any other, and a CONNECT to an authority ("host:443"), which has no
// path, a 404: this is no proxy.
func checkTarget(next http.Handler, ew *ErrorWriter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.RequestURI == "*" && r.Method == http.MethodOptions:
			w.WriteHeader(http.StatusOK)
		case r.RequestURI == "*":
			ew.WriteStatus(w, r, http.StatusBadRequest)
		case r.Method == http.MethodConnect && r.URL.Path == "":
			ew.WriteStatus(w, r, http.StatusNotFound)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// fallback answers what no route matched: a known path with another method → 405 with Allow; an unknown /api/
// path → 404 problem (never the SPA shell); any other GET/HEAD → the SPA (404 without one).
func fallback(mux *http.ServeMux, app http.Handler, ew *ErrorWriter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if allow := allowedMethods(mux, r); len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			ew.WriteStatus(w, r, http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			ew.WriteStatus(w, r, http.StatusNotFound)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			ew.WriteStatus(w, r, http.StatusMethodNotAllowed)
			return
		}
		if app == nil {
			ew.WriteStatus(w, r, http.StatusNotFound)
			return
		}
		app.ServeHTTP(w, r)
	})
}

// allowedMethods lists the methods some route other than the fallback serves for r's path.
func allowedMethods(mux *http.ServeMux, r *http.Request) []string {
	var allow []string
	for _, m := range methods {
		probe := r.Clone(r.Context())
		probe.Method = m
		if _, pattern := mux.Handler(probe); pattern != fallbackPattern && pattern != "" {
			allow = append(allow, m)
		}
	}
	if slices.Contains(allow, r.Method) {
		return nil // the route exists for this method; not a 405
	}
	return allow
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
