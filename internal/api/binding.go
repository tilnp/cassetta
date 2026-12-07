package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// bindingError turns an error of the generated server's parameter binding or body decoding into a 400 that names
// the declared parameter or field and the rule, like the validator's (M1 code-review finding). These are requests
// the validator accepted and the generated code can't bind, e.g. 6.0 for an integer. root is the operation's body
// schema (nil without one): only names it declares are reported. The error's text, for the debug log, says what
// failed and never quotes the input: the wrapped errors' texts do, so they are dropped.
func bindingError(err error, root *openapi3.Schema) error {
	field := func(path, rule, why string) error {
		return fmt.Errorf("%w (%s)", &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Rule: rule}}}, why)
	}
	var (
		invalid   *gen.InvalidParamFormatError
		unmarshal *gen.UnmarshalingParamError
		required  *gen.RequiredParamError
		header    *gen.RequiredHeaderError
		tooMany   *gen.TooManyValuesForParamError
		cookie    *gen.UnescapedCookieParamError
		typeErr   *json.UnmarshalTypeError
		syntax    *json.SyntaxError
	)
	switch {
	case errors.As(err, &invalid):
		return field(invalid.ParamName, "type", "parameter binding: not of the declared type")
	case errors.As(err, &unmarshal):
		return field(unmarshal.ParamName, "type", "parameter binding: not of the declared JSON type")
	case errors.As(err, &required):
		return field(required.ParamName, "required", "parameter binding: missing")
	case errors.As(err, &header):
		return field(header.ParamName, "required", "parameter binding: header missing")
	case errors.As(err, &tooMany):
		return field(tooMany.ParamName, "maxItems", "parameter binding: more than one value")
	case errors.As(err, &cookie):
		return field(cookie.ParamName, "type", "parameter binding: cookie not escaped")
	case errors.As(err, &typeErr):
		var ptr []string
		if typeErr.Field != "" {
			ptr = strings.Split(typeErr.Field, ".")
		}
		why := "body decoding: a value doesn't fit"
		if typeErr.Type != nil {
			why += " " + typeErr.Type.Kind().String()
		}
		return field(declaredPath(root, "", ptr), "type", why)
	case errors.As(err, &syntax), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return field("", "parse", "body decoding: malformed JSON")
	default:
		return field("", "invalid", fmt.Sprintf("binding: %T", errors.Unwrap(err)))
	}
}

// bodySchema is the JSON body schema of the operation r is routed to; nil without one.
func (v *Validator) bodySchema(r *http.Request) *openapi3.Schema {
	route, _, ok := v.FindRoute(r)
	if !ok || route.Operation.RequestBody == nil || route.Operation.RequestBody.Value == nil {
		return nil
	}
	mt := route.Operation.RequestBody.Value.Content.Get("application/json")
	if mt == nil || mt.Schema == nil {
		return nil
	}
	return mt.Schema.Value
}
