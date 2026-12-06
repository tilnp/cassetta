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

// TestSplitKeepsLBNames: a name from LB's MusicBrainz list that appears whole (as separator-delimited parts) in the
// split string stays one artist, like a never-split entry (owner decision, 2026-12-06). It only protects: it adds,
// drops and reorders nothing.
func TestSplitKeepsLBNames(t *testing.T) {
	r := credits.DefaultRules()
	dream := []credits.MBArtist{{CreditName: "Dream, Ivory", MBID: "d"}}
	cases := []struct {
		name  string
		raw   string
		names []string
		mb    []credits.MBArtist
		want  []credits.Artist
	}{
		{"whole string", "Dream, Ivory", nil, dream, []credits.Artist{{Name: "Dream, Ivory", MBID: "d"}}},
		{"inside a longer string", "X, Dream, Ivory • Y", nil, dream, []credits.Artist{{Name: "X"}, {Name: "Dream, Ivory", MBID: "d"}, {Name: "Y"}}},
		{"by identity fold", "DREAM,  IVORY", nil, dream, []credits.Artist{{Name: "DREAM,  IVORY", MBID: "d"}}},
		{"only whole parts", "Dream, Ivoryz", nil, dream, []credits.Artist{{Name: "Dream"}, {Name: "Ivoryz"}}},
		{"no LB list", "Dream, Ivory", nil, nil, []credits.Artist{{Name: "Dream"}, {Name: "Ivory"}}},
		{"not the submitter's list", "Dream, Ivory", []string{"Dream", "Ivory"}, dream, []credits.Artist{{Name: "Dream"}, {Name: "Ivory"}}},
		{
			"an LB name of more than 8 parts is ignored", "a, b, c, d, e, f, g, h, i", nil,
			[]credits.MBArtist{{CreditName: "a, b, c, d, e, f, g, h, i"}},
			[]credits.Artist{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}, {Name: "f"}, {Name: "g"}, {Name: "h"}, {Name: "i"}},
		},
		{
			"an LB name of 8 parts counts", "a, b, c, d, e, f, g, h", nil,
			[]credits.MBArtist{{CreditName: "a, b, c, d, e, f, g, h"}},
			[]credits.Artist{{Name: "a, b, c, d, e, f, g, h"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := r.Artists(c.raw, c.names, c.mb); !slices.Equal(got, c.want) {
				t.Errorf("Artists(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
	c := r.Credit("X", nil, dream, []string{"Dream, Ivory"})
	if want := []credits.Artist{{Name: "X"}, {Name: "Dream, Ivory", MBID: "d"}}; !slices.Equal(c.Artists, want) {
		t.Errorf("title feat. part: Credit = %v, want %v", c.Artists, want)
	}
}

// TestSplitLBNamesBoundedWork: a huge artist string with a huge LB list (both come from one import line) still
// splits in roughly linear time.
func TestSplitLBNamesBoundedWork(t *testing.T) {
	raw := strings.Repeat("A, ", 300_000/3)
	var mb []credits.MBArtist
	for i := range 20_000 {
		mb = append(mb, credits.MBArtist{CreditName: strings.Repeat("A, ", i%12) + "B"})
	}
	mb = append(mb, credits.MBArtist{CreditName: strings.TrimSuffix(raw, ", ")})
	done := make(chan []credits.Artist, 1)
	go func() { a, _ := credits.DefaultRules().Artists(raw, nil, mb); done <- a }()
	select {
	case got := <-done:
		if len(got) != 1 || got[0].Name != "A" {
			t.Errorf("Artists = %d names, want [A]", len(got))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Artists of a 300 KB string with 20,000 LB names did not finish within 10 s")
	}
}

// TestDefaultNeverSplit: a fresh installation seeds the never-split list with three names (owner decision,
// 2026-12-06); the admin adds more.
func TestDefaultNeverSplit(t *testing.T) {
	want := []string{"Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young"}
	if got := credits.DefaultRules().NeverSplit; !slices.Equal(got, want) {
		t.Errorf("DefaultRules().NeverSplit = %q, want %q", got, want)
	}
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Crosby, Stills, Nash & Young": {"Crosby, Stills, Nash & Young"},
		"Blood, Sweat & Tears":         {"Blood", "Sweat & Tears"},
	})
}
