package api_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
)

// Operations open to guests, as "METHOD path" (ADR-0015 amendment). Adding one is a security decision: it changes
// this list in the same diff, where review sees it.
var (
	publicOperations = []string{"GET /livez", "GET /readyz", "POST /api/session", "GET /api/setup", "POST /api/setup/password"} // security: []
	mixedOperations  = []string{                                                                                                // security: [{}, {session: []}]
		"GET /api/session", "DELETE /api/session", "GET /api/stats/top-artists", "GET /api/stats/top-tracks",
		"GET /api/stats/top-releases", "GET /api/stats/heatmap", "GET /api/stats/totals", "GET /api/stats/streaks",
		"GET /api/viewer", "GET /api/art/{kind}/{id}", "GET /api/rewind", "GET /api/rewind/{period}",
	}
)

// specOperations lists the spec's operations as "METHOD path" with their operation.
func specOperations(t *testing.T) map[string]*openapi3.Operation {
	t.Helper()
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]*openapi3.Operation{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			ops[method+" "+path] = op
		}
	}
	if len(ops) == 0 {
		t.Fatal("the spec has no operations")
	}
	return ops
}

// The spec's security is one of three forms, admin-only by default, and only the listed operations are open to
// guests. This reads the spec on its own, without the gate's classification.
func TestSpecSecurity(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Security) != 1 || !isSessionOnly(spec.Security[0]) {
		t.Fatalf("top-level security = %v, want [{session: []}] (admin-only by default)", spec.Security)
	}
	schemes := spec.Components.SecuritySchemes
	if len(schemes) != 1 || schemes["session"] == nil || schemes["session"].Value == nil {
		t.Fatalf("security schemes = %v, want only session", slices.Sorted(maps.Keys(schemes)))
	}
	if s := schemes["session"].Value; s.Type != "apiKey" || s.In != "cookie" || s.Name != api.SessionCookieName(true) {
		t.Fatalf("session scheme = %s in %s named %q, want apiKey in cookie named %q", s.Type, s.In, s.Name,
			api.SessionCookieName(true))
	}
	var public, mixed []string
	for name, op := range specOperations(t) {
		switch {
		case op.Security == nil:
		case len(*op.Security) == 0:
			public = append(public, name)
		case len(*op.Security) == 2 && len((*op.Security)[0]) == 0 && isSessionOnly((*op.Security)[1]):
			mixed = append(mixed, name)
		default:
			t.Errorf("%s (%s): security %v is none of: absent (admin), [] (public), [{}, {session: []}] (mixed)",
				name, op.OperationID, *op.Security)
		}
	}
	slices.Sort(public)
	slices.Sort(mixed)
	if !slices.Equal(public, slices.Sorted(slices.Values(publicOperations))) {
		t.Errorf("public operations = %v, want %v", public, publicOperations)
	}
	if !slices.Equal(mixed, slices.Sorted(slices.Values(mixedOperations))) {
		t.Errorf("mixed operations = %v, want %v", mixed, mixedOperations)
	}
}

func isSessionOnly(r openapi3.SecurityRequirement) bool {
	scopes, ok := r["session"]
	return ok && len(r) == 1 && len(scopes) == 0
}
