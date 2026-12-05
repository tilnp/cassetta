package credits_test

import (
	"slices"
	"strings"
	"testing"
	"time"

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

func TestSplitNeverSplit(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Tyler, The Creator":                     {"Tyler, The Creator"},
		"Tyler, The Creator, Frank Ocean":        {"Tyler, The Creator", "Frank Ocean"},
		"Frank Ocean, Tyler, The Creator":        {"Frank Ocean", "Tyler, The Creator"},
		"Frank Ocean feat. tyler, the creator":   {"Frank Ocean", "tyler, the creator"},
		"TYLER,   THE CREATOR":                   {"TYLER,   THE CREATOR"},
		"Tyler, The Creatorz":                    {"Tyler", "The Creatorz"},
		"Earth, Wind & Fire, Tyler, The Creator": {"Earth, Wind & Fire", "Tyler, The Creator"},
		"Tyler, The Creator, Tyler, The Creator": {"Tyler, The Creator"},
	})
	r := credits.Rules{Separators: []string{", "}, NeverSplit: []string{"A, B", "A, B, C"}}
	// The longest never-split entry wins.
	checkSplit(t, r, map[string][]string{"A, B, C, D": {"A, B, C", "D"}, "A, B, D": {"A, B", "D"}})
}

// TestSplitBoundedWork: a huge artist string (an import line may hold 1 MiB) splits in roughly linear time; the
// never-split scan must not try every later part for every part.
func TestSplitBoundedWork(t *testing.T) {
	raw := strings.Repeat("A, ", 100_000/3)
	done := make(chan []string, 1)
	go func() { done <- credits.DefaultRules().Split(raw) }()
	select {
	case got := <-done:
		if len(got) != 1 || got[0] != "A" {
			t.Errorf("Split = %d names, want [A]", len(got))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Split of a 100 KB string did not finish within 10 s")
	}
}
