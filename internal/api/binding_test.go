package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

const secret = "s3cr3t-value"

// bodySchema is a body with a declared integer, a nested object, an array and a map.
var bodySchema = func() *openapi3.Schema {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.1.0
info: {title: t, version: "0"}
paths: {}
components:
  schemas:
    Body:
      type: object
      properties:
        n: {type: integer}
        inner: {type: object, properties: {m: {type: integer}}}
        list: {type: array, items: {type: integer}}
        labels: {type: object, additionalProperties: {type: integer}}
`))
	if err != nil {
		panic(err)
	}
	return doc.Components.Schemas["Body"].Value
}()

// A binding or decoding error is a 400 naming the declared parameter or field and the rule; its text (for the
// debug log) says why, and neither holds the submitted value.
func TestBindingErrors(t *testing.T) {
	decodeErr := func(body string) error {
		var v struct {
			N      int             `json:"n"`
			Inner  struct{ M int } `json:"inner"`
			List   []int           `json:"list"`
			Labels map[string]int  `json:"labels"`
		}
		err := json.Unmarshal([]byte(body), &v)
		if err == nil {
			t.Fatalf("%s decoded", body)
		}
		return fmt.Errorf("can't decode JSON body: %w", err)
	}
	cases := []struct {
		name string
		err  error
		want errs.FieldError
	}{
		{"integral float", decodeErr(`{"n": 6.0}`), errs.FieldError{Path: "/n", Rule: "type"}},
		{"string for int", decodeErr(`{"n": "` + secret + `"}`), errs.FieldError{Path: "/n", Rule: "type"}},
		{"nested", decodeErr(`{"inner": {"m": 1.5}}`), errs.FieldError{Path: "/inner/m", Rule: "type"}},
		{"array item", decodeErr(`{"list": [1, 2.5]}`), errs.FieldError{Path: "/list/1", Rule: "type"}},
		{"map value", decodeErr(`{"labels": {"` + secret + `": 2.5}}`), errs.FieldError{Path: "/labels/*", Rule: "type"}},
		{"map key with a dot", decodeErr(`{"labels": {"a.` + secret + `": 2.5}}`), errs.FieldError{Path: "/labels/*", Rule: "type"}},
		{"syntax", decodeErr(`{"n": ` + secret), errs.FieldError{Path: "", Rule: "parse"}},
		{
			"invalid param", &gen.InvalidParamFormatError{ParamName: "limit", Err: errors.New(secret)},
			errs.FieldError{Path: "limit", Rule: "type"},
		},
		{
			"unmarshaling param", &gen.UnmarshalingParamError{ParamName: "where", Err: errors.New(secret)},
			errs.FieldError{Path: "where", Rule: "type"},
		},
		{"required param", &gen.RequiredParamError{ParamName: "q"}, errs.FieldError{Path: "q", Rule: "required"}},
		{
			"required header", &gen.RequiredHeaderError{ParamName: "X-H", Err: errors.New(secret)},
			errs.FieldError{Path: "X-H", Rule: "required"},
		},
		{
			"too many values", &gen.TooManyValuesForParamError{ParamName: "id", Count: 2},
			errs.FieldError{Path: "id", Rule: "maxItems"},
		},
		{
			"cookie", &gen.UnescapedCookieParamError{ParamName: "c", Err: errors.New(secret)},
			errs.FieldError{Path: "c", Rule: "type"},
		},
		{"anything else", errors.New(secret), errs.FieldError{Path: "", Rule: "invalid"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := bindingError(tc.err, bodySchema)
			var ve *errs.ValidationError
			if !errors.As(got, &ve) || !reflect.DeepEqual(ve.Fields, []errs.FieldError{tc.want}) {
				t.Fatalf("bindingError = %v, want %+v", got, tc.want)
			}
			if strings.Contains(got.Error(), secret) || strings.Contains(got.Error(), "6.0") ||
				strings.Contains(got.Error(), "2.5") || strings.Contains(got.Error(), "1.5") {
				t.Fatalf("the error text holds the value: %s", got)
			}
		})
	}
}
