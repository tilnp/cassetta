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
