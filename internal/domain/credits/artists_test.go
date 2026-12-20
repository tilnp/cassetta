package credits_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
)

func TestCreditPrecedence(t *testing.T) {
	const raw = "A, B"
	names := []string{"N1", "N2"}
	mb := []credits.MBArtist{
		{CreditName: "M1", MBID: "mbid-1", JoinPhrase: " & "},
		{CreditName: "M2", MBID: "mbid-2"},
	}
	withOverride := credits.DefaultRules()
	withOverride.Overrides = map[string][]string{raw: {"O1", "O2"}}

	cases := []struct {
		name   string
		rules  credits.Rules
		names  []string
		mb     []credits.MBArtist
		want   []credits.Artist
		source credits.Source
	}{
		{
			"override beats all", withOverride, names, mb,
			[]credits.Artist{{Name: "O1"}, {Name: "O2"}},
			credits.SourceOverride,
		},
		{
			"submitter beats separators; the MusicBrainz list is no source", credits.DefaultRules(), names, mb,
			[]credits.Artist{{Name: "N1"}, {Name: "N2"}},
			credits.SourceSubmitter,
		},
		{
			"submitter beats separators", credits.DefaultRules(), names, nil,
			[]credits.Artist{{Name: "N1"}, {Name: "N2"}},
			credits.SourceSubmitter,
		},
		{
			"separators without a submitter list, even with a MusicBrainz list", credits.DefaultRules(), nil, mb,
			[]credits.Artist{{Name: "A"}, {Name: "B"}},
			credits.SourceSeparators,
		},
		{
			"separators last", credits.DefaultRules(), nil, nil,
			[]credits.Artist{{Name: "A"}, {Name: "B"}},
			credits.SourceSeparators,
		},
		{
			"empty lists fall through", credits.DefaultRules(),
			[]string{" "},
			[]credits.MBArtist{{CreditName: ""}},
			[]credits.Artist{{Name: "A"}, {Name: "B"}},
			credits.SourceSeparators,
		},
		{
			"lists are deduped by fold", credits.DefaultRules(),
			[]string{"N1", "n1", "N2"},
			nil,
			[]credits.Artist{{Name: "N1"}, {Name: "N2"}},
			credits.SourceSubmitter,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, src := c.rules.Artists(raw, c.names, c.mb)
			if !slices.Equal(got, c.want) || src != c.source {
				t.Errorf("Artists = %v (%v), want %v (%v)", got, src, c.want, c.source)
			}
		})
	}
}

func TestOverrideMatchesTheExactRawString(t *testing.T) {
	r := credits.DefaultRules()
	r.Overrides = map[string][]string{"A, B": {"A, B"}}
	if got, src := r.Artists("A, B", nil, nil); !slices.Equal(got, []credits.Artist{{Name: "A, B"}}) ||
		src != credits.SourceOverride {
		t.Errorf("exact raw string: got %v (%v)", got, src)
	}
	if _, src := r.Artists("a, b", nil, nil); src != credits.SourceSeparators {
		t.Errorf("another spelling used the override (%v)", src)
	}
	r.Overrides = map[string][]string{"A, B": {" ", ""}}
	if _, src := r.Artists("A, B", nil, nil); src != credits.SourceSeparators {
		t.Errorf("an override with no names was used (%v)", src)
	}
}

// TestMBIDsAttachByFold: LB's MusicBrainz list only lends MBIDs to the submitted artists whose identity fold matches
// one of its names; it adds and reorders no artist (owner decision, 2026-12-06).
func TestMBIDsAttachByFold(t *testing.T) {
	withOverride := credits.DefaultRules()
	withOverride.Overrides = map[string][]string{"X": {"A", "B"}}
	ab := []credits.MBArtist{{CreditName: "a", MBID: "mbid-a"}, {CreditName: "B", MBID: "mbid-b"}}
	cases := []struct {
		name  string
		rules credits.Rules
		raw   string
		names []string
		mb    []credits.MBArtist
		want  []credits.Artist
	}{
		{
			"dash variant in LB's name", credits.DefaultRules(), "G-Eazy, Kehlani", nil,
			[]credits.MBArtist{{CreditName: "G\u2010Eazy", MBID: "g"}, {CreditName: "Kehlani", MBID: "k"}},
			[]credits.Artist{{Name: "G-Eazy", MBID: "g"}, {Name: "Kehlani", MBID: "k"}},
		},
		{
			"LB's order is ignored", credits.DefaultRules(), "The Walkers, Alan Walker", nil,
			[]credits.MBArtist{{CreditName: "Alan Walker", MBID: "w"}, {CreditName: "The Walkers", MBID: "t"}},
			[]credits.Artist{{Name: "The Walkers", MBID: "t"}, {Name: "Alan Walker", MBID: "w"}},
		},
		{
			"an LB name not credited adds nothing", credits.DefaultRules(), "Cloud, Viertel 105", nil,
			[]credits.MBArtist{{CreditName: "Heino", MBID: "h"}},
			[]credits.Artist{{Name: "Cloud"}, {Name: "Viertel 105"}},
		},
		{"only matching names", credits.DefaultRules(), "A, C", nil, ab, []credits.Artist{{Name: "A", MBID: "mbid-a"}, {Name: "C"}}},
		{"the submitter's list", credits.DefaultRules(), "X", []string{"B", "A"}, ab, []credits.Artist{{Name: "B", MBID: "mbid-b"}, {Name: "A", MBID: "mbid-a"}}},
		{"an override", withOverride, "X", nil, ab, []credits.Artist{{Name: "A", MBID: "mbid-a"}, {Name: "B", MBID: "mbid-b"}}},
		{
			"the first non-empty MBID of a fold", credits.DefaultRules(), "M", nil,
			[]credits.MBArtist{{CreditName: "M"}, {CreditName: "m", MBID: "y"}, {CreditName: "M", MBID: "z"}},
			[]credits.Artist{{Name: "M", MBID: "y"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := c.rules.Artists(c.raw, c.names, c.mb); !slices.Equal(got, c.want) {
				t.Errorf("Artists = %v, want %v", got, c.want)
			}
		})
	}
	r := credits.DefaultRules()
	c := r.Credit("A", nil, []credits.MBArtist{{CreditName: "C", MBID: "mbid-c"}, {CreditName: "A", MBID: "mbid-a"}}, []string{"C"})
	if want := []credits.Artist{{Name: "A", MBID: "mbid-a"}, {Name: "C", MBID: "mbid-c"}}; !slices.Equal(c.Artists, want) {
		t.Errorf("Credit with a title feat. = %v, want %v", c.Artists, want)
	}
}

// TestSubmitterEntriesAreSplit: each entry of the submitter's list is split by the separator rules, never-split
// list respected, and the names are deduped by fold across the list (owner decision, 2026-12-06).
func TestSubmitterEntriesAreSplit(t *testing.T) {
	r := credits.DefaultRules()
	cases := []struct {
		names []string
		want  []credits.Artist
	}{
		{[]string{"CARSTN feat. H. Kenneth"}, []credits.Artist{{Name: "CARSTN"}, {Name: "H. Kenneth"}}},
		{[]string{"01099, Zachi & Trettmann"}, []credits.Artist{{Name: "01099"}, {Name: "Zachi & Trettmann"}}},
		{[]string{"A • B", "C"}, []credits.Artist{{Name: "A"}, {Name: "B"}, {Name: "C"}}},
		{[]string{"Tyler, The Creator", "X"}, []credits.Artist{{Name: "Tyler, The Creator"}, {Name: "X"}}},
		{[]string{"Tyler, The Creator, X"}, []credits.Artist{{Name: "Tyler, The Creator"}, {Name: "X"}}},
		{[]string{"A, B", "b", "C, a"}, []credits.Artist{{Name: "A"}, {Name: "B"}, {Name: "C"}}},
		{[]string{"B", "A"}, []credits.Artist{{Name: "B"}, {Name: "A"}}},
		// A feat. part in an entry (ADR-0008 amendment of 2026-12-20): its names follow the entry's.
		{[]string{"Alpha (feat. Hush)", "Beta"}, []credits.Artist{{Name: "Alpha"}, {Name: "Hush"}, {Name: "Beta"}}},
		{[]string{"Alpha [feat. Hush]"}, []credits.Artist{{Name: "Alpha"}, {Name: "Hush"}}},
	}
	for _, c := range cases {
		got, src := r.Artists("raw", c.names, nil)
		if !slices.Equal(got, c.want) || src != credits.SourceSubmitter {
			t.Errorf("Artists(names %q) = %v (%v), want %v (submitter)", c.names, got, src, c.want)
		}
	}
	mb := []credits.MBArtist{{CreditName: "CARSTN", MBID: "c"}, {CreditName: "H. Kenneth", MBID: "h"}}
	if got, _ := r.Artists("raw", []string{"CARSTN feat. H. Kenneth"}, mb); !slices.Equal(got,
		[]credits.Artist{{Name: "CARSTN", MBID: "c"}, {Name: "H. Kenneth", MBID: "h"}}) {
		t.Errorf("MBIDs after splitting an entry: %v", got)
	}
}
