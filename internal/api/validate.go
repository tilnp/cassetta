package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Validator checks requests against the OpenAPI spec before they reach a handler (ADR-0004). Routes are found with a
// ServeMux built from the spec's paths, so routing matches the generated server's exactly.
type Validator struct {
	lookup *http.ServeMux
	routes map[string]*routers.Route // by ServeMux pattern
	ew     *ErrorWriter
}

// NewValidator indexes the spec's operations.
func NewValidator(spec *openapi3.T, ew *ErrorWriter) (*Validator, error) {
	v := &Validator{lookup: http.NewServeMux(), routes: map[string]*routers.Route{}, ew: ew}
	noop := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			pattern := method + " " + path
			if err := register(v.lookup, pattern, noop); err != nil {
				return nil, err
			}
			v.routes[pattern] = &routers.Route{
				Spec: spec, Path: path, PathItem: item, Method: method, Operation: op,
			}
		}
	}
	return v, nil
}

// register is ServeMux.Handle without the panic on an invalid or conflicting pattern.
func register(mux *http.ServeMux, pattern string, h http.Handler) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New("openapi path " + strconv.Quote(pattern) + " is not a valid route pattern")
		}
	}()
	mux.Handle(pattern, h)
	return nil
}

// FindRoute returns the spec operation for r and its path parameters.
func (v *Validator) FindRoute(r *http.Request) (*routers.Route, map[string]string, bool) {
	_, pattern := v.lookup.Handler(r)
	route, ok := v.routes[pattern]
	if !ok {
		return nil, nil, false
	}
	return route, pathParams(route.Path, cleanPath(r.URL.EscapedPath())), true
}

// cleanPath is the form of an escaped path that the ServeMux matches: "." and ".." resolved, repeated slashes merged, a
// trailing slash kept. A request for another form is redirected to it by the router.
func cleanPath(p string) string {
	clean := path.Clean("/" + p)
	if strings.HasSuffix(p, "/") && clean != "/" {
		clean += "/"
	}
	return clean
}

// pathParams maps {name} segments of an OpenAPI path template to the request path's segments. Like the ServeMux,
// it splits the escaped path and unescapes each segment, so "%2F" stays inside its segment and the value checked is
// the value r.PathValue gives the handler.
func pathParams(template, escapedPath string) map[string]string {
	params := map[string]string{}
	ts, ps := strings.Split(template, "/"), strings.Split(escapedPath, "/")
	for i, seg := range ts {
		if i < len(ps) && strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			v, err := url.PathUnescape(ps[i])
			if err != nil {
				v = ps[i] // the ServeMux matched it, so it unescapes; keep the raw form if not
			}
			params[seg[1:len(seg)-1]] = v
		}
	}
	return params
}

// Middleware validates requests for spec operations; anything else passes through (the router answers it).
func (v *Validator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, params, ok := v.FindRoute(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		notePattern(r, route.Method+" "+route.Path) // the generated route's pattern, also when validation rejects
		if err := checkUTF8Params(r, route, params); err != nil {
			v.ew.Write(w, r, err)
			return
		}
		stream, vr := streamed(route), r
		if stream {
			if err := checkMediaType(r, route); err != nil {
				v.ew.Write(w, r, err)
				return
			}
			// A streamed body is the handler's to read (streamUploads); the validator gets none. kin-openapi reads the
			// whole body for the body's validation and again for the security check (for its AuthenticationFunc).
			vr = r.WithContext(r.Context())
			vr.Body, vr.GetBody, vr.ContentLength = http.NoBody, nil, 0
		}
		err := openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
			Request: vr, PathParams: params, Route: route,
			Options: &openapi3filter.Options{
				MultiError:         true,
				ExcludeRequestBody: stream,
				// Authentication is enforced by the services (ADR-0015), not by the validator.
				AuthenticationFunc:      openapi3filter.NoopAuthenticationFunc,
				SchemaValidationOptions: []openapi3.SchemaValidationOption{dateTimeFormat},
			},
		})
		if err != nil {
			v.ew.Write(w, r, toClientError(err))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// dateTimeFormat checks a date-time as kin-openapi does and also that Go can read it: a leap second (23:59:60) is one that
// time.Time has no value for, and the generated decoder's error for it names no field.
var dateTimeFormat = func() openapi3.SchemaValidationOption {
	pattern := openapi3.NewRegexpFormatValidator(openapi3.FormatOfStringDateTime)
	return openapi3.WithStringFormatValidator("date-time", openapi3.NewCallbackValidator(func(s string) error {
		if err := pattern.Validate(s); err != nil {
			return err
		}
		_, err := time.Parse(time.RFC3339, s)
		return err
	}))
}()

// toClientError turns a validation error into a typed error that names fields and rules only. The kin-openapi error
// is dropped, not wrapped: its text quotes the submitted values, which must not reach even the debug log (ADR-0020).
// ValidationError's own message lists the fields and rules for the log.
func toClientError(err error) error {
	c := &collector{}
	c.collect(err, "", false, nil)
	if c.unsupported {
		return errs.ErrUnsupported
	}
	return &errs.ValidationError{Fields: c.fields}
}

type collector struct {
	fields      []errs.FieldError
	unsupported bool
}

// add notes a failure once; past errs.MaxFields it drops it, so a body of any size costs work that grows with it only.
func (c *collector) add(path, rule string) {
	if len(c.fields) >= errs.MaxFields {
		return
	}
	f := errs.FieldError{Path: path, Rule: rule}
	if !slices.Contains(c.fields, f) {
		c.fields = append(c.fields, f)
	}
}

// collect walks the error tree with direct type switches: errors.As would see through a RequestError into its
// wrapped MultiError and lose the parameter name. root is the schema of the body or parameter being reported, to
// tell declared names from input.
func (c *collector) collect(err error, base string, param bool, root *openapi3.Schema) {
	switch e := err.(type) { //nolint:errorlint // deliberate: errors.As would look through a RequestError
	case openapi3.MultiError:
		for _, x := range e {
			c.collect(x, base, param, root)
		}
	case *openapi3filter.RequestError:
		c.requestError(e)
	case *openapi3.SchemaError:
		c.schemaError(e, base, root)
	case *openapi3filter.ParseError:
		if param {
			c.add(base, "type") // not a value of the declared type
		} else {
			c.add(base, "parse") // malformed body
		}
	default:
		c.add(base, "invalid")
	}
}

func (c *collector) requestError(e *openapi3filter.RequestError) {
	base, param := "", e.Parameter != nil
	var root *openapi3.Schema
	switch {
	case param:
		base = e.Parameter.Name
		root = parameterSchema(e.Parameter)
	case e.RequestBody != nil:
		if mt := e.RequestBody.Content.Get("application/json"); mt != nil && mt.Schema != nil {
			root = mt.Schema.Value
		}
	}
	switch {
	case strings.HasPrefix(e.Reason, "header Content-Type has unexpected value"):
		c.unsupported = true
	case e.Err == nil:
		c.add(base, "invalid")
	case errors.Is(e.Err, openapi3filter.ErrInvalidRequired):
		c.add(base, "required")
	case errors.Is(e.Err, openapi3filter.ErrInvalidEmptyValue):
		c.add(base, "nonEmpty")
	default:
		c.collect(e.Err, base, param, root)
	}
}

// parameterSchema is a parameter's schema, given directly or through its single content entry.
func parameterSchema(p *openapi3.Parameter) *openapi3.Schema {
	if p.Schema != nil {
		return p.Schema.Value
	}
	for _, mt := range p.Content {
		if mt != nil && mt.Schema != nil {
			return mt.Schema.Value
		}
	}
	return nil
}

// schemaError reports the failing location and rule, for a body and a parameter alike. Missing required properties
// are named from the schema (never from the input); an unknown property is reported at its object, because its name
// is submitted input.
//
// kin-openapi reports a missing required property in one of two forms, depending on which of its validators the
// schema gets: once per property, its pointer at the property and its reason `property "name" is missing`, or once
// for the object, its pointer at the object. Either way each missing property is named once, at its own path.
//
// kin-openapi's JSON Schema validator puts several failures on one object into one error without a keyword (or with
// "properties"), its causes only in Origin: that error is reported through its causes. Its legacy validator calls
// an unknown property "properties": that is reported as the spec's keyword, "additionalProperties".
func (c *collector) schemaError(e *openapi3.SchemaError, base string, root *openapi3.Schema) {
	if e.SchemaField == "" || e.SchemaField == "properties" {
		if causes := schemaCauses(e); len(causes) > 0 {
			for _, x := range causes {
				c.collect(x, base, false, root)
			}
			return
		}
	}
	jp := e.JSONPointer()
	rule := schemaRule(e.SchemaField)
	if obj, ok := e.Value.(map[string]any); ok && rule == "required" && e.Schema != nil {
		if n := len(jp); n > 0 && missingRequired(e.Schema, obj, jp[n-1]) &&
			e.Reason == fmt.Sprintf("property %q is missing", jp[n-1]) {
			c.add(declaredPath(root, base, jp[:n-1])+"/"+jp[n-1], rule)
			return
		}
		at := declaredPath(root, base, jp)
		missing := false
		for _, name := range e.Schema.Required {
			if missingRequired(e.Schema, obj, name) {
				c.add(at+"/"+name, rule)
				missing = true
			}
		}
		if missing {
			return
		}
	}
	c.add(declaredPath(root, base, jp), rule)
}

// schemaKeywords are the JSON Schema (2020-12) keywords a 400 names as they are: the spec's rule list calls a rule
// "a JSON Schema keyword such as …", so each is a rule a client can know.
var schemaKeywords = map[string]bool{
	"type": true, "required": true, "additionalProperties": true, "enum": true, "const": true, "pattern": true,
	"format": true, "minLength": true, "maxLength": true, "minimum": true, "maximum": true, "exclusiveMinimum": true,
	"exclusiveMaximum": true, "multipleOf": true, "minItems": true, "maxItems": true, "uniqueItems": true,
	"minProperties": true, "maxProperties": true, "oneOf": true, "anyOf": true, "allOf": true, "not": true,
	"dependentRequired": true, "propertyNames": true, "contains": true, "minContains": true, "maxContains": true,
	"unevaluatedProperties": true, "unevaluatedItems": true,
}

// schemaRule is the rule a 400 names for a kin-openapi schema error's keyword: the keyword if it is one of
// schemaKeywords; for kin-openapi's legacy (OpenAPI 3.0) validator's names, the 3.1 keyword ("properties" is an
// unknown property, "nullable" a null the type forbids); anything else "invalid". So every rule is one the spec
// names, whatever a validator calls it.
func schemaRule(field string) string {
	switch {
	case schemaKeywords[field]:
		return field
	case field == "properties":
		return "additionalProperties"
	case field == "nullable":
		return "type"
	default:
		return "invalid"
	}
}

// schemaCauses are the errors e's Origin holds as a MultiError (wrapped or not); nil for none.
func schemaCauses(e *openapi3.SchemaError) openapi3.MultiError {
	for o := e.Origin; o != nil; o = errors.Unwrap(o) {
		if me, ok := o.(openapi3.MultiError); ok { //nolint:errorlint // the wrapped MultiError itself, not one inside it
			return me
		}
	}
	return nil
}

// missingRequired reports whether name is one of s's required properties and absent from obj.
func missingRequired(s *openapi3.Schema, obj map[string]any, name string) bool {
	if !slices.Contains(s.Required, name) {
		return false
	}
	_, present := obj[name]
	return !present
}

// declaredPath is base followed by the declared part of ptr (declaredPointer).
func declaredPath(root *openapi3.Schema, base string, ptr []string) string {
	if p := declaredPointer(root, ptr); len(p) > 0 {
		return base + "/" + strings.Join(p, "/")
	}
	return base
}

// declaredPointer keeps only what the schema declares: property names and array indexes. A map key (a name the
// client chose) becomes "*"; anything else ends the pointer there, so the error is reported at the enclosing object.
func declaredPointer(root *openapi3.Schema, ptr []string) []string {
	out := make([]string, 0, len(ptr))
	s := root
	for _, elem := range ptr {
		if s == nil {
			break
		}
		if p := property(s, elem); p != nil {
			out, s = append(out, elem), p
		} else if _, err := strconv.Atoi(elem); err == nil && s.Items != nil {
			out, s = append(out, elem), s.Items.Value
		} else if s.AdditionalProperties.Schema != nil {
			out, s = append(out, "*"), s.AdditionalProperties.Schema.Value
		} else {
			break
		}
	}
	return out
}

// property finds a declared property, also inside allOf/oneOf/anyOf.
func property(s *openapi3.Schema, name string) *openapi3.Schema {
	if p, ok := s.Properties[name]; ok && p != nil {
		return p.Value
	}
	for _, group := range []openapi3.SchemaRefs{s.AllOf, s.OneOf, s.AnyOf} {
		for _, r := range group {
			if r != nil && r.Value != nil {
				if p := property(r.Value, name); p != nil {
					return p
				}
			}
		}
	}
	return nil
}

// checkUTF8Params refuses a declared path or query parameter whose value, or a deepObject parameter's key, isn't
// UTF-8 once percent-decoded: a 400 naming the parameter (rule utf8), never the value. It runs before kin-openapi,
// whose pattern and enum checks would see replacement characters, while the generated binder hands the bytes on as
// they are. Undeclared query parameters, and name[…] keys of a parameter that isn't a deepObject, are left alone:
// nothing reads them.
func checkUTF8Params(r *http.Request, route *routers.Route, path map[string]string) error {
	c := &collector{}
	params := append(slices.Clone(route.PathItem.Parameters), route.Operation.Parameters...)
	query := r.URL.Query()
	for _, in := range []string{openapi3.ParameterInPath, openapi3.ParameterInQuery} {
		for _, ref := range params {
			if ref == nil || ref.Value == nil || ref.Value.In != in {
				continue
			}
			name := ref.Value.Name
			if in == openapi3.ParameterInPath {
				if v, ok := path[name]; ok && !utf8.ValidString(v) {
					c.add(name, "utf8")
				}
				continue
			}
			deep := ref.Value.Style == openapi3.SerializationDeepObject
			for key, vals := range query {
				if key != name && (!deep || !strings.HasPrefix(key, name+"[")) {
					continue
				}
				if !utf8.ValidString(key) || slices.ContainsFunc(vals, func(v string) bool { return !utf8.ValidString(v) }) {
					c.add(name, "utf8")
				}
			}
		}
	}
	if c.fields == nil {
		return nil
	}
	return &errs.ValidationError{Fields: c.fields}
}
