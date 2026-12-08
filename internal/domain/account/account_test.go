package account_test

import (
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/account"
)

func TestUsernameRule(t *testing.T) {
	cases := []struct {
		name, in, rule string
	}{
		{"plain", "rob", ""},
		{"inner space, dash, dot, digits", "DJ Shadow-2.0", ""},
		{"non-ASCII", "Ljubljan\u010dan", ""},
		{"64 characters", strings.Repeat("\u017e", 64), ""},
		{"empty", "", "minLength"},
		{"65 characters", strings.Repeat("\u017e", 65), "maxLength"},
		{"leading space", " rob", "pattern"},
		{"trailing space", "rob ", "pattern"},
		{"trailing no-break space", "rob\u00a0", "pattern"},
		{"only a space", " ", "pattern"},
		{"tab inside", "ro\tb", "pattern"},
		{"newline", "rob\n", "pattern"},
		{"NUL", "ro\x00b", "pattern"},
		{"DEL", "ro\x7fb", "pattern"},
		{"zero-width space (format)", "ro\u200bb", "pattern"},
		{"right-to-left override (format)", "ro\u202eb", "pattern"},
		{"BOM (format)", "\ufeffrob", "pattern"},
		{"line separator", "ro\u2028b", "pattern"},
		{"private use", "ro\ue000b", "pattern"},
		{"unassigned", "ro\U000e0080b", "pattern"},
		{"invalid UTF-8", "ro\xffb", "pattern"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := account.UsernameRule(tc.in); got != tc.rule {
				t.Fatalf("UsernameRule(%q) = %q, want %q", tc.in, got, tc.rule)
			}
		})
	}
}

// An export's username names the account it came from; ListenBrainz usernames compare without case.
func TestSameUser(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"rob", "rob", true},
		{"rob", "Rob", true},
		{"ROB", "rob", true},
		{"rob", "robert", false},
		{"rob", " rob", false},
		{"rob", "", false},
		{"Ünal", "ünal", true},
	} {
		if got := account.SameUser(tc.a, tc.b); got != tc.want {
			t.Errorf("SameUser(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}
