package time

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"runtime"
	"time"
)

// MaxInstant bounds the instants a fingerprint covers (exclusive): listen.MaxListenedAt, 9999-12-31T00:00:00Z,
// beyond which no listened_at is stored.
const MaxInstant = 253402214400

// ZoneRules fingerprints the rules of a zone as this binary applies them (ADR-0014). It is stored with the timezone
// setting; when the binary's fingerprint of the stored zone isn't Same, local_ts is rebuilt.
type ZoneRules struct {
	Zone   string `json:"zone"`
	Digest string `json:"digest"` // SHA-256 (hex) of the offset at every instant in [0, MaxInstant)
	TZData string `json:"tzdata"` // the release of the embedded tz database, for the log
	Go     string `json:"go"`     // the Go release that computed the offsets, for the log
}

// Same reports whether r and o give every listen the same local_ts: the same zone and digest. The versions don't
// count: a Go or tzdata release that changes no offset of the zone changes no local_ts, and one that does (new
// rules, or another reading of them) changes the digest.
func (r ZoneRules) Same(o ZoneRules) bool { return r.Zone == o.Zone && r.Digest == o.Digest }

// Fingerprint is loc's ZoneRules. The digest is over the offset table LocalTS follows, as Go computes it, from 0 to
// MaxInstant. A nil loc is UTC.
func Fingerprint(loc *time.Location) ZoneRules {
	if loc == nil {
		loc = time.UTC
	}
	h := sha256.New()
	h.Write([]byte("cassetta zone rules v1\n"))
	// Each transition as 12 big-endian bytes (At, Offset); writing to a hash never fails.
	_ = binary.Write(h, binary.BigEndian, transitions(loc))
	return ZoneRules{Zone: loc.String(), Digest: hex.EncodeToString(h.Sum(nil)), TZData: TZDataVersion, Go: runtime.Version()}
}

// Transition is where an offset starts: from At (unix seconds) until the next transition, LocalTS adds Offset.
type Transition struct {
	At     int64
	Offset int32
}

// transitions is loc's offset table on [0, MaxInstant): the offset at 0, then every change of it, found by walking
// Go's own zone bounds. Zones that differ only in name, abbreviation or whether daylight time is in effect have the
// same offsets and so the same table.
//
// The bounds are exact inside the TZif table. After it, Go evaluates the footer rule per UTC year (time.tzset): a
// year is three spans, and the bounds it returns can lie past the year (a rule hour beyond 24, day 365 of a
// non-leap year) or end it a day early (a leap year's December 31); the next year is computed afresh. So a step
// never crosses a UTC year's end, and where Go gives no bound past the instant, the span lasts to the year's end.
// Go also caches, when it loads a zone, the span holding that moment, and that span wins over the per-year rule; it
// can start in the year before (a footer rule at local midnight, January 1), so a step never crosses its bounds
// either. (The embedded zones' footer rules have no change near a year's end, so their cache agrees with the rule.)
// The table assumes a TZif file's transitions are sorted, as the tz database's are. TestTransitionsMatchLocalTS
// checks the table against LocalTS.
func transitions(loc *time.Location) []Transition {
	cacheStart, cacheEnd := time.Now().In(loc).ZoneBounds()
	var out []Transition
	for at := int64(0); at < MaxInstant; {
		t := time.Unix(at, 0).In(loc)
		_, offset := t.Zone()
		if len(out) == 0 || out[len(out)-1].Offset != int32(offset) { //nolint:gosec // offsets are within ±1 day
			out = append(out, Transition{At: at, Offset: int32(offset)}) //nolint:gosec // as above
		}
		_, end := t.ZoneBounds()
		if end.IsZero() { // the zone lasts forever
			break
		}
		next := end.Unix()
		if yearEnd := time.Date(t.UTC().Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix(); next <= at || next > yearEnd {
			next = yearEnd
		}
		for _, b := range []time.Time{cacheStart, cacheEnd} {
			if !b.IsZero() && b.Unix() > at && b.Unix() < next {
				next = b.Unix()
			}
		}
		at = next
	}
	return out
}
