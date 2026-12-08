package password_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/unicode/rangetable"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// NIST SP 800-63B-4 §3.1.1.2: NFC, not a compatibility form. A ligature or a full-width letter stays as typed.
func TestNormalizeIsNFC(t *testing.T) {
	for in, want := range map[string]string{
		"c\u030c":              "\u010d", // c + combining caron → č
		"\u010d":               "\u010d",
		"e\u0301te\u0301":      "\u00e9t\u00e9",
		"\u212b":               "\u00c5", // Angstrom sign → Å (a canonical singleton)
		"\ufb01":               "\ufb01", // the fi ligature: NFKC would make "fi"
		"\uff21":               "\uff21", // a full-width A: NFKC would make "A"
		"\ue000 private use":   "\ue000 private use",
		"plain ASCII\t\x00~!":  "plain ASCII\t\x00~!",
		"":                     "",
		"\U0001F600 emoji ok!": "\U0001F600 emoji ok!",
	} {
		got, err := password.Normalize(in)
		if err != nil {
			t.Errorf("Normalize(%+q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("Normalize(%+q) = %+q, want %+q", in, got, want)
		}
	}
}

// UAX #15 §12.1 (the stabilized-strings process NIST names): a code point the Unicode version in use leaves
// unassigned could normalize differently under a later one, so it is refused, like invalid UTF-8. The error is fixed
// text and never quotes the password.
func TestNormalizeRefusesUnassignedCodePointsAndInvalidUTF8(t *testing.T) {
	for in, want := range map[string]error{
		"secret\u0378word":     password.ErrUnassigned, // unassigned in the Greek block
		"secret\ufffeword":     password.ErrUnassigned, // a noncharacter (General_Category Cn)
		"secret\U0010ffffword": password.ErrUnassigned,
		"secret\xffword":       password.ErrNotUTF8,
		"secret\xed\xa0\x80":   password.ErrNotUTF8, // an encoded surrogate
	} {
		got, err := password.Normalize(in)
		if !errors.Is(err, want) {
			t.Errorf("Normalize(%+q) = %+q, %v; want %v", in, got, err, want)
			continue
		}
		if got != "" || strings.Contains(err.Error(), "secret") {
			t.Errorf("Normalize(%+q) = %+q, %q: it returns or quotes the input", in, got, err)
		}
	}
}

// The owner's test (M4 question 21): a composed and a decomposed "č" are one password, whichever was hashed.
func TestComposedAndDecomposedPasswordsVerifyTheSame(t *testing.T) {
	composed := "klju\u010d za \u010dasovnik"
	decomposed := "kljuc\u030c za c\u030casovnik"
	for _, c := range []struct{ hashed, typed string }{{composed, decomposed}, {decomposed, composed}} {
		h := mustHash(t, c.hashed, cheap)
		if !h.Verify(c.typed) {
			t.Errorf("a hash of %+q refuses %+q", c.hashed, c.typed)
		}
		if !h.Verify(c.hashed) {
			t.Errorf("a hash of %+q refuses itself", c.hashed)
		}
		if h.Verify("kljuc za casovnik") {
			t.Errorf("a hash of %+q accepts the password without carons", c.hashed)
		}
	}
}

// rawHash is a PHC string another tool would make from pw's bytes as they are, without normalizing.
func rawHash(t *testing.T, pw string) password.Hash {
	t.Helper()
	salt := []byte("0123456789abcdef")
	const keyLen = 32
	key := argon2.IDKey([]byte(pw), salt, cheap.Passes, cheap.MemoryKiB, cheap.Lanes, keyLen)
	enc := base64.RawStdEncoding
	h, err := password.Parse(fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		cheap.MemoryKiB, cheap.Passes, cheap.Lanes, enc.EncodeToString(salt), enc.EncodeToString(key)))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestUnassignedCodePointHashesToAnErrorAndVerifiesNothing(t *testing.T) {
	if _, err := password.NewWithParams("secret\u0378word", cheap); !errors.Is(err, password.ErrUnassigned) {
		t.Errorf("NewWithParams with an unassigned code point: %v, want ErrUnassigned", err)
	}
	if _, err := password.New("secret\xffword"); !errors.Is(err, password.ErrNotUTF8) {
		t.Errorf("New with invalid UTF-8: %v, want ErrNotUTF8", err)
	}
	// Even a hash of exactly those bytes, made by another tool, verifies nothing.
	for _, pw := range []string{"secret\u0378word", "secret\xffword", "secret\ufffeword"} {
		if rawHash(t, pw).Verify(pw) {
			t.Errorf("a raw hash of %+q verifies it", pw)
		}
	}
}

// A hash another tool made from an NFC password verifies whichever way it is typed; ASCII is always NFC.
func TestRawHashOfTheNFCFormVerifies(t *testing.T) {
	for _, pw := range []string{"correct horse battery staple", "klju\u010d"} {
		h := rawHash(t, pw)
		if !h.Verify(pw) {
			t.Errorf("a raw hash of %+q refuses it", pw)
		}
	}
	if !rawHash(t, "klju\u010d").Verify("kljuc\u030c") {
		t.Error("a raw hash of the composed form refuses the decomposed one")
	}
}

// Normalize's length rule: NIST counts each code point of the normalized password as one character.
func TestCharsCountsCodePointsOfTheNormalizedForm(t *testing.T) {
	for in, want := range map[string]int{
		"":                 0,
		"abc":              3,
		"c\u030c":          1, // one character once composed
		"\u010d":           1,
		"\U0001F600":       1,
		"e\u0301e\u0301xy": 4,
	} {
		n, err := password.Chars(in)
		if err != nil || n != want {
			t.Errorf("Chars(%+q) = %d, %v; want %d", in, n, err, want)
		}
	}
	if _, err := password.Chars("x\u0378"); !errors.Is(err, password.ErrUnassigned) {
		t.Errorf("Chars with an unassigned code point: %v", err)
	}
}

// The length rules of ADR-0015: NIST's minimum for a single-factor password, and the login request's maximum.
func TestLengthLimits(t *testing.T) {
	if password.MinChars != 15 || password.MaxChars != 1024 {
		t.Fatalf("MinChars, MaxChars = %d, %d; want 15, 1024", password.MinChars, password.MaxChars)
	}
}

// MaxBytes holds every spelling of a password of MaxChars characters, so a caller may refuse a longer input unread.
// A spelling canonically equivalent to one normalized character has at most as many code points as that character's
// full canonical decomposition (each code point decomposes to at least one), and each takes at most 4 bytes.
func TestMaxBytesHoldsEverySpellingOfMaxChars(t *testing.T) {
	perChar := password.MaxBytes / password.MaxChars
	assigned := rangetable.Assigned(norm.Version)
	longest := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.Is(assigned, r) {
			continue
		}
		longest = max(longest, utf8.RuneCountInString(norm.NFD.String(string(r))))
	}
	if longest*utf8.UTFMax > perChar {
		t.Fatalf("a character decomposes to %d code points: up to %d bytes, MaxBytes allows %d per character",
			longest, longest*utf8.UTFMax, perChar)
	}
	if longest < 4 {
		t.Fatalf("the longest decomposition is %d code points: the scan saw too little (U+1F82 has 4)", longest)
	}
}

// x/text's NFC follows UAX #15's Stream-Safe Text Format: after 30 non-starters in a row it inserts U+034F, which is
// not in the input, and no reordering crosses it, so canonically equivalent spellings could normalize apart. Normalize
// refuses such a password: every password it accepts is in true NFC, and every spelling of it hashes alike.
func TestNormalizeRefusesARunTheStreamSafeFormatWouldSplit(t *testing.T) {
	for _, pw := range []string{
		"a" + strings.Repeat("\u0301", 30) + "\u0323",
		"a\u0323" + strings.Repeat("\u0301", 30), // the same password, another order
		"a" + strings.Repeat("\u0301", 31),
		"a" + strings.Repeat("\u0301", 15) + "\uff9e" + strings.Repeat("\u0301", 15), // U+FF9E counts by NFKD
	} {
		if got, err := password.Normalize(pw); !errors.Is(err, password.ErrLongMarkRun) {
			t.Errorf("Normalize(%+q) = %+q, %v; want ErrLongMarkRun", pw, got, err)
		}
		if _, err := password.Chars(pw); !errors.Is(err, password.ErrLongMarkRun) {
			t.Errorf("Chars(%+q): %v, want ErrLongMarkRun", pw, err)
		}
	}
	// Up to the limit, the spellings normalize alike and nothing is inserted; a U+034F typed is kept.
	a, errA := password.Normalize("a" + strings.Repeat("\u0301", 29) + "\u0323")
	b, errB := password.Normalize("a\u0323" + strings.Repeat("\u0301", 29))
	if errA != nil || errB != nil || a != b || strings.Contains(a, "\u034f") {
		t.Fatalf("30 marks: %+q, %v and %+q, %v; want one NFC form without U+034F", a, errA, b, errB)
	}
	if got, err := password.Normalize("x\u034fy\u034f"); err != nil || got != "x\u034fy\u034f" {
		t.Fatalf("a typed U+034F: %+q, %v", got, err)
	}
}
