package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// validBodies holds a body the validator accepts for each operation that takes one. A new operation with a body
// fails TestEveryAnswerIsDeclared until it is added here.
var validBodies = map[string]string{
	"POST /api/session":                    `{"password":"right"}`,
	"POST /api/setup":                      `{"lbUsername":"rob"}`,
	"POST /api/setup/password":             `{"code":"0000-0000-0000-0000-0000-0000","password":"a password to declare"}`,
	"PUT /api/settings/password":           `{"currentPassword":"right","newPassword":"a password to declare"}`,
	"PUT /api/settings/timezone":           `{"timezone":"UTC"}`,
	"PUT /api/settings/guest-access":       `{"timeframes":["custom"],"heatmap":false}`,
	"PUT /api/settings/sync-schedule":      `{"enabled":true,"intervalHours":6}`,
	"PUT /api/settings/cover-art":          `{"enabled":false}`,
	"PUT /api/settings/rewind-cards":       `{"off":["duo"]}`,
	"PUT /api/settings/keyboard-shortcuts": `{"enabled":false}`,
	"PUT /api/settings/theme":              `{"theme":"midnight"}`,
	"POST /api/settings/themes":            `{"name":"Sunset","colors":` + someColors + `}`,
	"PUT /api/settings/themes/1":           `{"name":"Sunset","colors":` + someColors + `}`,
	"POST /api/imports":                    "PK\x03\x04 an upload is not validated",
	"POST /api/restore":                    "PK\x03\x04 an upload is not validated",
	"POST /api/syncs":                      `{"mode":"incremental"}`,
}

// bodyTypes are the media types of the bodies that are not JSON.
var bodyTypes = map[string]string{"POST /api/imports": "application/zip", "POST /api/restore": "application/zip"}

// overCap is a request of o over its body cap: an upload declares a length over its own cap (it is streamed, never
// sent whole here); a JSON body is one byte over MaxBodyBytes.
func overCap(t *testing.T, o operation) *http.Request {
	t.Helper()
	name := o.method + " " + o.path
	if _, ok := bodyTypes[name]; ok {
		r := adminRequest(t, o, validBodies[name])
		r.ContentLength = importexport.DefaultMaxUploadBytes + 1
		return r
	}
	return adminRequest(t, o, strings.Repeat(" ", int(api.MaxBodyBytes)+1))
}

func adminRequest(t *testing.T, o operation, body string) *http.Request {
	t.Helper()
	r := asAdminReq(newReq(t, o.method, o.path, strings.NewReader(body)))
	contentType, ok := bodyTypes[o.method+" "+o.path]
	if !ok {
		contentType = "application/json"
	}
	r.Header.Set("Content-Type", contentType)
	r.Header.Set(api.CSRFHeader, "1")
	return r
}

// ADR-0004: every status an operation answers is one the spec declares for it. Each operation of the spec is sent
// by the admin to a handler with only the sign-in wired, so the services it needs answer the generic 503. An
// operation that takes a body is also sent one over the cap (413) and one of another media type (415); one that
// takes none ignores a body: a malformed one or one over the cap is not a 400 or 413 it doesn't declare.
func TestEveryAnswerIsDeclared(t *testing.T) {
	t.Parallel()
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
		// The body's own failures: over the cap (413) and another media type (415).
		for want, r := range map[int]*http.Request{
			http.StatusRequestEntityTooLarge: overCap(t, o),
			http.StatusUnsupportedMediaType:  with(adminRequest(t, o, body), "Content-Type", "text/plain"),
		} {
			rec := serve(t, h, r)
			if rec.Code != want {
				t.Errorf("%s: %d, want %d", name, rec.Code, want)
			}
			validateResponse(t, r, rec)
		}
	}
	if bodyless == 0 {
		t.Fatal("no operation without a body: nothing checked")
	}
}
