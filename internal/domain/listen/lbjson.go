package listen

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
)

// ErrMalformed means the input is not one ListenBrainz listen object of the expected types. It never quotes the
// input: a decoder's own error text would (ADR-0020).
var ErrMalformed = errors.New("listen: not a ListenBrainz listen object of the expected types")

// MaxSubmittedBytes bounds what a user submitted of a listen (submittedBytes): ListenBrainz's MAX_LISTEN_SIZE, over
// which it refuses a submission, so no listen it holds is larger (ADR-0018).
const MaxSubmittedBytes = 10_240

// ErrOverLimit means a listen object of the expected types whose submitted part is over MaxSubmittedBytes. It is a
// kind of ErrMalformed: the listen is skipped and counted as one.
var ErrOverLimit = fmt.Errorf("%w: its submitted part is over %d bytes", ErrMalformed, MaxSubmittedBytes)

// lbListen is a ListenBrainz listen as an export line and the API write it. Only the members Raw needs are named;
// any other member is skipped (LB adds members over time, and additional_info is free-form).
type lbListen struct {
	ListenedAt    jsontext.Value   `json:"listened_at"`
	InsertedAt    jsontext.Value   `json:"inserted_at"`
	RecordingMSID string           `json:"recording_msid"`
	TrackMetadata *lbTrackMetadata `json:"track_metadata"`
}

type lbTrackMetadata struct {
	ArtistName     string            `json:"artist_name"`
	TrackName      string            `json:"track_name"`
	ReleaseName    string            `json:"release_name"`
	AdditionalInfo *lbAdditionalInfo `json:"additional_info"`
	MBIDMapping    *lbMBIDMapping    `json:"mbid_mapping"`
}

type lbAdditionalInfo struct {
	ArtistNames        []*string      `json:"artist_names"`
	ReleaseArtistName  string         `json:"release_artist_name"`
	ReleaseArtistNames []*string      `json:"release_artist_names"`
	ReleaseGroupMBID   string         `json:"release_group_mbid"`
	DurationMS         jsontext.Value `json:"duration_ms"`
	Duration           jsontext.Value `json:"duration"`
}

type lbMBIDMapping struct {
	RecordingMBID  string              `json:"recording_mbid"`
	ReleaseMBID    string              `json:"release_mbid"`
	CAAReleaseMBID string              `json:"caa_release_mbid"`
	ArtistMBIDs    []*string           `json:"artist_mbids"`
	Artists        []*credits.MBArtist `json:"artists"`
}

// DecodeLB decodes one ListenBrainz listen object (a line of an export's listens/*.jsonl; a listen of the API) into
// a Raw, strictly (ADR-0018): the input must be exactly one JSON object in valid UTF-8 without a lone surrogate or a
// duplicate member name, member names match exactly, and each member Raw reads has its expected type (null reads as
// absent). Anything else is ErrMalformed, and ErrOverLimit when only its size is wrong. The identity rules are Validate's: a listened_at that is absent or not a
// number is passed on as absent, to be rejected under its own reason (ADR-0006). Values are kept as sent.
func DecodeLB(data []byte) (Raw, error) {
	if jsontext.Value(bytes.TrimLeft(data, " \t\r\n")).Kind() != '{' {
		return Raw{}, ErrMalformed
	}
	var l lbListen
	if err := jsonv2.Unmarshal(data, &l); err != nil {
		return Raw{}, ErrMalformed // its text quotes the input
	}
	insertedAt, ok := wholeSeconds(l.InsertedAt)
	if !ok {
		return Raw{}, ErrMalformed
	}
	r := Raw{RecordingMSID: l.RecordingMSID, InsertedAt: insertedAt}
	if l.ListenedAt.Kind() == '0' {
		r.ListenedAt = json.Number(l.ListenedAt)
	}
	if tm := l.TrackMetadata; tm != nil {
		r.ArtistName, r.TrackName, r.ReleaseName = tm.ArtistName, tm.TrackName, tm.ReleaseName
		if err := tm.AdditionalInfo.apply(&r); err != nil {
			return Raw{}, err
		}
		if err := tm.MBIDMapping.apply(&r.Mapping); err != nil {
			return Raw{}, err
		}
	}
	// Compact JSON is never longer than the line it comes from: a line within the limit isn't measured.
	if len(data) > MaxSubmittedBytes && submittedBytes(data) > MaxSubmittedBytes {
		return Raw{}, ErrOverLimit
	}
	return r, nil
}

// submittedBytes is the size of what a user submitted of a valid listen object: its track_metadata as compact JSON
// with only the names and additional_info. mbid_mapping and other members are LB's own. Strings are measured without
// optional escapes: an export writes a letter as it is where the API may escape it, and both must measure the same.
func submittedBytes(data []byte) int {
	var l struct {
		TrackMetadata struct {
			ArtistName     jsontext.Value `json:"artist_name,omitzero"`
			TrackName      jsontext.Value `json:"track_name,omitzero"`
			ReleaseName    jsontext.Value `json:"release_name,omitzero"`
			AdditionalInfo jsontext.Value `json:"additional_info,omitzero"`
		} `json:"track_metadata"`
	}
	if jsonv2.Unmarshal(data, &l) != nil {
		return 0 // never reached: DecodeLB decoded it
	}
	b, err := jsonv2.Marshal(l.TrackMetadata)
	if err != nil {
		return 0 // never reached: each member is a valid JSON value
	}
	return len(b)
}

// ListenedAtOfLB reads only the listened_at of a listen object, for one DecodeLB refuses: its time when that is
// valid (ListenedAt), else false. A walk pages by it (ADR-0017); the listen stays malformed.
func ListenedAtOfLB(data []byte) (int64, bool) {
	v, ok := memberOf(data, "listened_at")
	if !ok || v.Kind() != '0' {
		return 0, false
	}
	ts, reason := ListenedAt(json.Number(v))
	return ts, reason == Valid
}

// RecordingMSIDOfLB reads only the recording_msid of a listen object, for one DecodeLB refuses: the msid when it is a
// string that isn't blank (Validate's rule), else "". With ListenedAtOfLB it is the malformed listen's identity
// (ADR-0006), which a walk deduplicates it by, since LB may send its bytes changed (ADR-0017).
func RecordingMSIDOfLB(data []byte) string {
	v, ok := memberOf(data, "recording_msid")
	if !ok || v.Kind() != '"' {
		return ""
	}
	var msid string // strictly: a string with invalid UTF-8 or a lone surrogate would become another msid
	if jsonv2.Unmarshal(v, &msid) != nil || strings.TrimSpace(msid) == "" {
		return ""
	}
	return msid
}

// memberOf returns the member name of the JSON object data, as sent. What DecodeLB refuses elsewhere in the object
// (invalid UTF-8, a lone surrogate, a duplicate member) doesn't hide it; data that isn't one JSON object does, and so
// does name occurring twice: which of the two counts is unknown.
func memberOf(data []byte, name string) (jsontext.Value, bool) {
	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return nil, false
	}
	var found jsontext.Value
	for dec.PeekKind() == '"' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, false
		}
		match := tok.String() == name
		v, err := dec.ReadValue()
		if err != nil || match && found != nil {
			return nil, false
		}
		if match {
			found = v.Clone() // v is valid only until the next read
		}
	}
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '}' {
		return nil, false
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return found, found != nil
}

// blank is resolve.Blank: only spaces and invisible characters, which name no one.
func blank(name string) bool { return keys.Fold(name) == "" }

func (a *lbAdditionalInfo) apply(r *Raw) error {
	if a == nil {
		return nil
	}
	var ok bool
	if r.ArtistNames, ok = stringList(a.ArtistNames); !ok {
		return ErrMalformed
	}
	releaseArtists, ok := stringList(a.ReleaseArtistNames)
	if !ok {
		return ErrMalformed
	}
	r.ReleaseArtistName = a.ReleaseArtistName
	if blank(r.ReleaseArtistName) {
		if names := slices.DeleteFunc(releaseArtists, blank); len(names) > 0 {
			r.ReleaseArtistName = strings.Join(names, ", ")
		}
	}
	r.ReleaseGroupMBID = a.ReleaseGroupMBID
	ms, okMS := number(a.DurationMS)
	s, okS := number(a.Duration)
	if !okMS || !okS {
		return ErrMalformed
	}
	if math.IsNaN(ms) { // duration_ms decides when it is sent, else duration in seconds
		ms = s * 1000
	}
	r.DurationMS = durationMS(ms)
	return nil
}

func (m *lbMBIDMapping) apply(out *Mapping) error {
	if m == nil {
		return nil
	}
	mbids, ok := stringList(m.ArtistMBIDs)
	if !ok {
		return ErrMalformed
	}
	var artists []credits.MBArtist
	for _, a := range m.Artists {
		if a == nil {
			return ErrMalformed
		}
		artists = append(artists, *a)
	}
	*out = Mapping{
		RecordingMBID: m.RecordingMBID, ReleaseMBID: m.ReleaseMBID, CAAReleaseMBID: m.CAAReleaseMBID,
		ArtistMBIDs: mbids, MBArtists: artists,
	}
	return nil
}

// stringList reads a list of strings: absent and null are nil; a null element is not a string.
func stringList(list []*string) ([]string, bool) {
	if len(list) == 0 {
		return nil, true
	}
	out := make([]string, len(list))
	for i, s := range list {
		if s == nil {
			return nil, false
		}
		out[i] = *s
	}
	return out, true
}

// number reads an optional JSON number: absent and null are NaN, another type is not ok. A number too large for a
// float64 is infinite.
func number(v jsontext.Value) (float64, bool) {
	switch v.Kind() {
	case 0, 'n': // absent, null
		return math.NaN(), true
	case '0':
		f, err := strconv.ParseFloat(string(v), 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return 0, false // never reached: the decoder checked the literal
		}
		return f, true
	default:
		return 0, false
	}
}

// wholeSeconds reads an optional timestamp that isn't identity (inserted_at) in whole seconds: 0 when absent, null,
// fractional below a second, or outside listened_at's range (InsertedAt stores those as NULL).
func wholeSeconds(v jsontext.Value) (int64, bool) {
	f, ok := number(v)
	if !ok {
		return 0, false
	}
	if !(f >= 0 && f < MaxListenedAt) { // NaN and ±Inf too
		return 0, true
	}
	return int64(f), true
}

// durationMS is a duration in milliseconds as Raw holds it: rounded, 0 when absent or outside (0, MaxDurationMS].
func durationMS(ms float64) int64 {
	if !(ms > 0 && ms <= MaxDurationMS) {
		return 0
	}
	return int64(math.Round(ms))
}
