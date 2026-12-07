package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
)

// validBodies holds a body the validator accepts for each operation that takes one. A new operation with a body
// fails TestEveryAnswerIsDeclared until it is added here.
var validBodies = map[string]string{
	"POST /api/session":                  `{"password":"right"}`,
	"POST /api/setup":                    `{"lbUsername":"rob"}`,
	"PUT /api/settings/timezone":         `{"timezone":"UTC"}`,
	"PUT /api/settings/guest-timeframes": `{"guestTimeframes":["year"]}`,
	"PUT /api/settings/sync-schedule":    `{"enabled":true,"intervalHours":6}`,
}

func adminRequest(t *testing.T, o operation, body string) *http.Request {
	t.Helper()
	r := asAdminReq(newReq(t, o.method, o.path, strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	return r
}

// ADR-0004: every status an operation answers is one the spec declares for it. Each operation of the spec is sent
// by the admin to a handler with only the sign-in wired, so the services it needs answer the generic 503. An
// operation that takes no body ignores one: a malformed body or one over the cap is not a 400 or 413 it doesn't
// declare.
func TestEveryAnswerIsDeclared(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Version: "dev", Health: stubHealth{readyReport(true)}})
	bodyless := 0
	for _, o := range operationsOf(t, spec) {
		name := o.method + " " + o.path
		if !o.body {
			bodyless++
			for kind, body := range map[string]string{
				"no body": "", "a malformed body": "{", "a body over the cap": strings.Repeat(" ", int(api.MaxBodyBytes)+1),
			} {
				r := adminRequest(t, o, body)
				rec := serve(t, h, r)
				if body != "" && (rec.Code == http.StatusBadRequest || rec.Code == http.StatusRequestEntityTooLarge) {
					t.Errorf("%s with %s: %d, want the body ignored", name, kind, rec.Code)
				}
				validateResponse(t, r, rec)
			}
			continue
		}
		body, ok := validBodies[name]
		if !ok {
			t.Errorf("%s takes a body: add a valid one to validBodies", name)
			continue
		}
		r := adminRequest(t, o, body)
		validateResponse(t, r, serve(t, h, r))
	}
	if bodyless == 0 {
		t.Fatal("no operation without a body: nothing checked")
	}
}
