package search_test

import (
	"testing"
	"testing/quick"

	"github.com/tilnp/cassetta/internal/domain/search"
)

func TestSearchFold(t *testing.T) {
	cases := map[string]string{
		"Björk":          "bjork",
		"Bjo\u0308rk":    "bjork",
		"BJORK":          "bjork",
		"  Sigur   Rós ": "sigur ros",
		"Øystein":        "øystein", // Ø has no decomposition: it stays
		"Čaj ćevapi":     "caj cevapi",
		"Ελληνικά":       "ελληνικα",
		"":               "",
	}
	for in, want := range cases {
		if got := search.Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	if search.Fold("Björk") != search.Fold("Bjork") {
		t.Error(`"Björk" and "Bjork" differ for search`)
	}
}

func TestSearchFoldIdempotent(t *testing.T) {
	f := func(s string) bool { return search.Fold(search.Fold(s)) == search.Fold(s) }
	if err := quick.Check(f, &quick.Config{MaxCount: 5000}); err != nil {
		t.Error(err)
	}
}
