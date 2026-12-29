package password

import (
	"errors"
	"fmt"
)

// RuleError says which rule for a new password one breaks (ADR-0015). Its text is fixed: it never quotes the password.
type RuleError struct {
	// Rule is the validation rule for the API: "minLength", "maxLength", or "pattern" for one that can't be normalized.
	Rule string

	text string
}

func (e *RuleError) Error() string { return "the password " + e.text }

// ErrTooLong is the error of a password longer than MaxChars, also of one refused unread (MaxBytes).
var ErrTooLong = &RuleError{Rule: "maxLength", text: fmt.Sprintf("is longer than %d characters", MaxChars)}

// Check applies the rules for a new password: MinChars to MaxChars characters of the normalized form, which is what New
// hashes. The error is a *RuleError.
func Check(password string) error {
	if len(password) > MaxBytes {
		return ErrTooLong
	}
	n, err := Chars(password)
	switch {
	case errors.Is(err, ErrNotUTF8):
		return &RuleError{Rule: "pattern", text: "is not valid UTF-8"}
	case errors.Is(err, ErrUnassigned):
		return &RuleError{Rule: "pattern", text: "has a character Unicode " + UnicodeVersion + " does not assign"}
	case errors.Is(err, ErrLongMarkRun):
		return &RuleError{Rule: "pattern", text: "has more than 30 combining marks in a row"}
	case err != nil:
		return &RuleError{Rule: "pattern", text: "can't be normalized"}
	case n == 0:
		return &RuleError{Rule: "minLength", text: "is empty"}
	case n < MinChars:
		return &RuleError{Rule: "minLength", text: fmt.Sprintf("is shorter than %d characters", MinChars)}
	case n > MaxChars:
		return ErrTooLong
	}
	return nil
}
