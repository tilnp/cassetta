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
