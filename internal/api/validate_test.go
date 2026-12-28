package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// testSpec has operations with parameters and a body, which the real spec doesn't have yet.
const testSpec = `
openapi: 3.1.0
components:
  schemas:
    Item: {type: string, enum: [a, b]}
info: {title: test, version: "0"}
paths:
  /things/{id}:
    get:
      operationId: getThing
      parameters:
        - {name: id, in: path, required: true, schema: {type: integer, minimum: 1}}
        - {name: limit, in: query, schema: {type: integer, maximum: 500}}
      responses:
        "200": {description: ok}
  /labels/{name}:
    get:
      operationId: getLabel
      parameters:
        - {name: name, in: path, required: true, schema: {type: string, maxLength: 20}}
        - {name: q, in: query, schema: {type: string, maxLength: 20}}
        - {name: kind, in: query, schema: {type: string, enum: [a, b]}}
        - {name: tags, in: query, explode: true, schema: {type: array, items: {type: string}}}
      responses:
        "200": {description: ok}
  /search:
    get:
      operationId: search
      parameters:
        - name: filter
          in: query
          style: deepObject
          explode: true
          schema: {type: object, additionalProperties: {type: string, maxLength: 3}}
        - name: where
          in: query
          content:
            application/json:
              schema: {type: object, additionalProperties: {type: string, maxLength: 3}}
      responses:
        "200": {description: ok}
  /things:
    post:
      operationId: createThing
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [name]
              properties:
                name: {type: string, maxLength: 5}
                tags: {type: array, items: {type: string, maxLength: 3}}
                labels: {type: object, additionalProperties: {type: string, maxLength: 3}}
      responses:
        "200": {description: ok}
  /lists:
    post:
      operationId: createList
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [items, meta, name]
              properties:
                items: {type: array, uniqueItems: true, maxItems: 9, items: {$ref: "#/components/schemas/Item"}}
                meta: {type: object, additionalProperties: false, required: [owner], properties: {owner: {type: string}}}
                name: {type: string}
      responses:
        "200": {description: ok}
`

func loadTestSpec(t testing.TB) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(testSpec))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return doc
}

// echo answers 200 with the body it received, so tests see the body survived validation.
var echo = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	_, _ = w.Write(b)
})

func validated(t *testing.T) http.Handler {
	t.Helper()
	v, err := api.NewValidator(loadTestSpec(t), api.NewErrorWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	return api.RequestID(v.Middleware(echo))
}

func postThing(t *testing.T, body string) *http.Request {
	t.Helper()
	r := newReq(t, http.MethodPost, "/things", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestValidationRejectsWithFieldsAndRulesOnly(t *testing.T) {
	h := validated(t)
	cases := []struct {
		name   string
		req    *http.Request
		fields []string // path:rule
		value  string   // must not appear in the body
	}{
		{"path param type", newReq(t, http.MethodGet, "/things/abcvalue", nil), []string{"id:type"}, "abcvalue"},
		{"path param minimum", newReq(t, http.MethodGet, "/things/0", nil), []string{"id:minimum"}, ""},
		{"query maximum", newReq(t, http.MethodGet, "/things/1?limit=98765", nil), []string{"limit:maximum"}, "98765"},
		{"body maxLength", postThing(t, `{"name":"toolongvalue"}`), []string{"/name:maxLength"}, "toolongvalue"},
		{"body unknown field", postThing(t, `{"name":"ok","xsecretkey":"xsecretval"}`), []string{":additionalProperties"}, "xsecret"},
		{"body missing required", postThing(t, `{}`), []string{"/name:required"}, ""},
		{"nested array item", postThing(t, `{"name":"a","tags":["ok","waytoolong"]}`), []string{"/tags/1:maxLength"}, "waytoolong"},
		{"body missing", postThing(t, ``), []string{":required"}, ""},
		{"malformed JSON", postThing(t, `{"name":"zzbroken`), []string{":parse"}, "zzbroken"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, h, tc.req)
			if rec.Code != 400 {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
			p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
			var got []string
			for _, e := range p.Errors {
				got = append(got, e.Path+":"+e.Rule)
			}
			for _, f := range tc.fields {
				if !slices.Contains(got, f) {
					t.Errorf("errors = %v, want %s", got, f)
				}
			}
			if tc.value != "" && strings.Contains(rec.Body.String(), tc.value) {
				t.Errorf("body echoes the submitted value %q: %s", tc.value, rec.Body)
			}
		})
	}
}

func TestValidationWrongContentTypeIs415(t *testing.T) {
	r := newReq(t, http.MethodPost, "/things", strings.NewReader(`name=x`))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if rec := serve(t, validated(t), r); rec.Code != 415 {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
}

func TestValidationPassesValidRequestsWithBodyIntact(t *testing.T) {
	h := validated(t)
	body := `{"name":"ok","tags":["a"]}`
	if rec := serve(t, h, postThing(t, body)); rec.Code != 200 || rec.Body.String() != body {
		t.Fatalf("POST = %d %q, want 200 with the body echoed", rec.Code, rec.Body)
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/things/7?limit=500", nil)); rec.Code != 200 {
		t.Fatalf("GET = %d, want 200", rec.Code)
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/not/in/spec", nil)); rec.Code != 200 {
		t.Fatalf("a path outside the spec = %d, want it passed through", rec.Code)
	}
}

// parsedSpec is the real spec and its validator, with the spec as it was right after parsing.
type parsedSpec struct {
	doc    *openapi3.T
	v      *api.Validator
	parsed []byte // doc as JSON
}

// responseSpec is parsed once for all tests: parsing it for every answer took most of some tests' time. Only
// validateResponse validates with it, and TestMain fails the run if it has changed.
var responseSpec = sync.OnceValues(func() (parsedSpec, error) {
	doc, err := gen.GetSpec()
	if err != nil {
		return parsedSpec{}, err
	}
	parsed, err := json.Marshal(doc)
	if err != nil {
		return parsedSpec{}, err
	}
	v, err := api.NewValidator(doc, api.NewErrorWriter(nil))
	return parsedSpec{doc, v, parsed}, err
})

func TestMain(m *testing.M) {
	code := m.Run()
	if err := responseSpecUnchanged(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		code = 1
	}
	os.Exit(code)
}

// responseSpecUnchanged says whether the shared spec is still as it was parsed: a test, or the validation itself, that
// changed it would change what later tests check.
func responseSpecUnchanged() error {
	s, err := responseSpec()
	if err != nil {
		return err
	}
	now, err := json.Marshal(s.doc)
	if err == nil && !bytes.Equal(now, s.parsed) {
		err = errors.New("the spec that validateResponse shares was changed")
	}
	return err
}

// validateResponse checks a recorded response against the real spec (ADR-0004: responses validated in tests).
func validateResponse(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	spec, err := responseSpec()
	if err != nil {
		t.Fatal(err)
	}
	route, params, ok := spec.v.FindRoute(req)
	if !ok {
		t.Fatalf("%s %s is not in the spec", req.Method, req.URL.Path)
	}
	err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(strings.NewReader(rec.Body.String())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	})
	if err != nil {
		t.Fatalf("%s %s → %d does not match the spec: %v\nbody: %s", req.Method, req.URL.Path, rec.Code, err, rec.Body)
	}
}

func TestHealthResponsesMatchTheSpec(t *testing.T) {
	for _, rep := range []bool{true, false} {
		h := api.NewHandler(api.Options{Version: "dev", Health: stubHealth{readyReport(rep)}})
		for _, path := range []string{"/livez", "/readyz"} {
			req := newReq(t, http.MethodGet, path, nil)
			validateResponse(t, req, serve(t, h, req))
		}
	}
}

func TestResponseValidationCatchesAMismatch(t *testing.T) {
	req := newReq(t, http.MethodGet, "/livez", nil)
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	rec.WriteHeader(200)
	_, _ = io.WriteString(rec, `{"status":"ok"}`) // version missing
	spec, _ := gen.GetSpec()
	v, _ := api.NewValidator(spec, api.NewErrorWriter(nil))
	route, params, _ := v.FindRoute(req)
	err := openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 rec.Code, Header: rec.Header(), Body: io.NopCloser(rec.Body),
	})
	if err == nil {
		t.Fatal("a body without version passed response validation")
	}
}

func TestHandlerValidatesAndLogsTheRoute(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{Logger: testLogger(&buf)})
	rec := serve(t, h, newReq(t, http.MethodGet, "/livez", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /livez = %d", rec.Code)
	}
	for _, l := range logLines(t, &buf) {
		if l["msg"] == "request" && l["route"] != "GET /livez" {
			t.Fatalf("route = %v, want GET /livez", l["route"])
		}
	}
}

// TestValidationNeverLogsSubmittedValues: the debug log line of a 400 names fields and rules, never values (ADR-0020).
func TestValidationNeverLogsSubmittedValues(t *testing.T) {
	var buf bytes.Buffer
	ew := api.NewErrorWriter(testLogger(&buf))
	v, err := api.NewValidator(loadTestSpec(t), ew)
	if err != nil {
		t.Fatal(err)
	}
	h := api.RequestID(v.Middleware(echo))
	for _, body := range []string{
		`{"name":"hunter2-secret"}`,
		`{"name":"ok","password":"hunter2-secret"}`,
		`{"name":"ok","tags":["hunter2-secret"]}`,
	} {
		buf.Reset()
		if rec := serve(t, h, postThing(t, body)); rec.Code != 400 {
			t.Fatalf("%s: status %d, want 400", body, rec.Code)
		}
		if strings.Contains(buf.String(), "hunter2") {
			t.Errorf("the log has the submitted value: %s", buf.String())
		}
		if !strings.Contains(buf.String(), `"msg":"request failed"`) {
			t.Errorf("no log line for the 400: %s", buf.String())
		}
	}
	buf.Reset()
	serve(t, h, newReq(t, http.MethodGet, "/things/1?limit=hunter2", nil))
	if strings.Contains(buf.String(), "hunter2") {
		t.Errorf("the log has the submitted parameter: %s", buf.String())
	}
}

// TestValidationSeesTheParameterTheHandlerGets: the ServeMux matches escaped segments, so "1%2Fx" is one segment
// whose value is "1/x"; validation must check that value, not "1".
func TestValidationSeesTheParameterTheHandlerGets(t *testing.T) {
	h := validated(t)
	for _, path := range []string{"/things/1%2Fx", "/things/1%2F2"} {
		if rec := serve(t, h, newReq(t, http.MethodGet, path, nil)); rec.Code != 400 {
			t.Errorf("GET %s = %d, want 400 (id is not an integer)", path, rec.Code)
		}
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/things/%31", nil)); rec.Code != 200 {
		t.Errorf("GET /things/%%31 (id 1) = %d, want 200", rec.Code)
	}
}

// TestValidationPathNeverEchoesAMapKey: keys of a map (additionalProperties schema) are input; the path names the
// map and a "*" instead.
func TestValidationPathNeverEchoesAMapKey(t *testing.T) {
	rec := serve(t, validated(t), postThing(t, `{"name":"a","labels":{"xsecretkey":"toolong"}}`))
	if rec.Code != 400 {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "xsecretkey") {
		t.Fatalf("the body echoes a submitted key: %s", rec.Body)
	}
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	if len(p.Errors) != 1 || p.Errors[0].Path != "/labels/*" || p.Errors[0].Rule != "maxLength" {
		t.Fatalf("errors = %+v, want /labels/* maxLength", p.Errors)
	}
}

// TestValidationParameterPathNeverEchoesAMapKey: an object parameter's keys are input too; like a body, the path
// names the parameter and a "*", in the body and in the debug log.
func TestValidationParameterPathNeverEchoesAMapKey(t *testing.T) {
	var buf bytes.Buffer
	v, err := api.NewValidator(loadTestSpec(t), api.NewErrorWriter(testLogger(&buf)))
	if err != nil {
		t.Fatal(err)
	}
	h := api.RequestID(v.Middleware(echo))
	for target, want := range map[string]string{
		"/search?filter[xsecretkey]=toolong":                           "filter/*",
		"/search?where=" + url.QueryEscape(`{"xsecretkey":"toolong"}`): "where/*",
	} {
		buf.Reset()
		rec := serve(t, h, newReq(t, http.MethodGet, target, nil))
		if rec.Code != 400 {
			t.Fatalf("%s: status = %d, want 400", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "xsecretkey") || strings.Contains(buf.String(), "xsecretkey") {
			t.Errorf("%s: a submitted key is echoed: body %s log %s", target, rec.Body, buf.String())
		}
		p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
		if len(p.Errors) != 1 || p.Errors[0].Path != want || p.Errors[0].Rule != "maxLength" {
			t.Errorf("%s: errors = %+v, want %s maxLength", target, p.Errors, want)
		}
	}
}

// A missing required property is named once, at its own path. kin-openapi reports it in two forms, depending on the
// schema (/lists has a $ref inside): once per property with the pointer at the property, or once at the object;
// the first was named twice ("/items/items") and every missing name under each property.
func TestMissingRequiredPropertiesAreNamedOnce(t *testing.T) {
	h := validated(t)
	for _, tc := range []struct {
		path, body string
		want       []string
	}{
		{"/lists", `{}`, []string{"/items:required", "/meta:required", "/name:required"}},
		{"/lists", `{"items":[],"name":"x"}`, []string{"/meta:required"}},
		{"/lists", `{"items":[],"meta":{},"name":"x"}`, []string{"/meta/owner:required"}},
		{"/lists", `{"meta":{"owner":"o"},"name":"x"}`, []string{"/items:required"}},
		{"/things", `{}`, []string{"/name:required"}},
	} {
		body, want := tc.body, tc.want
		r := newReq(t, http.MethodPost, tc.path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		rec := serve(t, h, r)
		if rec.Code != 400 {
			t.Fatalf("%s: status %d, want 400", body, rec.Code)
		}
		var got []string
		for _, e := range decodeProblem(t, rec.Header(), rec.Body.Bytes()).Errors {
			got = append(got, e.Path+":"+e.Rule)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: errors %v, want %v", body, got, want)
		}
	}
}

// A string parameter that isn't UTF-8 once percent-decoded is a 400 naming it (rule utf8), whatever its schema
// (kin-openapi's pattern and enum checks would see replacement characters, and the generated binder passes the
// bytes on): per kind, a path and a query parameter, a list item and a deepObject key. The value is never logged.
func TestValidationRefusesParametersThatArentUTF8(t *testing.T) {
	var buf bytes.Buffer
	ew := api.NewErrorWriter(testLogger(&buf))
	v, err := api.NewValidator(loadTestSpec(t), ew)
	if err != nil {
		t.Fatal(err)
	}
	h := api.RequestID(v.Middleware(echo))
	for _, c := range []struct {
		target string
		fields []string
	}{
		{"/labels/ab%FFsecret", []string{"name:utf8"}},
		{"/labels/ok?q=ab%FFsecret", []string{"q:utf8"}},
		{"/labels/ok?kind=%FFsecret", []string{"kind:utf8"}},
		{"/labels/ok?tags=a&tags=%C3secret", []string{"tags:utf8"}},
		{"/labels/%FFsecret?q=%FF", []string{"name:utf8", "q:utf8"}},
		{"/search?filter%5B%FFsecret%5D=x", []string{"filter:utf8"}},
		{"/search?filter%5Bk%5D=%FFsecret", []string{"filter:utf8"}},
	} {
		buf.Reset()
		rec := serve(t, h, newReq(t, http.MethodGet, c.target, nil))
		if rec.Code != 400 {
			t.Errorf("GET %s = %d, want 400", c.target, rec.Code)
			continue
		}
		if got := problemFields(t, rec); !slices.Equal(got, c.fields) {
			t.Errorf("GET %s: fields %v, want %v", c.target, got, c.fields)
		}
		if strings.Contains(rec.Body.String(), "secret") || strings.Contains(buf.String(), "secret") {
			t.Errorf("GET %s: the value leaked: %s %s", c.target, rec.Body.String(), buf.String())
		}
	}
	// Valid UTF-8, encoded or not, passes; an undeclared parameter is not this check's business, nor is a key that
	// only looks like a declared form parameter's deepObject key.
	for _, target := range []string{
		"/labels/%C3%A9t%C3%A9?q=%E2%82%AC&kind=a&tags=%C3%A9", "/labels/ok?other=%FF", "/labels/ok?q%5Bx%5D=%FF",
	} {
		if rec := serve(t, h, newReq(t, http.MethodGet, target, nil)); rec.Code != 200 {
			t.Errorf("GET %s = %d, want 200: %s", target, rec.Code, rec.Body.String())
		}
	}
}

// The spec declares the cap on a 400's list of failures (ADR-0025).
func TestSpecDeclaresTheErrorCap(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range spec.Components.Schemas["ValidationProblem"].Value.AllOf {
		if e := s.Value.Properties["errors"]; e != nil && e.Value.MaxItems != nil && *e.Value.MaxItems == maxErrors {
			return
		}
	}
	t.Fatalf("the spec doesn't declare maxItems: %d for a ValidationProblem's errors", maxErrors)
}

const maxErrors = 100

// A body with hundreds of thousands of invalid items gets a 400 of bounded size and a debug log line as short (ADR-0025).
// It took minutes and tens of MB. The work is bounded by the collector's limit (TestCollectorStopsAtTheMost): a stopwatch
// here failed on a busy CI runner.
func TestAHugeInvalidListGetsASmall400(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Logger: testLogger(&log)})
	r := asAdminReq(newReq(t, http.MethodPut, "/api/settings/guest-access",
		strings.NewReader(`{"timeframes":[`+strings.Repeat("0,", 500_000)+`0],"heatmap":true,"showMore":true}`)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	rec := serve(t, h, r)
	if rec.Code != http.StatusBadRequest || rec.Body.Len() > 16<<10 {
		t.Fatalf("got %d with %d bytes, want a 400 of at most 16 KiB", rec.Code, rec.Body.Len())
	}
	if got := problemFields(t, rec); len(got) != maxErrors {
		t.Errorf("%d failures listed, want %d", len(got), maxErrors)
	}
	if log.Len() > 16<<10 {
		t.Errorf("%d bytes logged", log.Len())
	}
}

// A service's list of failures has the same cap.
func TestAServicesLongListIsCutToo(t *testing.T) {
	var log bytes.Buffer
	ve := &errs.ValidationError{}
	for i := range 5000 {
		ve.Fields = append(ve.Fields, errs.FieldError{Path: "/items/" + strconv.Itoa(i), Rule: "enum"})
	}
	rec := serve(t, errorHandler(api.NewErrorWriter(testLogger(&log)), ve), newReq(t, http.MethodGet, "/", nil))
	if got := problemFields(t, rec); len(got) != maxErrors || got[0] != "/items/0:enum" {
		t.Errorf("%d failures listed, want the first %d", len(got), maxErrors)
	}
	if log.Len() > 16<<10 {
		t.Errorf("%d bytes logged", log.Len())
	}
}
