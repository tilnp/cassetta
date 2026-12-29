package password_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// The rules for a new password (ADR-0015), by the names the API's 400 uses. The characters are those of the NFC form.
func TestCheckNamesTheRule(t *testing.T) {
	const secret = "secretpw"
	for name, c := range map[string]struct{ pw, rule string }{
		"15 characters":                  {strings.Repeat("\u017e", 15), ""},
		"1,024 characters":               {strings.Repeat("\U0001f3b5", 1024), ""},
		"15 typed decomposed":            {strings.Repeat("c\u030c", 15), ""},
		"1,024 typed as jamo":            {strings.Repeat("\u1100\u1161\u11a8", 1024), ""},
		"spaces count":                   {"  fifteen chars ", ""},
		"empty":                          {"", "minLength"},
		"14 characters":                  {secret + "123456", "minLength"},
		"14 typed decomposed":            {secret + strings.Repeat("c\u030c", 6), "minLength"},
		"1,025 characters":               {secret + strings.Repeat("x", 1017), "maxLength"},
		"2,000 characters once in NFC":   {secret + strings.Repeat("\u0958", 1000), "maxLength"},
		"over MaxBytes":                  {secret + strings.Repeat("x", password.MaxBytes), "maxLength"},
		"over MaxBytes and not UTF-8":    {strings.Repeat("\xff", password.MaxBytes+1), "maxLength"},
		"not UTF-8":                      {secret + "\xff\xfe long enough", "pattern"},
		"an unassigned character":        {secret + "\u0378 long enough", "pattern"},
		"more than 30 marks in a row":    {secret + " long enough a" + strings.Repeat("\u0301", 31), "pattern"},
		"unassigned in one that's short": {"\u0378", "pattern"},
	} {
		t.Run(name, func(t *testing.T) {
			err := password.Check(c.pw)
			if c.rule == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if _, err := password.NewWithParams(c.pw, cheap); err != nil {
					t.Fatalf("Check accepts what New refuses: %v", err)
				}
				return
			}
			var broken *password.RuleError
			if !errors.As(err, &broken) || broken.Rule != c.rule {
				t.Fatalf("err = %v, want the rule %s", err, c.rule)
			}
			if strings.Contains(err.Error(), secret) || !strings.HasPrefix(err.Error(), "the password ") {
				t.Fatalf("message %q", err)
			}
		})
	}
}
