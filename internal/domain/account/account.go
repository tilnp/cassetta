// Package account holds the rules for ListenBrainz accounts (ADR-0016).
package account

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxUsernameChars is the longest ListenBrainz username accepted, in characters.
const MaxUsernameChars = 64

// UsernameRule names the rule a ListenBrainz username breaks, as a validation rule for the API, or "" when it is
// valid: "minLength" (empty), "maxLength" (over MaxUsernameChars), "pattern" (invalid UTF-8, white space at either
// end, or a character that is not graphic: control, format, private-use, separator other than a space, unassigned).
// The name is stored as submitted, never normalized.
func UsernameRule(s string) string {
	switch {
	case s == "":
		return "minLength"
	case !utf8.ValidString(s):
		return "pattern"
	case utf8.RuneCountInString(s) > MaxUsernameChars:
		return "maxLength"
	}
	first, _ := utf8.DecodeRuneInString(s)
	last, _ := utf8.DecodeLastRuneInString(s)
	if unicode.IsSpace(first) || unicode.IsSpace(last) {
		return "pattern"
	}
	for _, r := range s {
		if !unicode.IsGraphic(r) {
			return "pattern"
		}
	}
	return ""
}

// SameUser reports whether two ListenBrainz usernames name the same user: ListenBrainz looks usernames up without
// case. An import compares its export's username with the account's (ADR-0016). It derives no key.
func SameUser(a, b string) bool { return strings.EqualFold(a, b) }
