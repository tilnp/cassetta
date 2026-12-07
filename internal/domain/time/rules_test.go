package time_test

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"runtime"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
)

func TestMaxInstantIsMaxListenedAt(t *testing.T) {
	if domaintime.MaxInstant != listen.MaxListenedAt {
		t.Fatalf("MaxInstant = %d, listen.MaxListenedAt = %d", domaintime.MaxInstant, listen.MaxListenedAt)
	}
}

func TestFingerprint(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	a, b := domaintime.Fingerprint(lj), domaintime.Fingerprint(zone(t, "Europe/Ljubljana"))
	if a != b || !a.Same(b) {
		t.Fatalf("not deterministic: %+v, %+v", a, b)
	}
	if a.Zone != "Europe/Ljubljana" || len(a.Digest) != 64 || a.TZData != domaintime.TZDataVersion ||
		a.Go != runtime.Version() {
		t.Fatalf("Fingerprint = %+v", a)
	}

	// Tokyo's rules under Ljubljana's name: the zone is the same, the rules are not.
	tokyo, err := time.LoadLocationFromTZData("Europe/Ljubljana", zoneData(t, "Asia/Tokyo"))
	if err != nil {
		t.Fatal(err)
	}
	if f := domaintime.Fingerprint(tokyo); f.Zone != a.Zone || f.Digest == a.Digest || f.Same(a) {
		t.Errorf("Tokyo's rules as Europe/Ljubljana = %+v, same as %+v", f, a)
	}

	// Only the TZif footer changes (the rule after the table: DST ends on October's 4th Sunday, not its last).
	data := zoneData(t, "Europe/Ljubljana")
	footer := []byte("\nCET-1CEST,M3.5.0,M10.5.0/3\n")
	if !bytes.HasSuffix(data, footer) {
		t.Fatalf("Europe/Ljubljana's footer is not %q", footer)
	}
	altered := append(bytes.TrimSuffix(data, footer), []byte("\nCET-1CEST,M3.5.0,M10.4.0/3\n")...)
	moved, err := time.LoadLocationFromTZData("Europe/Ljubljana", altered)
	if err != nil {
		t.Fatal(err)
	}
	if f := domaintime.Fingerprint(moved); f.Digest == a.Digest || f.Same(a) {
		t.Errorf("a changed footer rule kept the digest %s", f.Digest)
	}

	// A link has the same rules under another name: the digest is the same, the zone is not.
	japan, asia := domaintime.Fingerprint(zone(t, "Japan")), domaintime.Fingerprint(zone(t, "Asia/Tokyo"))
	if japan.Digest != asia.Digest || japan.Same(asia) {
		t.Errorf("Japan = %+v, Asia/Tokyo = %+v", japan, asia)
	}

	// The versions are for the log: another Go or tzdata release with the same offsets is the same rules.
	other := a
	other.TZData, other.Go = "1999z", "go1.0"
	if !a.Same(other) {
		t.Error("Same compares the versions")
	}

	// A nil zone is UTC, as for LocalTS.
	if n, u := domaintime.Fingerprint(nil), domaintime.Fingerprint(zone(t, "UTC")); n.Digest != u.Digest || n.Zone != "UTC" {
		t.Errorf("Fingerprint(nil) = %+v, UTC = %+v", n, u)
	}
}

// tzif is a TZif v2 file with no transitions, one type (UTC) and footer as its rule for every year.
func tzif(footer string) []byte {
	var b bytes.Buffer
	header := func() {
		b.WriteString("TZif2")
		b.Write(make([]byte, 15))
		for _, n := range []uint32{0, 0, 0, 0, 1, 4} { // isutcnt, isstdcnt, leapcnt, timecnt, typecnt, charcnt
			_ = binary.Write(&b, binary.BigEndian, n)
		}
	}
	header()
	b.Write([]byte{0, 0, 0, 0, 0, 0}) // the type: offset 0, not DST, name at 0
	b.WriteString("UTC\x00")
	header()
	b.Write([]byte{0, 0, 0, 0, 0, 0})
	b.WriteString("UTC\x00")
	b.WriteString("\n" + footer + "\n")
	return b.Bytes()
}

// TestTransitionsMatchLocalTS: the digested table is the offset LocalTS uses at every instant in
// [0, MaxInstant), checked at random instants, at each transition and the second before it, and hourly around
// every leap year's end, where Go's zone bounds end a day early.
func TestTransitionsMatchLocalTS(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // reproducible test instants, not security
	// Daylight time from March's last Sunday until day 365 (counted from 0) at 12:00: December 31 in a leap year,
	// inside the day Go's zone bounds miss.
	leapEnd, err := time.LoadLocationFromTZData("Test/LeapEnd", tzif("AAA0BBB,M3.5.0,365/12"))
	if err != nil {
		t.Fatal(err)
	}
	// Daylight time from January 1 00:00 local, which is December 31 10:00 UTC of the year before: Go's load-time
	// cache for "now" can then span a UTC year's end (M3 re-review).
	newYear, err := time.LoadLocationFromTZData("Test/NewYear", tzif("<+14>-14<+15>,J1/0,J365/0"))
	if err != nil {
		t.Fatal(err)
	}
	locs := []*time.Location{leapEnd, newYear}
	for _, name := range []string{
		"UTC", "Europe/Ljubljana", "Asia/Kathmandu", "Australia/Lord_Howe", "Africa/Casablanca",
		"America/Asuncion", "Pacific/Apia", "Antarctica/Troll",
	} {
		locs = append(locs, zone(t, name))
	}
	for _, loc := range locs {
		name := loc.String()
		tr := domaintime.Transitions(loc)
		if len(tr) == 0 || tr[0].At != 0 {
			t.Fatalf("%s: the table doesn't start at 0: %v", name, tr[:min(len(tr), 1)])
		}
		offset := func(ts int64) int64 { // the table's offset at ts
			i := 0
			for lo, hi := 0, len(tr); lo < hi; {
				m := (lo + hi) / 2
				if tr[m].At <= ts {
					i, lo = m, m+1
				} else {
					hi = m
				}
			}
			return int64(tr[i].Offset)
		}
		check := func(ts int64) {
			if got, want := ts+offset(ts), domaintime.LocalTS(ts, loc); got != want {
				t.Fatalf("%s at %d: the table gives %d, LocalTS %d", name, ts, got, want)
			}
		}
		for i, x := range tr {
			if i > 0 && x.Offset == tr[i-1].Offset {
				t.Fatalf("%s: equal offsets not merged at %d", name, x.At)
			}
			check(x.At)
			if x.At > 0 {
				check(x.At - 1)
			}
		}
		for range 20000 {
			check(r.Int64N(domaintime.MaxInstant))
		}
		for y := time.Now().Year() - 2; y <= time.Now().Year()+2; y++ { // where the load-time cache lies
			end := time.Date(y+1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()
			for ts := end - 3*86400; ts < end+2*86400; ts += 3600 {
				check(ts)
			}
		}
		for y := 1972; y < 9999; y += 4 {
			if y%100 == 0 && y%400 != 0 {
				continue
			}
			end := time.Date(y+1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()
			for ts := end - 3*86400; ts < end+2*86400; ts += 3600 {
				check(ts)
			}
		}
		check(domaintime.MaxInstant - 1)
	}
	if tr := domaintime.Transitions(leapEnd); len(tr) < 2*8000 {
		t.Errorf("Test/LeapEnd: %d transitions, want two a year", len(tr))
	}
}
