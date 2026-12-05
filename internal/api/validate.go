package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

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
	return route, pathParams(route.Path, r.URL.EscapedPath()), true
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
		r.Pattern = route.Method + " " + route.Path // the generated route's pattern, also when validation rejects
		err := openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
			Request: r, PathParams: params, Route: route,
			Options: &openapi3filter.Options{
				MultiError: true,
				// Authentication is enforced by the services (ADR-0015), not by the validator.
				AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			},
		})
		if err != nil {
			v.ew.Write(w, r, toClientError(err))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// toClientError turns a validation error into a typed error that names fields and rules only. The kin-openapi error
// is dropped, not wrapped: its text quotes the submitted values, which must not reach even the debug log (ADR-0020).
// ValidationError's own message lists the fields and rules for the log.
func toClientError(err error) error {
	c := &collector{}
	c.collect(err, "", false)
	if c.unsupported {
		return errs.ErrUnsupported
	}
	return &errs.ValidationError{Fields: c.fields}
}

type collector struct {
	fields      []errs.FieldError
	unsupported bool
	body        *openapi3.Schema // the operation's JSON body schema, to tell declared names from input
}

func (c *collector) add(path, rule string) {
	c.fields = append(c.fields, errs.FieldError{Path: path, Rule: rule})
}

// collect walks the error tree with direct type switches: errors.As would see through a RequestError into its
// wrapped MultiError and lose the parameter name.
func (c *collector) collect(err error, base string, param bool) {
	switch e := err.(type) { //nolint:errorlint // deliberate: errors.As would look through a RequestError
	case openapi3.MultiError:
		for _, x := range e {
			c.collect(x, base, param)
		}
	case *openapi3filter.RequestError:
		c.requestError(e)
	case *openapi3.SchemaError:
		c.schemaError(e, base)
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
	if param {
		base = e.Parameter.Name
	}
	if e.RequestBody != nil {
		if mt := e.RequestBody.Content.Get("application/json"); mt != nil && mt.Schema != nil {
			c.body = mt.Schema.Value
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
		c.collect(e.Err, base, param)
	}
}

// schemaError reports the failing location and rule. Missing required properties are named from the schema (never
// from the input); an unknown property is reported at its object, because its name is submitted input.
func (c *collector) schemaError(e *openapi3.SchemaError, base string) {
	path := base
	ptr := e.JSONPointer()
	if base == "" {
		ptr = declaredPointer(c.body, ptr)
	}
	if len(ptr) > 0 {
		path = base + "/" + strings.Join(ptr, "/")
	}
	rule := e.SchemaField
	if rule == "" {
		rule = "invalid"
	}
	if obj, ok := e.Value.(map[string]any); ok && rule == "required" && e.Schema != nil {
		missing := false
		for _, name := range e.Schema.Required {
			if _, ok := obj[name]; !ok {
				c.add(path+"/"+name, rule)
				missing = true
			}
		}
		if missing {
			return
		}
	}
	c.add(path, rule)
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
