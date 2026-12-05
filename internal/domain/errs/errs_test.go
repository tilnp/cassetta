package errs_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

func TestValidationErrorMessageListsFieldsAndRules(t *testing.T) {
	e := &errs.ValidationError{Fields: []errs.FieldError{{Path: "/name", Rule: "maxLength"}, {Path: "limit", Rule: "maximum"}}}
	if got := e.Error(); got != "validation failed: /name maxLength, limit maximum" {
		t.Fatalf("Error() = %q", got)
	}
	if got := (&errs.ValidationError{}).Error(); got != "validation failed" {
		t.Fatalf("Error() = %q", got)
	}
}
