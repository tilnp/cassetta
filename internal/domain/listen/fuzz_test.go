package listen_test

import (
	"encoding/json"
	"math/big"
	"regexp"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// FuzzListenedAt compares ListenedAt with an exact big.Rat oracle on short literals (where the oracle stays
// cheap): never a panic, and the same verdict.
func FuzzListenedAt(f *testing.F) {
	for _, s := range []string{"1678376068", "1678376068.0", "1.6e9", "-1", "0.5", "1e-3", "253402214400", "00", "1e"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, reason := listen.ListenedAt(json.Number(s))
		if len(s) > 40 || !jsonNumber.MatchString(s) {
			if !jsonNumber.MatchString(s) && reason != listen.ReasonInvalidListenedAt {
				t.Fatalf("%q is not a JSON number but got %d %q", s, got, reason)
			}
			return
		}
		if m := jsonNumber.FindStringSubmatch(s); len(m[3]) > 4 {
			return // big.Rat would expand a large exponent: keep the oracle cheap
		}
		r, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("the oracle refused the JSON number %q", s)
		}
		switch {
		case !r.IsInt():
			if reason != listen.ReasonFractional {
				t.Fatalf("%q is fractional, got %d %q", s, got, reason)
			}
		case r.Sign() < 0 || r.Cmp(big.NewRat(listen.MaxListenedAt, 1)) >= 0:
			if reason != listen.ReasonInvalidListenedAt {
				t.Fatalf("%q is out of range, got %d %q", s, got, reason)
			}
		default:
			if reason != listen.Valid || got != r.Num().Int64() {
				t.Fatalf("%q = %s, got %d %q", s, r.Num(), got, reason)
			}
		}
	})
}
