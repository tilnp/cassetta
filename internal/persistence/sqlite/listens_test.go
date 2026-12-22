package sqlite_test

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func TestInsertAndFindListen(t *testing.T) {
	db := catalogFixture(t) // account 1, track 1, release 1, credit 1
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	full := persistence.NewListen{
		AccountID: 1, ListenedAt: 200, RecordingMSID: "msid", InsertedAt: 201, ArtistName: "A", TrackName: "T",
		ReleaseName: "R", ReleaseArtistName: "RA", ArtistNames: `["A"]`, ReleaseGroupMBID: "rg", DurationMS: 1000,
		Origin: listen.OriginAPI, LocalTS: 3800, TrackID: 1, ReleaseID: 1, CreditID: 1,
		Mapping: persistence.MappingColumns{
			RecordingMBID: "rec", ReleaseMBID: "rel", CAAReleaseMBID: "caa", ArtistMBIDs: `["a"]`, MBArtists: `[{}]`,
		},
	}
	bare := persistence.NewListen{
		AccountID: 1, ListenedAt: 300, RecordingMSID: "msid", ArtistName: "A", TrackName: "T",
		Origin: listen.OriginExport, LocalTS: 300, TrackID: 1, CreditID: 1,
	}
	inTx(t, s, func(tx persistence.Tx) {
		if _, found, err := tx.FindListen(t.Context(), 1, 200, "msid"); err != nil || found {
			t.Fatalf("FindListen before the insert: %v %v", found, err)
		}
		id, err := tx.InsertListen(t.Context(), full)
		if err != nil {
			t.Fatal(err)
		}
		got, found, err := tx.FindListen(t.Context(), 1, 200, "msid")
		if err != nil || !found || got.ID != id || got.Mapping != full.Mapping {
			t.Fatalf("FindListen = %+v %v %v", got, found, err)
		}
		if _, err := tx.InsertListen(t.Context(), bare); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.InsertListen(t.Context(), full); err == nil {
			t.Fatal("a second copy of a listen was inserted")
		}
		if got, _, _ := tx.FindListen(t.Context(), 1, 300, "msid"); got.Mapping != (persistence.MappingColumns{}) {
			t.Fatalf("NULL mapping columns read back as %+v", got.Mapping)
		}
	})
	got := queryStrings(t, db, `SELECT quote(inserted_at) || quote(release_name) || quote(release_artist_name) ||
		quote(artist_names) || quote(release_group_mbid) || quote(duration_ms) || quote(recording_mbid) ||
		quote(release_mbid) || quote(caa_release_mbid) || quote(artist_mbids) || quote(mb_artists) || quote(release_id) ||
		' ' || origin || ' ' || local_ts || ' ' || excluded
		FROM listens WHERE listened_at IN (200, 300) ORDER BY listened_at`)
	want := []string{
		`201'R''RA''["A"]''rg'1000'rec''rel''caa''["a"]''[{}]'1 api 3800 0`,
		`NULLNULLNULLNULLNULLNULLNULLNULLNULLNULLNULLNULL export 300 0`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("stored columns:\n got %q\nwant %q", got, want)
	}
}

func TestSettingAndOverridesInTx(t *testing.T) {
	db := migrated(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, `INSERT INTO credit_split_overrides (raw_name, names) VALUES ('A & B', '["A","B"]'), ('C', '["C"]')`)
	inTx(t, s, func(tx persistence.Tx) {
		if _, err := tx.Setting(t.Context(), "timezone"); !errors.Is(err, errs.ErrNotFound) {
			t.Fatalf("an unset setting: %v", err)
		}
		o, err := tx.CreditOverrides(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		want := map[string][]string{"A & B": {"A", "B"}, "C": {"C"}}
		if !maps.EqualFunc(o, want, slices.Equal) {
			t.Fatalf("overrides %v, want %v", o, want)
		}
	})
	exec(t, db, `INSERT INTO credit_split_overrides (raw_name, names) VALUES ('D', 'not json')`)
	if err := s.Write(t.Context(), func(tx persistence.Tx) error {
		_, err := tx.CreditOverrides(t.Context())
		return err
	}); err == nil {
		t.Fatal("a malformed override was read")
	}
	exec(t, db, `DELETE FROM credit_split_overrides`, `INSERT INTO settings (key, value) VALUES ('timezone', '"UTC"')`)
	inTx(t, s, func(tx persistence.Tx) {
		v, err := tx.Setting(t.Context(), "timezone")
		var tz string
		if err != nil || json.Unmarshal(v, &tz) != nil || tz != "UTC" {
			t.Fatalf("Setting = %s, %v", v, err)
		}
	})
}

func TestReresolveKeepsTheSubmittedColumns(t *testing.T) {
	db := catalogFixture(t) // listen 1: account 1, track 1, release 1, credit 1
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, `INSERT INTO tracks (id, artist_id, title, created_at) VALUES (2, 2, 'U', 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'B', 2, 'B')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 2, 'B')`)
	before := queryStrings(t, db, `SELECT artist_name || track_name || listened_at || recording_msid || origin || local_ts FROM listens WHERE id = 1`)
	inTx(t, s, func(tx persistence.Tx) {
		sub, err := tx.ListenSubmitted(t.Context(), 1)
		if err != nil || sub.ArtistName != "A, B" || sub.TrackName != "T" || sub.ReleaseName != "" ||
			sub.Resolution != (persistence.Resolution{TrackID: 1, ReleaseID: 1, CreditID: 1}) {
			t.Fatalf("ListenSubmitted = %+v, %v", sub, err)
		}
		if err := tx.Reresolve(t.Context(), 1, persistence.MappingColumns{RecordingMBID: "rec", MBArtists: `[{}]`},
			persistence.Resolution{TrackID: 2, CreditID: 2}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ListenSubmitted(t.Context(), 99); !errors.Is(err, errs.ErrNotFound) {
			t.Fatalf("a missing listen: %v", err)
		}
	})
	if after := queryStrings(t, db, `SELECT artist_name || track_name || listened_at || recording_msid || origin || local_ts FROM listens WHERE id = 1`); !slices.Equal(before, after) {
		t.Fatalf("submitted columns changed: %q → %q", before, after)
	}
	got := queryStrings(t, db, `SELECT quote(recording_mbid) || quote(release_mbid) || quote(mb_artists) || quote(track_id) || quote(release_id) || quote(credit_id) FROM listens WHERE id = 1`)
	if want := []string{`'rec'NULL'[{}]'2NULL2`}; !slices.Equal(got, want) {
		t.Fatalf("after Reresolve %q, want %q", got, want)
	}
}

// TestRecomputeExcluded: bit 2 follows the track's, the release's and every credited artist's visibility; bit 1
// (excluded by hand) stays; listens not named are untouched (ADR-0012).
func TestRecomputeExcluded(t *testing.T) {
	db := catalogFixture(t) // listens 1 (account 1) and 2 (account 2): track 1, release 1, credit 1 (artists 1, 2)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (2, 2, 'U', 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'B', 2, 'B')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 2, 'B')`,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		   track_id, release_id, credit_id, excluded) VALUES
		   (3, 1, 300, 'm', 'B', 'U', 'api', 300, 2, NULL, 2, 1),
		   (4, 1, 400, 'm', 'B', 'U', 'api', 400, 2, NULL, 2, 2)`)
	recompute := func(ids ...int64) {
		t.Helper()
		inTx(t, s, func(tx persistence.Tx) {
			if err := tx.RecomputeExcluded(t.Context(), ids); err != nil {
				t.Fatal(err)
			}
		})
	}
	bits := func() []string { return queryStrings(t, db, "SELECT id || ':' || excluded FROM listens ORDER BY id") }
	recompute(1, 3, 4)
	if got, want := bits(), []string{"1:0", "2:0", "3:1", "4:0"}; !slices.Equal(got, want) {
		t.Fatalf("nothing excluded: %q, want %q", got, want)
	}
	for _, c := range []struct {
		visibility string
		want       []string
	}{
		{"UPDATE tracks SET visibility = 2 WHERE id = 1", []string{"1:2", "2:0", "3:1", "4:0"}},
		{"UPDATE tracks SET visibility = 1 WHERE id = 1", []string{"1:0", "2:0", "3:1", "4:0"}}, // hidden is not excluded
		{"UPDATE releases SET visibility = 2 WHERE id = 1", []string{"1:2", "2:0", "3:1", "4:0"}},
		{"UPDATE releases SET visibility = 0", []string{"1:0", "2:0", "3:1", "4:0"}},
		{"UPDATE artists SET visibility = 2 WHERE id = 2", []string{"1:2", "2:0", "3:3", "4:2"}}, // the credit's second artist
	} {
		exec(t, db, c.visibility)
		recompute(1, 3, 4)
		if got := bits(); !slices.Equal(got, c.want) {
			t.Fatalf("after %q: %q, want %q", c.visibility, got, c.want)
		}
	}
	recompute() // no ids: nothing to do
}

// TestEachReleaseInput: the distinct stored inputs of a release's listens, of every account, until fn has enough or fails.
func TestEachReleaseInput(t *testing.T) {
	db := catalogFixture(t) // listens 1 (account 1) and 2 (account 2) of release 1, both 'A, B' / 'T'
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`UPDATE listens SET release_name = 'R', release_artist_name = 'VA'`,
		`UPDATE listens SET mb_artists = '[]' WHERE id = 2`,
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, release_name,
		   origin, local_ts, track_id, release_id, credit_id) VALUES (1, 200, 'm', 'A, B', 'T', 'R', 'api', 200, 1, 1, 1)`)
	inTx(t, s, func(tx persistence.Tx) {
		read := func(release int64, enough int, fail error) ([]persistence.ReleaseInput, error) {
			var got []persistence.ReleaseInput
			err := tx.EachReleaseInput(t.Context(), release, func(in persistence.ReleaseInput) (bool, error) {
				got = append(got, in)
				return len(got) < enough, fail
			})
			slices.SortFunc(got, func(a, b persistence.ReleaseInput) int {
				return cmp.Or(cmp.Compare(a.ReleaseArtistName, b.ReleaseArtistName), cmp.Compare(a.MBArtists, b.MBArtists))
			})
			return got, err
		}
		got, err := read(1, 99, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []persistence.ReleaseInput{
			{ArtistName: "A, B", TrackName: "T", ReleaseName: "R"},
			{ArtistName: "A, B", TrackName: "T", ReleaseName: "R", ReleaseArtistName: "VA"},
			{ArtistName: "A, B", TrackName: "T", ReleaseName: "R", ReleaseArtistName: "VA", MBArtists: "[]"},
		}
		if !slices.Equal(got, want) {
			t.Fatalf("inputs %+v\nwant %+v", got, want)
		}
		if got, err := read(99, 99, nil); err != nil || len(got) != 0 {
			t.Fatalf("an unknown release: %+v, %v", got, err)
		}
		if got, err := read(1, 1, nil); err != nil || len(got) != 1 {
			t.Fatalf("fn had enough after one: %d, %v", len(got), err)
		}
		fail := errors.New("fn failed")
		if got, err := read(1, 99, fail); !errors.Is(err, fail) || len(got) != 1 {
			t.Fatalf("fn failed on the first: %d, %v", len(got), err)
		}
		if _, err := tx.SetCompilation(t.Context(), 1, true); err != nil { // the connection is free again
			t.Fatal(err)
		}
	})
}
