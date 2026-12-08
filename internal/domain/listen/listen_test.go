package listen_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

func raw(ts string) listen.Raw {
	return listen.Raw{ListenedAt: json.Number(ts), RecordingMSID: "m", ArtistName: "A", TrackName: "T"}
}

func TestValidateListenedAt(t *testing.T) {
	ok := map[string]int64{
		"1678376068":      1678376068,
		"1678376068.0":    1678376068, // how LB's export writes it (ADR-0006 amendment)
		"1678376068.000":  1678376068,
		"1.678376068e9":   1678376068,
		"1.678376068E+9":  1678376068,
		"16783760680e-1":  1678376068,
		"0":               0,
		"-0":              0,
		"0.0e5":           0,
		"253402214399":    253402214399, // the last second before 9999-12-31
		"25340221439.9e1": 253402214399,
		"000":             -1, // not JSON
		"1678376068.":     -1,
		".5":              -1,
		"1/2":             -1,
		"0x10":            -1,
		"+1":              -1,
		"1e":              -1,
		"":                -1,
		" 1":              -1,
		"NaN":             -1,
		"Infinity":        -1,
		"1_000":           -1,
		"-1":              -2,
		"-1678376068":     -2,
		"253402214400":    -2,
		"1e999999999999":  -2, // no allocation for the exponent
		"9" + zeros(5000): -2,
		"1678376068.5":    -3,
		"1.6783760685e9":  -3,
		"1678376068.0001": -3,
		"1e-999999999999": -3,
		"-1.5":            -3,
		"1.0000000000001": -3, // a float64 would round it to 1
		// More digits than any exponent clamp: the scale still comes from the whole exponent.
		"1" + zeros(1<<20+1) + "e-2000000":  -3, // 10^-951423
		"0." + zeros(1<<20-6) + "1e2000000": -2, // 10^951429
		"1" + zeros(1<<20+1) + "e-1048578":  -3, // 0.1
		"0." + zeros(1<<20-6) + "1e1048571": 1,  // exactly 1
		"1e" + nines(30):                    -2, // the exponent saturates without overflow
		"1e-" + nines(30):                   -3,
	}
	for in, want := range ok {
		got, reason := listen.Validate(raw(in))
		switch want {
		case -1, -2:
			if reason != listen.ReasonInvalidListenedAt {
				t.Errorf("%q: %d %q, want %q", trunc(in), got, reason, listen.ReasonInvalidListenedAt)
			}
		case -3:
			if reason != listen.ReasonFractional {
				t.Errorf("%q: %d %q, want %q", trunc(in), got, reason, listen.ReasonFractional)
			}
		default:
			if reason != listen.Valid || got != want {
				t.Errorf("%q: %d %q, want %d", trunc(in), got, reason, want)
			}
		}
	}
}

func zeros(n int) string { return strings.Repeat("0", n) }

func nines(n int) string { return strings.Repeat("9", n) }

func trunc(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

func TestMaxListenedAtKeepsLocalDatesInSQLiteRange(t *testing.T) {
	last := time.Unix(listen.MaxListenedAt-1, 0).UTC()
	if got := last.Add(14 * time.Hour).Year(); got != 9999 {
		t.Fatalf("the last valid listen at +14:00 is in year %d, want 9999", got)
	}
}

func TestValidateIdentity(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*listen.Raw)
		reason listen.Reason
	}{
		{"valid", func(*listen.Raw) {}, listen.Valid},
		{"no msid", func(r *listen.Raw) { r.RecordingMSID = "" }, listen.ReasonMissingMSID},
		{"blank msid", func(r *listen.Raw) { r.RecordingMSID = " \t" }, listen.ReasonMissingMSID},
		{"blank artist", func(r *listen.Raw) { r.ArtistName = "  " }, listen.ReasonBlankArtist},
		{"invisible artist", func(r *listen.Raw) { r.ArtistName = "\u200b" }, listen.ReasonBlankArtist},
		{"empty track", func(r *listen.Raw) { r.TrackName = "" }, listen.ReasonBlankTrack},
		{"msid before the time", func(r *listen.Raw) { r.RecordingMSID = ""; r.ListenedAt = "1.5" }, listen.ReasonMissingMSID},
		{"time before the names", func(r *listen.Raw) { r.ArtistName = ""; r.ListenedAt = "1.5" }, listen.ReasonFractional},
	}
	for _, c := range cases {
		r := raw("1678376068")
		c.edit(&r)
		if _, got := listen.Validate(r); got != c.reason {
			t.Errorf("%s: %q, want %q", c.name, got, c.reason)
		}
	}
}

func TestReasonsAreListedOnce(t *testing.T) {
	seen := map[listen.Reason]bool{}
	for _, r := range listen.Reasons {
		if r == listen.Valid || seen[r] {
			t.Fatalf("Reasons holds %q twice or the empty reason", r)
		}
		seen[r] = true
	}
	if len(seen) != 6 {
		t.Fatalf("%d reasons, want 6", len(seen))
	}
}

func TestOptionalNumbers(t *testing.T) {
	for in, want := range map[int64]int64{
		-1: 0, 0: 0, 1: 1, listen.MaxDurationMS: listen.MaxDurationMS, listen.MaxDurationMS + 1: 0, math.MaxInt64: 0,
	} {
		if got := listen.DurationMS(in); got != want {
			t.Errorf("DurationMS(%d) = %d, want %d", in, got, want)
		}
	}
	for in, want := range map[int64]int64{
		-1: 0, 0: 0, 1_700_000_000: 1_700_000_000, listen.MaxListenedAt - 1: listen.MaxListenedAt - 1,
		listen.MaxListenedAt: 0, math.MinInt64: 0,
	} {
		if got := listen.InsertedAt(in); got != want {
			t.Errorf("InsertedAt(%d) = %d, want %d", in, got, want)
		}
	}
}
