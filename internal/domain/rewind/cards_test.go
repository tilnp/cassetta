package rewind_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
)

// A stored list of cards that are off: cards this version doesn't know are ignored, repeated ones count once, and anything that isn't a list
// of names is refused, without quoting it.
func TestParseSwitchedOff(t *testing.T) {
	for raw, want := range map[string][]rewind.Card{
		`[]`:                             {},
		`["duo"]`:                        {rewind.CardDuo},
		`["bookends","topArtists"]`:      {rewind.CardTopArtists, rewind.CardBookends},
		`["duo","aCardOfALater","duo"]`:  {rewind.CardDuo},
		` [ "main", "Duo", "", "duo " ]`: {},
	} {
		got, err := rewind.ParseSwitchedOff([]byte(raw))
		if err != nil || got == nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, %v; want %v", raw, got, err, want)
		}
	}
	for _, raw := range []string{``, `null`, `{}`, `{"off":["secretduo"]}`, `"secretduo"`, `true`, `7`, `[1]`, `[null]`, `["duo",null]`, `[["secretduo"]]`, `["duo"`, `["duo"] []`} {
		if got, err := rewind.ParseSwitchedOff([]byte(raw)); err == nil || got != nil || strings.Contains(err.Error(), "secretduo") {
			t.Errorf("%s: %v, %v; want an error that doesn't quote it", raw, got, err)
		}
	}
}

// Every card can be stored and read again.
func TestSwitchedOffRoundTrips(t *testing.T) {
	all := rewind.Cards()
	raw, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := rewind.ParseSwitchedOff(raw); err != nil || !slices.Equal(got, all) || len(got) != 23 {
		t.Errorf("%v, %v", got, err)
	}
}
