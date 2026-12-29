package password

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/unicode/rangetable"
)

// Length rules of a password, in characters of its normalized form (code points, as NIST SP 800-63B-4 counts them;
// ADR-0015): NIST's minimum for a single-factor password, which Check enforces for a new one, and the longest one checked.
const (
	MinChars = 15
	MaxChars = 1024
	// MaxBytes bounds a password's UTF-8 as typed: every spelling of a password of MaxChars characters fits, since a
	// character's canonical decomposition has at most 4 code points (a test checks every one) of at most 4 bytes, and
	// an equivalent spelling has no more code points than that. A longer input can be refused unread.
	MaxBytes = 16 * MaxChars
)

// UnicodeVersion is the Unicode version of the normalization tables, which decides which characters are assigned.
const UnicodeVersion = norm.Version

// The errors of Normalize. Their text is fixed: it never quotes the password.
var (
	ErrNotUTF8    = errors.New("password: not valid UTF-8")
	ErrUnassigned = errors.New("password: a character is not assigned in Unicode " + UnicodeVersion)
	// ErrLongMarkRun: more than 30 combining marks in a row, which x/text's NFC would split with an inserted U+034F.
	ErrLongMarkRun = errors.New("password: more than 30 combining marks in a row")
)

// assigned is every code point Unicode norm.Version assigns (General_Category other than Cn), the version of the
// normalization tables in use.
var assigned = assignedTable()

func assignedTable() *unicode.RangeTable {
	t := rangetable.Assigned(norm.Version)
	if t == nil {
		panic("password: golang.org/x/text has no assigned-code-point table for its own Unicode version")
	}
	return t
}

// Normalize returns password in Normalization Form C, as NIST SP 800-63B-4 §3.1.1.2 asks of a verifier that accepts
// Unicode (ADR-0015): composed and decomposed spellings of one character, such as U+010D and "c" + U+030C, hash
// alike. It follows UAX #15's normalization process for stabilized strings, which NIST names: a code point Unicode
// norm.Version leaves unassigned (noncharacters included) is ErrUnassigned, since a later Unicode version could
// normalize it differently and lock the password out. Invalid UTF-8 is ErrNotUTF8. More than 30 combining marks in a
// row is ErrLongMarkRun: x/text's NFC would insert a U+034F there, so the result would not be NFC. Compatibility forms
// (NFKC) are not applied: a ligature or a full-width letter stays as typed.
func Normalize(password string) (string, error) {
	ascii := true
	for i := 0; i < len(password); i++ {
		if password[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return password, nil // every ASCII code point is assigned and already NFC
	}
	if !utf8.ValidString(password) {
		return "", ErrNotUTF8
	}
	for _, r := range password {
		if !unicode.Is(assigned, r) {
			return "", ErrUnassigned
		}
	}
	nfc := norm.NFC.String(password)
	// x/text follows the Stream-Safe Text Format: after 30 non-starters in a row it inserts U+034F, which no
	// reordering crosses, so canonically equivalent spellings would normalize apart. Canonical NFC never adds or drops
	// a U+034F, so one more than typed means it was inserted.
	if strings.Count(nfc, graphemeJoiner) != strings.Count(password, graphemeJoiner) {
		return "", ErrLongMarkRun
	}
	return nfc, nil
}

// graphemeJoiner is U+034F COMBINING GRAPHEME JOINER, what the Stream-Safe Text Format inserts.
const graphemeJoiner = "\u034f"

// Chars is the length of password as NIST counts it: the code points of its normalized form.
func Chars(password string) (int, error) {
	n, err := Normalize(password)
	if err != nil {
		return 0, err
	}
	return utf8.RuneCountInString(n), nil
}
