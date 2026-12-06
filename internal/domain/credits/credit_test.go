package credits_test

import (
	"slices"
	"testing"
	"testing/quick"

	"github.com/tilnp/cassetta/internal/domain/credits"
)

func TestTitleFeats(t *testing.T) {
	r := credits.DefaultRules()
	cases := []struct {
		parts []string
		want  []string
	}{
		{[]string{"A & B"}, []string{"A", "B"}},
		{[]string{"A, B & C"}, []string{"A", "B", "C"}},
		{[]string{"A"}, []string{"A"}},
		{[]string{"A", "B"}, []string{"A", "B"}},
		{[]string{"A", "a"}, []string{"A"}},
		{[]string{"Earth, Wind & Fire"}, []string{"Earth, Wind & Fire"}},
		{[]string{"Tyler, The Creator & X"}, []string{"Tyler, The Creator", "X"}},
		{[]string{" "}, nil},
		{nil, nil},
	}
	for _, c := range cases {
		if got := r.TitleFeats(c.parts); !slices.Equal(got, c.want) {
			t.Errorf("TitleFeats(%q) = %q, want %q", c.parts, got, c.want)
		}
	}
}

func TestCreditAppendsTitleFeats(t *testing.T) {
	r := credits.DefaultRules()
	c := r.Credit("A, B", nil, nil, []string{"C & b"})
	want := []credits.Artist{{Name: "A"}, {Name: "B"}, {Name: "C"}}
	if !slices.Equal(c.Artists, want) {
		t.Errorf("Artists = %v, want %v", c.Artists, want)
	}
	// The identity keeps every parsed feat. name, even one already in the artist field.
	if !slices.Equal(c.TitleFeats, []string{"C", "b"}) {
		t.Errorf("TitleFeats = %q, want [C b]", c.TitleFeats)
	}
	if c.Source != credits.SourceSeparators {
		t.Errorf("Source = %v", c.Source)
	}
	mb := r.Credit("A", nil, []credits.MBArtist{{CreditName: "A", MBID: "m"}}, []string{"A"})
	if !slices.Equal(mb.Artists, []credits.Artist{{Name: "A", MBID: "m"}}) {
		t.Errorf("a feat. artist already credited appears twice or loses its MBID: %v", mb.Artists)
	}
}

func TestCreditNeverEmpty(t *testing.T) {
	r := credits.DefaultRules()
	f := func(raw string, names, feats []string) bool {
		return len(r.Credit(raw, names, nil, feats).Artists) > 0
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 3000}); err != nil {
		t.Error(err)
	}
	for _, raw := range []string{"", " ", ", ", "•"} {
		if len(r.Credit(raw, nil, nil, nil).Artists) == 0 {
			t.Errorf("Credit(%q) has no artists", raw)
		}
	}
}

// TestMBMatch: the credit records how LB's MusicBrainz list compares with the credited artists (title feats
// included), by identity fold, for future merge suggestions (owner decision, 2026-12-06).
func TestMBMatch(t *testing.T) {
	r := credits.DefaultRules()
	mb := func(names ...string) []credits.MBArtist {
		out := make([]credits.MBArtist, len(names))
		for i, n := range names {
			out[i] = credits.MBArtist{CreditName: n}
		}
		return out
	}
	cases := []struct {
		name  string
		raw   string
		names []string
		mb    []credits.MBArtist
		feats []string
		want  credits.MBMatch
	}{
		{"no list", "A, B", nil, nil, nil, credits.MBNone},
		{"only blank names", "A", nil, mb(" ", ""), nil, credits.MBNone},
		{"same artists, same order", "A, B", nil, mb("A", "B"), nil, credits.MBAgrees},
		{"by identity fold", "G-Eazy", nil, mb("G\u2010EAZY"), nil, credits.MBAgrees},
		{"LB duplicates", "A, B", nil, mb("A", "a", "B"), nil, credits.MBAgrees},
		{"title feats count", "G-Eazy", nil, mb("G-Eazy", "Kehlani"), []string{"Kehlani"}, credits.MBAgrees},
		{"another order", "The Walkers, Alan Walker", nil, mb("Alan Walker", "The Walkers"), nil, credits.MBReordered},
		{"LB lacks a credited artist", "John Summit, Britney Spears", nil, mb("Britney Spears"), nil, credits.MBReordered},
		{"LB names another artist", "Cloud, Viertel 105", nil, mb("Heino"), nil, credits.MBDisagrees},
		{"LB adds an artist", "Avicii, Sandro Cavazza", nil, mb("Kygo", "Avicii", "Sandro Cavazza"), nil, credits.MBDisagrees},
		{"a combined submitter list", "01099, Zachi & Trettmann", []string{"01099, Zachi & Trettmann"}, mb("01099", "Zachi", "Trettmann"), nil, credits.MBDisagrees},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := r.Credit(c.raw, c.names, c.mb, c.feats).MB; got != c.want {
				t.Errorf("MB = %v, want %v", got, c.want)
			}
		})
	}
	for m, want := range map[credits.MBMatch]string{
		credits.MBNone: "none", credits.MBAgrees: "agrees", credits.MBReordered: "reordered",
		credits.MBDisagrees: "disagrees", credits.MBMatch(99): "MBMatch(99)",
	} {
		if m.String() != want {
			t.Errorf("MBMatch(%d).String() = %q, want %q", int(m), m.String(), want)
		}
	}
}
