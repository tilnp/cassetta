package credits_test

import (
	"slices"
	"testing"
	"testing/quick"

	"github.com/tilnp/cassetta/internal/domain/credits"
)

func TestCanonicalNames(t *testing.T) {
	cases := map[string]string{
		`["A","B"]`:           `["A","B"]`,
		` [ "A" ,	"B" ] `:     `["A","B"]`,
		`["B","A"]`:           `["B","A"]`, // list order kept
		`["Tom & Jerry <3>"]`: `["Tom & Jerry <3>"]`,
		`["Björk"]`:           `["Björk"]`,
		`[]`:                  ``,
		`null`:                ``,
		``:                    ``,
		"  ":                  ``,
	}
	for in, want := range cases {
		names, err := credits.ParseNames(in)
		if err != nil {
			t.Errorf("ParseNames(%q): %v", in, err)
			continue
		}
		if got := credits.CanonicalNames(names); got != want {
			t.Errorf("CanonicalNames(ParseNames(%q)) = %q, want %q", in, got, want)
		}
	}
	if got := credits.CanonicalNames(nil); got != "" {
		t.Errorf("CanonicalNames(nil) = %q, want ''", got)
	}
}

func TestCanonicalMBArtists(t *testing.T) {
	a := `[{"artist_credit_name":"A","artist_mbid":"m1","join_phrase":" & "},{"artist_credit_name":"B","artist_mbid":"m2","join_phrase":""}]`
	b := `[ { "join_phrase": " & ", "artist_mbid": "m1", "artist_credit_name": "A", "extra": 1 },
	        { "artist_mbid": "m2", "artist_credit_name": "B" } ]`
	for _, in := range []string{a, b} {
		l, err := credits.ParseMBArtists(in)
		if err != nil {
			t.Fatalf("ParseMBArtists(%q): %v", in, err)
		}
		if got := credits.CanonicalMBArtists(l); got != a {
			t.Errorf("CanonicalMBArtists(%q) = %q, want %q", in, got, a)
		}
	}
	nullMBID, err := credits.ParseMBArtists(`[{"artist_credit_name":"A","artist_mbid":null}]`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := credits.CanonicalMBArtists(nullMBID), `[{"artist_credit_name":"A","artist_mbid":"","join_phrase":""}]`; got != want {
		t.Errorf("null MBID: got %q, want %q", got, want)
	}
	for _, in := range []string{``, `null`, `[]`} {
		l, err := credits.ParseMBArtists(in)
		if err != nil || credits.CanonicalMBArtists(l) != "" {
			t.Errorf("ParseMBArtists(%q) = %v, %v; want an empty list that serializes to ''", in, l, err)
		}
	}
}

func TestCanonicalRejectsInvalidJSON(t *testing.T) {
	for _, in := range []string{`[`, `{"a":1}`, `[1]`, `"A"`, `[null]`, `["A"] x`, `[["A"]]`} {
		if _, err := credits.ParseNames(in); err == nil {
			t.Errorf("ParseNames(%q) returned no error", in)
		}
	}
	for _, in := range []string{`[`, `{}`, `[1]`, `["A"]`, `[{"artist_credit_name":1}]`, `[{}] x`} {
		if _, err := credits.ParseMBArtists(in); err == nil {
			t.Errorf("ParseMBArtists(%q) returned no error", in)
		}
	}
}

func TestCanonicalRoundTrip(t *testing.T) {
	names := func(l []string) bool {
		c := credits.CanonicalNames(l)
		back, err := credits.ParseNames(c)
		return err == nil && credits.CanonicalNames(back) == c && (len(l) == 0 || slices.Equal(back, l))
	}
	if err := quick.Check(names, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
	mb := func(n, m, j []string) bool {
		var l []credits.MBArtist
		for i := range min(len(n), len(m), len(j)) {
			l = append(l, credits.MBArtist{CreditName: n[i], MBID: m[i], JoinPhrase: j[i]})
		}
		c := credits.CanonicalMBArtists(l)
		back, err := credits.ParseMBArtists(c)
		return err == nil && credits.CanonicalMBArtists(back) == c && (len(l) == 0 || slices.Equal(back, l))
	}
	if err := quick.Check(mb, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
}
