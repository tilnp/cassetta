// Package setupcode is the one-time code of the first-run setup (ADR-0015): whoever reads it in the log of a new
// installation may set the admin's password.
package setupcode

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"fmt"
	"log/slog"
	"strings"
)

const (
	randomBytes = 15 // 120 bits
	length      = 24 // characters: 5 bits each
	groupLen    = 4  // written in groups of so many characters
)

// alphabet leaves out I, L, O and U, which are easily misread (Crockford's base 32).
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var encoding = base32.NewEncoding(alphabet).WithPadding(base32.NoPadding)

// Code is a setup code. Its zero value matches nothing. It never formats or logs itself (ADR-0020): Reveal returns it, for
// the one log line.
type Code struct {
	chars string // length characters of the alphabet, "" for the zero Code
}

// New makes a code of 120 random bits.
func New() Code {
	raw := make([]byte, randomBytes)
	_, _ = rand.Read(raw) // crypto/rand.Read never returns an error
	return Code{chars: encoding.EncodeToString(raw)}
}

// Reveal is the code as it is shown: XXXX-XXXX-XXXX-XXXX-XXXX-XXXX.
func (c Code) Reveal() string {
	var b strings.Builder
	for i := 0; i < len(c.chars); i += groupLen {
		if i > 0 {
			b.WriteByte('-')
		}
		b.WriteString(c.chars[i : i+groupLen])
	}
	return b.String()
}

// Matches reports whether input is the code. Case, white space and dashes don't matter, and an O counts as 0, an I and an L as 1: no
// code has these letters. How long it takes tells nothing about the code.
func (c Code) Matches(input string) bool {
	if len(c.chars) != length {
		return false
	}
	got := make([]byte, 0, length)
	for i := range len(input) {
		b := input[i]
		switch {
		case b == ' ' || b == '-' || b == '\t' || b == '\n' || b == '\r':
			continue
		case b >= 'a' && b <= 'z':
			b -= 'a' - 'A'
		}
		switch b {
		case 'O':
			b = '0'
		case 'I', 'L':
			b = '1'
		}
		if len(got) == length {
			return false // too long
		}
		got = append(got, b)
	}
	return subtle.ConstantTimeCompare(got, []byte(c.chars)) == 1
}

// redacted is what a Code shows when formatted or logged.
const redacted = "setup code (redacted)"

// String hides the code: it is not for logs (ADR-0020).
func (c Code) String() string { return redacted }

// GoString hides the code from %#v.
func (c Code) GoString() string { return redacted }

// Format hides the code from every verb, %+v and %q included.
func (c Code) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// LogValue hides the code from slog.
func (c Code) LogValue() slog.Value { return slog.StringValue(redacted) }
