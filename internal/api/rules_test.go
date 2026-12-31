package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// ADR-0025: a 400 lists every failing field and its rule, whichever of kin-openapi's validators the schema gets.
// The JSON Schema one puts several failures on one object into one error, its causes only in Origin; the legacy
// one (a schema with a $ref inside) calls an unknown property "properties".
func TestEveryFailureIsListedWithItsRule(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	for _, tc := range []struct {
		method, path, body string
		want               []string // "path rule", in any order
	}{
		{"POST", "/api/setup", `{"x":1}`, []string{" additionalProperties", "/lbUsername required"}},
		{"POST", "/api/setup", `{"lbUsername":"","y":2}`, []string{" additionalProperties", "/lbUsername minLength"}},
		{"POST", "/api/setup", `{"lbUsername":5,"x":1}`, []string{" additionalProperties", "/lbUsername type"}},
		{"POST", "/api/session", `{"z":1}`, []string{" additionalProperties", "/password required"}},
		{"PUT", "/api/settings/password", `{"currentPassword":5,"x":1}`, []string{" additionalProperties", "/currentPassword type", "/newPassword required"}},
		{"PUT", "/api/settings/timezone", `{"z":1}`, []string{" additionalProperties", "/timezone required"}},
		{"PUT", "/api/settings/sync-schedule", `{"enabled":"x","intervalHours":5}`, []string{"/enabled type", "/intervalHours enum"}},
		{"PUT", "/api/settings/guest-access", `{"timeframes":["custom"],"heatmap":true,"showMore":false,"y":2,"rewind":` + defaultRewind + `}`, []string{" additionalProperties"}},
		{"PUT", "/api/settings/timezone", `{"timezone":"UTC","z":1}`, []string{" additionalProperties"}},
		// The legacy validator calls a forbidden null "nullable" (OpenAPI 3.0); the JSON Schema one, "type".
		{"PUT", "/api/settings/guest-access", `{"timeframes":null,"heatmap":true,"showMore":false,"rewind":` + defaultRewind + `}`, []string{"/timeframes type"}},
		{"PUT", "/api/settings/guest-access", `{"timeframes":[],"showMore":true,"rewind":` + defaultRewind + `}`, []string{"/heatmap required"}},
		{"PUT", "/api/settings/guest-access", `{"timeframes":[],"heatmap":true,"rewind":` + defaultRewind + `}`, []string{"/showMore required"}},
		{"PUT", "/api/settings/guest-access", `null`, []string{" type"}},
		{"PUT", "/api/settings/rewind-cards", `{}`, []string{"/off required"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":null}`, []string{"/off type"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":"duo"}`, []string{"/off type"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":["main","duo","aCard"]}`, []string{"/off/0 enum", "/off/2 enum"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":["duo",null]}`, []string{"/off/1 enum"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":["duo","duo"]}`, []string{"/off uniqueItems"}},
		{"PUT", "/api/settings/rewind-cards", `{"off":[],"on":["duo"]}`, []string{" additionalProperties"}},
		{"POST", "/api/setup", `{"lbUsername":null}`, []string{"/lbUsername type"}},
		{"PUT", "/api/settings/keyboard-shortcuts", `{}`, []string{"/enabled required"}},
		{"PUT", "/api/settings/keyboard-shortcuts", `{"enabled":null}`, []string{"/enabled type"}},
		{"PUT", "/api/settings/keyboard-shortcuts", `{"enabled":"on"}`, []string{"/enabled type"}},
		{"PUT", "/api/settings/keyboard-shortcuts", `{"enabled":true,"o":"x"}`, []string{" additionalProperties"}},
		{"PUT", "/api/settings/theme", `{"theme":null}`, []string{"/theme type"}},
		{"PUT", "/api/settings/theme", `{"theme":"moss","css":"x"}`, []string{" additionalProperties"}},
		{"POST", "/api/settings/themes", `{"id":"1"}`, []string{" additionalProperties", "/colors required", "/name required"}},
		{"POST", "/api/settings/themes", `{"name":"Sunset","colors":{"background":"red","surface":"#fff","border":"url(x)","text":"#FFFFFF","mutedText":5}}`, []string{
			"/colors/accent required", "/colors/background pattern", "/colors/border pattern", "/colors/mutedText type", "/colors/surface pattern", "/colors/text pattern",
		}},
		{"PUT", "/api/settings/themes/1", `{"name":"Sunset","colors":` + strings.Replace(someColors, "{", `{"danger":"#ff0000",`, 1) + `}`, []string{"/colors additionalProperties"}},
	} {
		t.Run(tc.method+" "+tc.path+" "+tc.body, func(t *testing.T) {
			r := asAdminReq(newReq(t, tc.method, tc.path, strings.NewReader(tc.body)))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(api.CSRFHeader, "1")
			rec := serve(t, h, r)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d %s, want 400", rec.Code, rec.Body)
			}
			var got []string
			for _, e := range decodeProblem(t, rec.Header(), rec.Body.Bytes()).Errors {
				got = append(got, e.Path+" "+e.Rule)
			}
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("errors %q, want %q", got, want)
			}
		})
	}
}
