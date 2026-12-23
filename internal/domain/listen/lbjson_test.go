package listen_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

// exportLine is shaped like a line of a real ListenBrainz export (the M2 scan's key and type census), with made-up
// values.
const exportLine = `{"listened_at": 1678376068.0, "recording_msid": "8f3471b5-7e6a-48da-86a9-c1c07a0f47ae",
 "inserted_at": 1678376070, "track_metadata": {"artist_name": "Artist A feat. B", "track_name": "Song",
 "release_name": "Album", "additional_info": {"duration_ms": 215000, "release_artist_name": "Artist A",
 "submission_client": "a scrobbler", "music_service": "spotify.com", "tracknumber": 3,
 "spotify_artist_ids": ["x", "y"], "origin_url": "https://example.org/t"},
 "mbid_mapping": {"artist_mbids": ["11111111-1111-1111-1111-111111111111"],
  "artists": [{"artist_credit_name": "Artist A", "artist_mbid": "11111111-1111-1111-1111-111111111111",
   "join_phrase": ""}], "caa_id": 123, "caa_release_mbid": "22222222-2222-2222-2222-222222222222",
  "recording_mbid": "33333333-3333-3333-3333-333333333333", "recording_name": "Song",
  "release_mbid": "44444444-4444-4444-4444-444444444444"}}}`

func TestDecodeLBExportLine(t *testing.T) {
	got, err := listen.DecodeLB([]byte(exportLine))
	if err != nil {
		t.Fatal(err)
	}
	want := listen.Raw{
		ListenedAt: json.Number("1678376068.0"), RecordingMSID: "8f3471b5-7e6a-48da-86a9-c1c07a0f47ae",
		InsertedAt: 1678376070, ArtistName: "Artist A feat. B", TrackName: "Song", ReleaseName: "Album",
		ReleaseArtistName: "Artist A", DurationMS: 215000,
		Mapping: listen.Mapping{
			RecordingMBID: "33333333-3333-3333-3333-333333333333", ReleaseMBID: "44444444-4444-4444-4444-444444444444",
			CAAReleaseMBID: "22222222-2222-2222-2222-222222222222",
			ArtistMBIDs:    []string{"11111111-1111-1111-1111-111111111111"},
			MBArtists: []credits.MBArtist{
				{CreditName: "Artist A", MBID: "11111111-1111-1111-1111-111111111111"},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DecodeLB =\n%+v\nwant\n%+v", got, want)
	}
	if ts, reason := listen.Validate(got); reason != listen.Valid || ts != 1678376068 {
		t.Fatalf("Validate = %d %q", ts, reason)
	}
}

func TestDecodeLBKeepsSubmittedValuesAsSent(t *testing.T) {
	got, err := listen.DecodeLB([]byte(`{"listened_at": 1.678376068e9, "recording_msid": " m ",
		"track_metadata": {"artist_name": "  A  ", "track_name": "T\u0301"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.ListenedAt != "1.678376068e9" || got.RecordingMSID != " m " || got.ArtistName != "  A  " ||
		got.TrackName != "T\u0301" {
		t.Fatalf("DecodeLB = %+v", got)
	}
}

// Identity problems are left to Validate, which counts each under its reason (ADR-0006): they are not malformed.
func TestDecodeLBLeavesIdentityRulesToValidate(t *testing.T) {
	cases := map[string]listen.Reason{
		`{"recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`:                              listen.ReasonInvalidListenedAt,
		`{"listened_at": null, "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`:         listen.ReasonInvalidListenedAt,
		`{"listened_at": "1678376068", "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`: listen.ReasonInvalidListenedAt,
		`{"listened_at": [1], "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`:          listen.ReasonInvalidListenedAt,
		`{"listened_at": 1.5, "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`:          listen.ReasonFractional,
		`{"listened_at": 1, "track_metadata": {"artist_name": "A", "track_name": "T"}}`:                                   listen.ReasonMissingMSID,
		`{"listened_at": 1, "recording_msid": null, "track_metadata": {"artist_name": "A", "track_name": "T"}}`:           listen.ReasonMissingMSID,
		`{"listened_at": 1, "recording_msid": "m"}`:                                                                       listen.ReasonBlankArtist,
		`{"listened_at": 1, "recording_msid": "m", "track_metadata": null}`:                                               listen.ReasonBlankArtist,
		`{"listened_at": 1, "recording_msid": "m", "track_metadata": {"artist_name": "A"}}`:                               listen.ReasonBlankTrack,
		`{"listened_at": 1, "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": null}}`:           listen.ReasonBlankTrack,
	}
	for in, want := range cases {
		raw, err := listen.DecodeLB([]byte(in))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if _, got := listen.Validate(raw); got != want {
			t.Errorf("%s: Validate = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeLBInsertedAt(t *testing.T) {
	for in, want := range map[string]int64{
		`1678376070`:     1678376070,
		`1678376070.0`:   1678376070,
		`1678376070.9`:   1678376070, // not identity: whole seconds
		`null`:           0,
		`-5`:             0,
		`253402214400`:   0, // out of listened_at's range: stored as NULL
		`1e400`:          0,
		`0.000000000001`: 0,
	} {
		raw, err := listen.DecodeLB([]byte(`{"listened_at": 1, "recording_msid": "m", "inserted_at": ` + in + `}`))
		if err != nil {
			t.Errorf("inserted_at %s: %v", in, err)
			continue
		}
		if got := listen.InsertedAt(raw.InsertedAt); got != want {
			t.Errorf("inserted_at %s = %d, want %d", in, got, want)
		}
	}
}

// Strict decoding (ADR-0018): anything that is not one listen object of the expected types is malformed. The error
// never quotes the input.
func TestDecodeLBRefusesMalformedInput(t *testing.T) {
	const secret = "s3cr3t-name"
	cases := map[string]string{
		"not JSON":                  `{"listened_at": 1,`,
		"empty":                     ``,
		"null":                      `null`,
		"an array":                  `[{"listened_at": 1}]`,
		"a string":                  `"` + secret + `"`,
		"two values":                `{"listened_at": 1} {"listened_at": 2}`,
		"trailing garbage":          `{"listened_at": 1} x`,
		"duplicate member":          `{"listened_at": 1, "listened_at": 2}`,
		"duplicate nested member":   `{"track_metadata": {"artist_name": "` + secret + `", "artist_name": "B"}}`,
		"duplicate unknown member":  `{"track_metadata": {"additional_info": {"x": 1, "x": 2}}}`,
		"invalid UTF-8":             "{\"track_metadata\": {\"artist_name\": \"" + secret + "\xff\"}}",
		"invalid UTF-8 in a key":    "{\"x\xff\": 1}",
		"lone high surrogate":       `{"track_metadata": {"artist_name": "` + secret + `\ud800"}}`,
		"lone low surrogate":        `{"track_metadata": {"artist_name": "\udc00` + secret + `"}}`,
		"msid not a string":         `{"recording_msid": 5}`,
		"inserted_at a string":      `{"inserted_at": "1678376070"}`,
		"track_metadata a string":   `{"track_metadata": "` + secret + `"}`,
		"artist_name a number":      `{"track_metadata": {"artist_name": 1}}`,
		"track_name an object":      `{"track_metadata": {"track_name": {}}}`,
		"release_name a list":       `{"track_metadata": {"release_name": ["` + secret + `"]}}`,
		"additional_info a list":    `{"track_metadata": {"additional_info": []}}`,
		"mbid_mapping a string":     `{"track_metadata": {"mbid_mapping": "x"}}`,
		"unterminated string":       `{"track_metadata": {"artist_name": "` + secret + `}}`,
		"control character in text": "{\"track_metadata\": {\"artist_name\": \"a\x01b\"}}",
	}
	for name, in := range cases {
		_, err := listen.DecodeLB([]byte(in))
		if !errors.Is(err, listen.ErrMalformed) {
			t.Errorf("%s: err = %v, want ErrMalformed", name, err)
			continue
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "listened_at") {
			t.Errorf("%s: the error quotes the input: %q", name, err)
		}
	}
}

// Member names match exactly: another case is an unknown member, ignored like LB's own unknown members.
func TestDecodeLBMatchesNamesExactly(t *testing.T) {
	raw, err := listen.DecodeLB([]byte(`{"Listened_At": 5, "RECORDING_MSID": "x", "listened_at": 1,
		"recording_msid": "m", "user_name": "someone", "future_field": {"a": [1, 2]},
		"track_metadata": {"Artist_Name": "X", "artist_name": "A", "track_name": "T"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if raw.ListenedAt != "1" || raw.RecordingMSID != "m" || raw.ArtistName != "A" {
		t.Fatalf("DecodeLB = %+v", raw)
	}
}

func TestMalformedIsAReason(t *testing.T) {
	if listen.ReasonMalformed != "malformed" || listen.Reasons[0] != listen.ReasonMalformed {
		t.Fatalf("Reasons = %v: malformed comes first (a line that isn't a listen is checked before identity)",
			listen.Reasons)
	}
}

// decodeInfo decodes a listen whose additional_info is info.
func decodeInfo(t *testing.T, info string) (listen.Raw, error) {
	t.Helper()
	return listen.DecodeLB([]byte(`{"listened_at": 1, "recording_msid": "m", "track_metadata": {"artist_name": "A",
		"track_name": "T", "additional_info": ` + info + `}}`))
}

func TestDecodeLBReleaseArtist(t *testing.T) {
	for info, want := range map[string]string{
		`{"release_artist_name": "X"}`:                                     "X",
		`{"release_artist_name": "X", "release_artist_names": ["Y", "Z"]}`: "X",
		`{"release_artist_names": ["Y", "Z"]}`:                             "Y, Z",
		`{"release_artist_name": null, "release_artist_names": ["Y"]}`:     "Y",
		`{"release_artist_name": "", "release_artist_names": ["Y", "Z"]}`:  "Y, Z",
		// A blank name is a missing one: spaces and invisible characters.
		`{"release_artist_name": " ", "release_artist_names": ["Y", "Z"]}`:       "Y, Z",
		`{"release_artist_name": "\u00a0", "release_artist_names": ["Y", "Z"]}`:  "Y, Z",
		`{"release_artist_name": "\u200b ", "release_artist_names": ["Y", "Z"]}`: "Y, Z",
		`{"release_artist_name": "", "release_artist_names": [" ", "Y"]}`:        "Y",
		`{"release_artist_name": " ", "release_artist_names": ["\u00a0", ""]}`:   " ", // nothing better: as it was sent
		`{"release_artist_name": " "}`:                                           " ",
		`{"release_artist_names": []}`:                                           "",
		`{"release_artist_names": null}`:                                         "",
		`{}`:                                                                     "",
		`null`:                                                                   "",
	} {
		raw, err := decodeInfo(t, info)
		if err != nil {
			t.Errorf("%s: %v", info, err)
			continue
		}
		if raw.ReleaseArtistName != want {
			t.Errorf("%s: ReleaseArtistName = %q, want %q", info, raw.ReleaseArtistName, want)
		}
	}
}

func TestDecodeLBDuration(t *testing.T) {
	for info, want := range map[string]int64{
		`{"duration_ms": 215000}`:                215000,
		`{"duration_ms": 215000.4}`:              215000,
		`{"duration_ms": 1.6}`:                   2,
		`{"duration": 215}`:                      215000,
		`{"duration": 215.5}`:                    215500,
		`{"duration_ms": 1000, "duration": 215}`: 1000, // duration_ms decides when it is sent
		`{"duration_ms": null, "duration": 215}`: 215000,
		`{"duration_ms": 0, "duration": 215}`:    0,
		`{"duration_ms": -1}`:                    0,
		`{"duration_ms": 86400000}`:              86400000,
		`{"duration_ms": 86400001}`:              0,
		`{"duration": 86401}`:                    0,
		`{"duration_ms": 1e400}`:                 0,
		`{"duration_ms": 9223372036854775808}`:   0,
		`{}`:                                     0,
	} {
		raw, err := decodeInfo(t, info)
		if err != nil {
			t.Errorf("%s: %v", info, err)
			continue
		}
		if raw.DurationMS != want {
			t.Errorf("%s: DurationMS = %d, want %d", info, raw.DurationMS, want)
		}
	}
}

func TestDecodeLBSubmitterLists(t *testing.T) {
	raw, err := decodeInfo(t, `{"artist_names": ["A", "B"], "release_group_mbid": "g"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(raw.ArtistNames, []string{"A", "B"}) || raw.ReleaseGroupMBID != "g" {
		t.Fatalf("DecodeLB = %+v", raw)
	}
	for _, info := range []string{`{"artist_names": null}`, `{"artist_names": []}`} {
		raw, err := decodeInfo(t, info)
		if err != nil || raw.ArtistNames != nil {
			t.Errorf("%s: ArtistNames = %#v, %v; want nil", info, raw.ArtistNames, err)
		}
	}
}

// decodeMapping decodes a listen whose mbid_mapping is m.
func decodeMapping(t *testing.T, m string) (listen.Raw, error) {
	t.Helper()
	return listen.DecodeLB([]byte(`{"listened_at": 1, "recording_msid": "m", "track_metadata": {"artist_name": "A",
		"track_name": "T", "mbid_mapping": ` + m + `}}`))
}

func TestDecodeLBMapping(t *testing.T) {
	for _, m := range []string{`null`, `{}`} {
		raw, err := decodeMapping(t, m)
		if err != nil || !reflect.DeepEqual(raw.Mapping, listen.Mapping{}) {
			t.Errorf("%s: Mapping = %+v, %v; want none", m, raw.Mapping, err)
		}
	}
	raw, err := decodeMapping(t, `{"recording_mbid": "r", "release_mbid": null, "caa_release_mbid": null,
		"artist_mbids": ["a1", "a2"], "artists": [{"artist_credit_name": "A", "artist_mbid": "a1", "join_phrase": " & "},
		{"artist_credit_name": "B", "artist_mbid": null, "join_phrase": null, "extra": 1}]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := listen.Mapping{
		RecordingMBID: "r", ArtistMBIDs: []string{"a1", "a2"},
		MBArtists: []credits.MBArtist{{CreditName: "A", MBID: "a1", JoinPhrase: " & "}, {CreditName: "B"}},
	}
	if !reflect.DeepEqual(raw.Mapping, want) {
		t.Fatalf("Mapping = %+v, want %+v", raw.Mapping, want)
	}
}

// A member Raw reads with another type than LB writes makes the line malformed (strict, ADR-0018).
func TestDecodeLBRefusesMistypedMembers(t *testing.T) {
	for _, info := range []string{
		`{"artist_names": "A"}`, `{"artist_names": [1]}`, `{"artist_names": ["A", null]}`, `{"artist_names": {}}`,
		`{"release_artist_name": ["A"]}`, `{"release_artist_names": "A"}`, `{"release_artist_names": [null]}`,
		`{"release_group_mbid": 1}`, `{"duration_ms": "215000"}`, `{"duration_ms": true}`, `{"duration": "215"}`,
		`{"duration": [215]}`,
	} {
		if _, err := decodeInfo(t, info); !errors.Is(err, listen.ErrMalformed) {
			t.Errorf("additional_info %s: err = %v, want ErrMalformed", info, err)
		}
	}
	for _, m := range []string{
		`{"recording_mbid": 1}`, `{"release_mbid": {}}`, `{"caa_release_mbid": true}`, `{"artist_mbids": "a"}`,
		`{"artist_mbids": [null]}`, `{"artist_mbids": [1]}`, `{"artists": {}}`, `{"artists": [null]}`,
		`{"artists": ["A"]}`, `{"artists": [{"artist_credit_name": 1}]}`, `{"artists": [{"artist_mbid": []}]}`,
		`{"artists": [{"join_phrase": 0}]}`,
	} {
		if _, err := decodeMapping(t, m); !errors.Is(err, listen.ErrMalformed) {
			t.Errorf("mbid_mapping %s: err = %v, want ErrMalformed", m, err)
		}
	}
}

// ListenedAtOfLB reads a valid listened_at out of a listen DecodeLB refuses, and nothing else.
func TestListenedAtOfLB(t *testing.T) {
	for in, want := range map[string]int64{
		`{"listened_at": 50, "recording_msid": 7}`:            50,
		`{"listened_at": 50.0, "track_metadata": "x"}`:        50,
		`{"listened_at": "50"}`:                               -1,
		`{"listened_at": 50.5}`:                               -1,
		`{"listened_at": -1}`:                                 -1,
		`{"recording_msid": "a"}`:                             -1,
		`{"listened_at": 50, "listened_at": 60}`:              -1, // a duplicated time is ambiguous
		`{"listened_at": 50, "x": 1, "listened\u005fat": 50}`: -1, // the same name, escaped
		`[50]`: -1,
		`{"listened_at": 50, "additional_info": {"duration_ms": "1"}}`: 50,
		// What DecodeLB refuses elsewhere in the listen, before or after it, doesn't hide it (ADR-0017).
		`{"track_metadata": {"artist_name": "A\ud800"}, "listened_at": 50}`:       50,
		"{\"listened_at\": 50, \"track_metadata\": {\"artist_name\": \"A\xff\"}}": 50,
		"{\"x\xff\": 1, \"listened_at\": 50}":                                     50,
		`{"track_metadata": {"x": 1, "x": 2}, "listened_at": 50}`:                 50,
		`{"x": 1, "x": 2, "listened_at": 50}`:                                     50,
		`{"track_metadata": {"listened_at": 60}, "listened_at": 50}`:              50, // only the listen's own
		`{"listened_at": 50`:    -1, // not JSON
		`{"listened_at": 50} 1`: -1,
	} {
		ts, ok := listen.ListenedAtOfLB([]byte(in))
		if ok != (want >= 0) || ok && ts != want {
			t.Errorf("%s: %d, %v; want %d", in, ts, ok, want)
		}
	}
}

// RecordingMSIDOfLB reads a non-blank string recording_msid out of a listen DecodeLB refuses, and nothing else.
func TestRecordingMSIDOfLB(t *testing.T) {
	for in, want := range map[string]string{
		`{"listened_at": 50, "recording_msid": "m", "track_metadata": "x"}`:                  "m",
		`{"recording_msid": "m", "track_metadata": {"mbid_mapping": {"recording_mbid": 7}}}`: "m",
		`{"recording_msid": 7}`:                          "",
		`{"recording_msid": " "}`:                        "", // blank: no identity (Validate's missing_msid)
		`{"recording_msid": null}`:                       "",
		`{"listened_at": 50}`:                            "",
		`{"recording_msid": "m", "recording_msid": "n"}`: "", // a duplicated msid is ambiguous
		`["m"]`: "",
		// What DecodeLB refuses elsewhere in the listen doesn't hide it; in the msid itself it does, since a mangled msid
		// would be another listen's identity.
		`{"track_metadata": {"artist_name": "A\ud800"}, "recording_msid": "m"}`:         "m",
		"{\"recording_msid\": \"m\", \"track_metadata\": {\"artist_name\": \"A\xff\"}}": "m",
		`{"recording_msid": "m", "track_metadata": {"x": 1, "x": 2}}`:                   "m",
		`{"recording_msid": "m\ud800"}`:                                                 "",
		"{\"recording_msid\": \"m\xff\"}":                                               "",
	} {
		if got := listen.RecordingMSIDOfLB([]byte(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// submitted is a listen whose track_metadata is tm.
func submitted(tm string) []byte {
	return []byte(`{"listened_at": 1, "recording_msid": "m", "track_metadata": ` + tm + `}`)
}

// ListenBrainz refuses a submission over 10,240 bytes (its MAX_LISTEN_SIZE), so no real listen is larger. Only what
// the user submitted counts (question 45): the mapping, which LB adds, does not, nor does how the JSON is written.
func TestDecodeLBRefusesAListenOverTheLimit(t *testing.T) {
	// names is a submitted part without the padding that brings it to a size.
	const names = `{"artist_name":"A","track_name":"T","release_name":"R","additional_info":{"comment":""}}`
	withPad := func(pad string) string { return strings.Replace(names, `""`, `"`+pad+`"`, 1) }
	room := listen.MaxSubmittedBytes - len(names)
	x := func(n int) string { return strings.Repeat("x", n) }
	mapping := `, "mbid_mapping": {"recording_mbid": "` + strings.Repeat("m", 100_000) + `"}}`
	withMapping := func(tm string) string { return strings.TrimSuffix(tm, "}") + mapping }
	spaced := func(tm string) string { return strings.ReplaceAll(tm, `,"`, strings.Repeat(" ", 10_000)+`, "`) }

	if listen.MaxSubmittedBytes != 10_240 {
		t.Fatalf("MaxSubmittedBytes = %d, want LB's 10,240", listen.MaxSubmittedBytes)
	}
	cases := map[string]struct {
		tm   string
		over bool
	}{
		"at the limit":                           {withPad(x(room)), false},
		"one byte over":                          {withPad(x(room + 1)), true},
		"at the limit, a large mapping":          {withMapping(withPad(x(room))), false},
		"one byte over, a large mapping":         {withMapping(withPad(x(room + 1))), true},
		"at the limit, spaces between members":   {spaced(withPad(x(room))), false},
		"one over, spaces between members":       {spaced(withPad(x(room + 1))), true},
		"at the limit, two-byte letters escaped": {withPad(strings.Repeat(`\u00e9`, room/2) + x(room%2)), false},
		"over, two-byte letters escaped":         {withPad(strings.Repeat(`\u00e9`, room/2+1)), true},
		"at the limit, two-byte letters raw":     {withPad(strings.Repeat("\u00e9", room/2) + x(room%2)), false},
		"over, two-byte letters raw":             {withPad(strings.Repeat("\u00e9", room/2+1)), true},
		"a long artist name":                     {`{"artist_name":"` + x(listen.MaxSubmittedBytes) + `"}`, true},
		"a long track name":                      {`{"track_name":"` + x(listen.MaxSubmittedBytes) + `"}`, true},
		"a long release name":                    {`{"release_name":"` + x(listen.MaxSubmittedBytes) + `"}`, true},
		"no submitted member":                    {`{"future":"` + x(listen.MaxSubmittedBytes) + `"}`, false},
		"no track_metadata object":               {`null, "future":"` + x(listen.MaxSubmittedBytes) + `"`, false},
	}
	for name, c := range cases {
		_, err := listen.DecodeLB(submitted(c.tm))
		if !c.over {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.Is(err, listen.ErrOverLimit) || !errors.Is(err, listen.ErrMalformed) {
			t.Errorf("%s: err = %v, want ErrOverLimit, a kind of ErrMalformed", name, err)
			continue
		}
		if strings.Contains(err.Error(), "xxx") {
			t.Errorf("%s: the error quotes the input", name)
		}
	}
}

// Only what is a listen object can be over the limit: a large line that isn't one is malformed for that reason.
func TestDecodeLBLargeAndNotAListen(t *testing.T) {
	_, err := listen.DecodeLB(submitted(`{"artist_name":"` + strings.Repeat("x", listen.MaxSubmittedBytes) + `","track_name":1}`))
	if !errors.Is(err, listen.ErrMalformed) || errors.Is(err, listen.ErrOverLimit) {
		t.Fatalf("err = %v, want ErrMalformed only", err)
	}
}
