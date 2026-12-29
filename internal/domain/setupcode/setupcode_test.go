package setupcode_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/setupcode"
)

// 24 characters of 5 bits are 120 bits (ADR-0015), in six groups of four, without the letters I, L, O and U.
func TestCodeIsSixGroupsOfFour(t *testing.T) {
	want := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){5}$`)
	for range 200 {
		if got := setupcode.New().Reveal(); !want.MatchString(got) {
			t.Fatalf("the code %q isn't six groups of four characters of the alphabet", got)
		}
	}
}

// Every character of the alphabet appears, at every place: no bits are lost or fixed.
func TestCodeUsesTheWholeAlphabetEverywhere(t *testing.T) {
	seen := make([]map[byte]bool, 24)
	for i := range seen {
		seen[i] = map[byte]bool{}
	}
	codes := map[string]bool{}
	const n = 2000 // a character is missing at one place with a chance of 24 * 32 * (31/32)^2000, about 2e-25
	for range n {
		chars := strings.ReplaceAll(setupcode.New().Reveal(), "-", "")
		codes[chars] = true
		for i := range chars {
			seen[i][chars[i]] = true
		}
	}
	for i, s := range seen {
		if len(s) != 32 {
			t.Errorf("place %d: %d different characters, want 32", i, len(s))
		}
	}
	if len(codes) != n {
		t.Errorf("%d different codes of %d", len(codes), n)
	}
}

func TestMatchesTheSpellingsOfTheCode(t *testing.T) {
	c := setupcode.New()
	shown := c.Reveal()
	plain := strings.ReplaceAll(shown, "-", "")
	small := []byte(shown)
	for i, b := range small {
		if b >= 'A' && b <= 'Z' {
			small[i] = b + 'a' - 'A'
		}
	}
	for name, input := range map[string]string{
		"as shown":            shown,
		"without dashes":      plain,
		"in small letters":    string(small),
		"spaces for dashes":   strings.ReplaceAll(shown, "-", " "),
		"spaces around it":    "  " + shown + " \t",
		"a pasted line break": shown + "\r\n",
		"a dash after each":   strings.Join(strings.Split(plain, ""), "-"),
	} {
		if !c.Matches(input) {
			t.Errorf("%s: refused", name)
		}
	}
}

// Crockford's base 32: whoever types the code can take a 0 for an O, and a 1 for an I or an L. No code has these letters, so reading
// them as the digits accepts no other code. A U, which it leaves out too, stands for nothing.
func TestMatchesTheLettersThatLookLikeDigits(t *testing.T) {
	shown := func(digit string) (setupcode.Code, string) {
		for {
			if c := setupcode.New(); strings.Contains(c.Reveal(), digit) {
				return c, c.Reveal()
			}
		}
	}
	for letter, digit := range map[string]string{"O": "0", "o": "0", "I": "1", "i": "1", "L": "1", "l": "1"} {
		c, code := shown(digit)
		if !c.Matches(strings.ReplaceAll(code, digit, letter)) {
			t.Errorf("%s for %s: refused", letter, digit)
		}
		other := map[string]string{"0": "1", "1": "0"}[digit]
		if c, code := shown(other); c.Matches(strings.ReplaceAll(code, other, letter)) {
			t.Errorf("%s for %s: accepted", letter, other)
		}
	}
	for _, letter := range []string{"U", "u"} {
		for _, char := range []string{"0", "1", "V"} {
			if c, code := shown(char); c.Matches(strings.ReplaceAll(code, char, letter)) {
				t.Errorf("%s for %s: accepted", letter, char)
			}
		}
	}
}

func TestMatchesNothingElse(t *testing.T) {
	c := setupcode.New()
	shown := c.Reveal()
	other := "0"
	if shown[0] == '0' {
		other = "1"
	}
	for name, input := range map[string]string{
		"empty":                  "",
		"only separators":        " - - ",
		"another code":           setupcode.New().Reveal(),
		"one character changed":  other + shown[1:],
		"one character less":     shown[:len(shown)-1],
		"one character more":     shown + "0",
		"twice":                  shown + shown,
		"a full-width character": "\uff10" + shown[1:],
		"a no-break space":       shown + "\u00a0",
		"a zero byte":            shown + "\x00",
		"huge":                   strings.Repeat("0", 1<<20),
		"what it shows in a log": c.String(),
	} {
		if c.Matches(input) {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The zero Code is no code: an empty input must not match it.
func TestZeroCodeMatchesNothing(t *testing.T) {
	var zero setupcode.Code
	for _, input := range []string{"", " ", "-", strings.Repeat("0", 24)} {
		if zero.Matches(input) {
			t.Errorf("the zero code accepts %q", input)
		}
	}
}

// ADR-0020: only the one log line that asks for it with Reveal shows the code.
func TestCodeNeverPrintsItself(t *testing.T) {
	c := setupcode.New()
	var logged strings.Builder
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("setup", "code", c, "in", struct{ C setupcode.Code }{c})
	encoded, err := json.Marshal(struct{ C setupcode.Code }{c})
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.ReplaceAll(c.Reveal(), "-", "")
	for _, out := range []string{
		fmt.Sprint(c), fmt.Sprintf("%v %+v %#v %s %q %x %d", c, c, c, c, c, c, c), fmt.Sprintf("%+v", struct{ C setupcode.Code }{c}),
		logged.String(), string(encoded),
	} {
		if strings.Contains(strings.ReplaceAll(out, "-", ""), plain) {
			t.Errorf("%q shows the code", out)
		}
	}
}
