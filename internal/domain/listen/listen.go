// Package listen is a raw listen as a source delivers it, and the identity rules a listen must meet to be stored
// (ADR-0006): a recording msid, an integral listened_at in range, and non-blank artist and track names.
package listen

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Origin is where a batch of listens came from (ADR-0006, ADR-0017).
type Origin string

// Origins, as stored in listens.origin.
const (
	OriginAPI    Origin = "api"    // a sync: a duplicate may update the stored listen's LB mapping columns
	OriginExport Origin = "export" // an import: a duplicate changes nothing
)

// Raw is one listen as a source delivered it: its submitted and LB mapping columns (docs/schema.md). An absent
// text field is "", an absent number 0; ingest stores both as NULL.
type Raw struct {
	// Submitted: written once at insert, never rewritten.
	ListenedAt        json.Number // as sent: must be integral (N or N.0) and in range, see Validate
	RecordingMSID     string
	InsertedAt        int64
	ArtistName        string
	TrackName         string
	ReleaseName       string
	ReleaseArtistName string   // release_artist_name, or release_artist_names joined with ", " when only the list was sent
	ArtistNames       []string // additional_info.artist_names, the submitter's list
	ReleaseGroupMBID  string
	DurationMS        int64
	// Mapping is the LB mapping: only a sync updates it, then the listen is re-resolved (ADR-0017).
	Mapping Mapping
}

// Mapping holds the LB mapping columns, from track_metadata.mbid_mapping.
type Mapping struct {
	RecordingMBID  string
	ReleaseMBID    string
	CAAReleaseMBID string
	ArtistMBIDs    []string
	MBArtists      []credits.MBArtist
}

// Reason is why a listen is rejected; the codes are stored in the import and sync reports (counts per reason).
type Reason string

// Rejection reasons (ADR-0006). Valid is the empty reason.
const (
	Valid                   Reason = ""
	ReasonMalformed         Reason = "malformed" // not a listen object of the expected types (DecodeLB)
	ReasonMissingMSID       Reason = "missing_msid"
	ReasonFractional        Reason = "fractional_listened_at"
	ReasonInvalidListenedAt Reason = "invalid_listened_at" // absent, not a JSON number, or out of range
	ReasonBlankArtist       Reason = "blank_artist_name"
	ReasonBlankTrack        Reason = "blank_track_name"
)

// Reasons lists every rejection reason, in report order.
var Reasons = []Reason{
	ReasonMalformed, ReasonMissingMSID, ReasonFractional, ReasonInvalidListenedAt, ReasonBlankArtist, ReasonBlankTrack,
}

// MaxListenedAt bounds listened_at (exclusive): 9999-12-31T00:00:00Z. SQLite's date functions end at year 9999
// (ADR-0014), and a local_ts up to 14 hours later must stay inside it; LocalTS can't overflow either.
const MaxListenedAt = 253402214400

// MaxDurationMS bounds duration_ms (inclusive): 24 hours. A track can't be longer; a sum over 1M listens stays far
// from overflowing.
const MaxDurationMS = 24 * 60 * 60 * 1000

// DurationMS is a duration_ms as stored: ms when it is in (0, MaxDurationMS], else 0, which ingest stores as NULL
// (unknown): an absurd value must not overflow or lower a sum of listening time.
func DurationMS(ms int64) int64 {
	if ms <= 0 || ms > MaxDurationMS {
		return 0
	}
	return ms
}

// InsertedAt is an inserted_at as stored: ts when it is in [0, MaxListenedAt) like listened_at, else 0 (NULL).
func InsertedAt(ts int64) int64 {
	if ts < 0 || ts >= MaxListenedAt {
		return 0
	}
	return ts
}

// Validate checks a listen's identity (ADR-0006) and returns its listened_at, or the reason it is rejected:
// first the msid, then listened_at, then the artist and track names (blank after the identity fold).
func Validate(r Raw) (int64, Reason) {
	if strings.TrimSpace(r.RecordingMSID) == "" {
		return 0, ReasonMissingMSID
	}
	ts, reason := ListenedAt(r.ListenedAt)
	if reason != Valid {
		return 0, reason
	}
	if keys.Fold(r.ArtistName) == "" {
		return 0, ReasonBlankArtist
	}
	if keys.Fold(r.TrackName) == "" {
		return 0, ReasonBlankTrack
	}
	return ts, Valid
}

// maxDigits is the number of decimal digits of MaxListenedAt: a longer integer is out of range.
var maxDigits = len(strconv.Itoa(MaxListenedAt))

// ListenedAt parses a JSON number exactly: an integral value in [0, MaxListenedAt) is valid ("1678376068.0" and
// "1.678376068e9" too), any other value with a fraction is ReasonFractional, anything else (not a JSON number,
// negative, too large) ReasonInvalidListenedAt. The work is bounded by the literal's length, whatever its exponent.
func ListenedAt(n json.Number) (int64, Reason) {
	neg, intPart, frac, exp, ok := parseJSONNumber(string(n))
	if !ok {
		return 0, ReasonInvalidListenedAt
	}
	digits := strings.TrimLeft(intPart+frac, "0")
	if digits == "" {
		return 0, Valid // zero, whatever its sign and exponent
	}
	// value = digits × 10^scale, with digits free of trailing zeros.
	trimmed := strings.TrimRight(digits, "0")
	scale := exp - int64(len(frac)) + int64(len(digits)-len(trimmed))
	if scale < 0 {
		return 0, ReasonFractional
	}
	if neg || int64(len(trimmed))+scale > int64(maxDigits) {
		return 0, ReasonInvalidListenedAt
	}
	v, err := strconv.ParseInt(trimmed+strings.Repeat("0", int(scale)), 10, 64)
	if err != nil || v >= MaxListenedAt {
		return 0, ReasonInvalidListenedAt
	}
	return v, Valid
}

// maxExp saturates an exponent. It exceeds the digit count of any literal that fits in memory, so the scale
// (exponent minus fraction digits plus trailing zeros) keeps its sign and stays far from overflow: past it, any
// non-zero value is out of range or fractional anyway.
const maxExp = 1 << 59

// parseJSONNumber splits s by the JSON number grammar (RFC 8259): -?(0|[1-9][0-9]*)(.[0-9]+)?([eE][+-]?[0-9]+)?
func parseJSONNumber(s string) (neg bool, intPart, frac string, exp int64, ok bool) {
	i := 0
	if i < len(s) && s[i] == '-' {
		neg = true
		i++
	}
	start := i
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	intPart = s[start:i]
	if intPart == "" || len(intPart) > 1 && intPart[0] == '0' {
		return false, "", "", 0, false
	}
	if i < len(s) && s[i] == '.' {
		i++
		start = i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		frac = s[start:i]
		if frac == "" {
			return false, "", "", 0, false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		expNeg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			expNeg = s[i] == '-'
			i++
		}
		start = i
		for i < len(s) && isDigit(s[i]) {
			if exp < maxExp { // exp*10+9 stays below MaxInt64
				exp = exp*10 + int64(s[i]-'0')
			}
			i++
		}
		if i == start {
			return false, "", "", 0, false
		}
		exp = min(exp, maxExp)
		if expNeg {
			exp = -exp
		}
	}
	return neg, intPart, frac, exp, i == len(s)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
