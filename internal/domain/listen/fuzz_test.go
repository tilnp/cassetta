package listen_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"testing"
	"unicode/utf8"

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

// FuzzDecodeLB feeds any bytes to the strict decoder (ADR-0018, ADR-0023): never a panic; what it accepts is one
// valid JSON object in UTF-8, and every string it returns is UTF-8.
func FuzzDecodeLB(f *testing.F) {
	for _, s := range []string{
		exportLine, `{}`, `null`, `[]`, `{"listened_at": 1, "listened_at": 2}`, "{\"track_metadata\": {\"artist_name\": \"\xff\"}}",
		`{"track_metadata": {"additional_info": {"duration": 1e400, "artist_names": ["a", null]}}}`,
		`{"track_metadata": {"mbid_mapping": {"artists": [{"artist_credit_name": "A"}, null]}}}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := listen.DecodeLB(b)
		if err != nil {
			if !errors.Is(err, listen.ErrMalformed) {
				t.Fatalf("err = %v, want ErrMalformed", err)
			}
			return
		}
		if !json.Valid(b) || !utf8.Valid(b) || bytes.TrimSpace(b)[0] != '{' {
			t.Fatalf("accepted %q", b)
		}
		texts := []string{
			string(r.ListenedAt), r.RecordingMSID, r.ArtistName, r.TrackName, r.ReleaseName, r.ReleaseArtistName,
			r.ReleaseGroupMBID, r.Mapping.RecordingMBID, r.Mapping.ReleaseMBID, r.Mapping.CAAReleaseMBID,
		}
		texts = append(append(texts, r.ArtistNames...), r.Mapping.ArtistMBIDs...)
		for _, s := range texts {
			if !utf8.ValidString(s) {
				t.Fatalf("returned invalid UTF-8 %q from %q", s, b)
			}
		}
		if r.DurationMS < 0 || r.DurationMS > listen.MaxDurationMS || r.InsertedAt < 0 || r.InsertedAt >= listen.MaxListenedAt {
			t.Fatalf("DurationMS %d, InsertedAt %d out of range", r.DurationMS, r.InsertedAt)
		}
	})
}
