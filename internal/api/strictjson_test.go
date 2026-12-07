package api_test

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
)

func strictChain(t *testing.T, limit int64) http.Handler {
	t.Helper()
	v, err := api.NewValidator(loadTestSpec(t), api.NewErrorWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	ew := api.NewErrorWriter(nil)
	return api.RequestID(api.StrictJSON(limit, ew)(v.Middleware(echo)))
}

func TestStrictJSON(t *testing.T) {
	h := strictChain(t, 64)
	cases := []struct {
		name, body string
		status     int
		rule       string
	}{
		{"valid", `{"name":"ok"}`, 200, ""},
		{"valid with whitespace after", "{\"name\":\"ok\"}\n  ", 200, ""},
		{"trailing data", `{"name":"ok"}{"name":"x"}`, 400, "trailingData"},
		{"trailing garbage", `{"name":"ok"} zz`, 400, "trailingData"},
		{"invalid JSON", `{"name":`, 400, "parse"},
		{"unknown field", `{"name":"ok","admin":true}`, 400, "additionalProperties"},
		{"over the cap", `{"name":"` + strings.Repeat("a", 100) + `"}`, 413, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, h, postThing(t, tc.body))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.status, rec.Body)
			}
			if tc.status == 200 {
				if rec.Body.String() != tc.body {
					t.Fatalf("handler got %q, want the body unchanged", rec.Body)
				}
				return
			}
			p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
			if tc.rule != "" && !slices.ContainsFunc(p.Errors, func(e struct {
				Path string `json:"path"`
				Rule string `json:"rule"`
			},
			) bool {
				return e.Rule == tc.rule
			}) {
				t.Fatalf("errors = %+v, want rule %s", p.Errors, tc.rule)
			}
		})
	}
}

func TestStrictJSONCapsNonJSONBodiesToo(t *testing.T) {
	r := newReq(t, http.MethodPost, "/things", strings.NewReader(strings.Repeat("x", 100)))
	r.Header.Set("Content-Type", "text/plain")
	if rec := serve(t, strictChain(t, 64), r); rec.Code != 413 {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestStrictJSONLeavesBodilessRequestsAlone(t *testing.T) {
	if rec := serve(t, strictChain(t, 64), newReq(t, http.MethodGet, "/things/1", nil)); rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestHandlerCapsBodies(t *testing.T) {
	r := newReq(t, http.MethodPost, "/anything", strings.NewReader(strings.Repeat("x", int(api.MaxBodyBytes)+1)))
	r.Header.Set("Content-Type", "application/json")
	if rec := serve(t, api.NewHandler(api.Options{}), r); rec.Code != 413 {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

// The gate answers an /api/ path outside the spec before the body is read: no 1 MiB read for a request that goes
// nowhere.
func TestHandlerDoesntReadBodiesOfUnknownAPIPaths(t *testing.T) {
	body := &countingReader{r: strings.NewReader(strings.Repeat("x", int(api.MaxBodyBytes)+1))}
	r := newReq(t, http.MethodPost, "/api/anything", body)
	r.Header.Set("Content-Type", "application/json")
	if rec := serve(t, api.NewHandler(api.Options{}), r); rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if body.n != 0 {
		t.Fatalf("%d body bytes read", body.n)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// lintRequestBodies reports every object schema in a JSON request body that doesn't set additionalProperties: false,
// so unknown fields are rejected by request validation (ADR-0020: strict decoding).
func lintRequestBodies(doc *openapi3.T) []string {
	var out []string
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if op.RequestBody == nil || op.RequestBody.Value == nil {
				continue
			}
			for ct, mt := range op.RequestBody.Value.Content {
				if mt.Schema != nil {
					lintSchema(mt.Schema.Value, fmt.Sprintf("%s %s %s", method, path, ct), &out, map[*openapi3.Schema]bool{})
				}
			}
		}
	}
	return out
}

func lintSchema(s *openapi3.Schema, where string, out *[]string, seen map[*openapi3.Schema]bool) {
	if s == nil || seen[s] {
		return
	}
	seen[s] = true
	isObject := (s.Type != nil && s.Type.Includes("object")) || len(s.Properties) > 0
	closed := s.AdditionalProperties.Has != nil && !*s.AdditionalProperties.Has
	typedMap := s.AdditionalProperties.Schema != nil // a map: any key, values of one schema
	if isObject && !closed && !typedMap {
		*out = append(*out, where+": object without additionalProperties: false (or a schema for a map)")
	}
	if typedMap {
		lintSchema(s.AdditionalProperties.Schema.Value, where+"/*", out, seen)
	}
	for name, p := range s.Properties {
		lintSchema(p.Value, where+"/"+name, out, seen)
	}
	if s.Items != nil {
		lintSchema(s.Items.Value, where+"/items", out, seen)
	}
	for _, group := range []openapi3.SchemaRefs{s.AllOf, s.OneOf, s.AnyOf} {
		for _, r := range group {
			lintSchema(r.Value, where, out, seen)
		}
	}
}

func TestSpecRequestBodiesRejectUnknownFields(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range lintRequestBodies(spec) {
		t.Error(problem)
	}
}

func TestSpecLintCatchesAnOpenObject(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.1.0
info: {title: t, version: "0"}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              properties:
                inner: {type: object, properties: {a: {type: string}}}
      responses: {"200": {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}
	got := lintRequestBodies(doc)
	if len(got) != 1 || !strings.Contains(got[0], "/inner") {
		t.Fatalf("lint = %v, want one finding at /inner", got)
	}
	// The test spec used by the validation tests is closed, so it passes.
	if got := lintRequestBodies(loadTestSpec(t)); len(got) != 0 {
		t.Fatalf("lint of the closed test spec = %v", got)
	}
}
