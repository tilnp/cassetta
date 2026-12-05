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
			"musicbrainz beats submitter and separators", credits.DefaultRules(), names, mb,
			[]credits.Artist{{Name: "M1", MBID: "mbid-1"}, {Name: "M2", MBID: "mbid-2"}},
			credits.SourceMusicBrainz,
		},
		{
			"submitter beats separators", credits.DefaultRules(), names, nil,
			[]credits.Artist{{Name: "N1"}, {Name: "N2"}},
			credits.SourceSubmitter,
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
		{
			"musicbrainz duplicates keep the first MBID", credits.DefaultRules(), nil,
			[]credits.MBArtist{{CreditName: "M", MBID: "x"}, {CreditName: "m", MBID: "y"}},
			[]credits.Artist{{Name: "M", MBID: "x"}},
			credits.SourceMusicBrainz,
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
