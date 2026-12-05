package credits_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
)

func checkSplit(t *testing.T, r credits.Rules, cases map[string][]string) {
	t.Helper()
	for in, want := range cases {
		if got := r.Split(in); !slices.Equal(got, want) {
			t.Errorf("Split(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitSeparators(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"A":                    {"A"},
		"A, B":                 {"A", "B"},
		"A • B":                {"A", "B"},
		"A•B":                  {"A", "B"},
		"A feat. B":            {"A", "B"},
		"A FEAT. B":            {"A", "B"},
		"A ft. B":              {"A", "B"},
		"A Ft. B":              {"A", "B"},
		"A featuring B":        {"A", "B"},
		"A Featuring B, C • D": {"A", "B", "C", "D"},
		"A, , B":               {"A", "B"},
		"A, A":                 {"A"},
		"A, a":                 {"A"},
		"  A  ,  B ":           {"A", "B"},
		"Björk, Björk":        {"Björk"},
		// Not separators.
		"Simon & Garfunkel": {"Simon & Garfunkel"},
		"A,B":               {"A,B"},
		"A feat B":          {"A feat B"},
		"A x B":             {"A x B"},
		// A string that splits to nothing stays one artist.
		", ":  {","},
		"•":   {"•"},
		" • ": {"•"},
	})
}

func TestSplitCustomSeparators(t *testing.T) {
	r := credits.Rules{Separators: []string{" & "}}
	checkSplit(t, r, map[string][]string{"A & B, C": {"A", "B, C"}})
	// The longest separator at a position wins.
	r = credits.Rules{Separators: []string{" f", " feat. "}}
	checkSplit(t, r, map[string][]string{"A feat. B": {"A", "B"}})
}
