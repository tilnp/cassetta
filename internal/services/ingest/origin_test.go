package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// listenRows dumps every column of every listen, quoted, so a test can compare stored rows byte for byte.
func listenRows(t *testing.T, db *sqlite.DB) []string {
	t.Helper()
	return sqlStrings(t, db, `SELECT quote(id) || quote(account_id) || quote(listened_at) || quote(recording_msid) ||
		quote(inserted_at) || quote(artist_name) || quote(track_name) || quote(release_name) || quote(release_artist_name) ||
		quote(artist_names) || quote(release_group_mbid) || quote(duration_ms) || quote(origin) || quote(recording_mbid) ||
		quote(release_mbid) || quote(caa_release_mbid) || quote(artist_mbids) || quote(mb_artists) || quote(local_ts) ||
		quote(track_id) || quote(release_id) || quote(credit_id) || quote(excluded) FROM listens ORDER BY id`)
}

func remapped(l listen.Raw) listen.Raw {
	l.Mapping = listen.Mapping{
		RecordingMBID: mbidRec, ReleaseMBID: "rel-2", CAAReleaseMBID: "caa-2", ArtistMBIDs: []string{mbidA},
		MBArtists: []credits.MBArtist{{CreditName: "A", MBID: mbidA}},
	}
	return l
}

// TestImportDuplicateChangesNothing: an export is a snapshot that can be older than what is stored, so its copy of
// a stored listen changes nothing, not even the LB mapping (ADR-0006).
func TestImportDuplicateChangesNothing(t *testing.T) {
	f := newFixture(t)
	l := rawListen(1_700_000_000, "m", "A", "T")
	l.ReleaseName = "R"
	f.ingest(t, 1, listen.OriginAPI, l)
	before := listenRows(t, f.db)
	gen, _ := f.store.DBGeneration(t.Context())
	copyWithNewMapping := remapped(l)
	copyWithNewMapping.TrackName = "Another Title"
	if res := f.ingest(t, 1, listen.OriginExport, copyWithNewMapping); res.Duplicates != 1 || res.Updated != 0 {
		t.Fatalf("Result = %+v", res)
	}
	if after := listenRows(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("an import duplicate changed the stored row:\n%q\n%q", before, after)
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != gen {
		t.Fatal("an import duplicate bumped db_generation")
	}
}

// TestSyncDuplicateWithANewMapping: a sync copy whose LB mapping changed updates the mapping columns and re-resolves
// the listen from its stored submitted columns (ADR-0017); the submitted columns never change.
func TestSyncDuplicateWithANewMapping(t *testing.T) {
	f := newFixture(t)
	l := rawListen(1_700_000_000, "m", "A", "T")
	l.ReleaseName = "R"
	f.ingest(t, 1, listen.OriginExport, l)
	before := sqlStrings(t, f.db, `SELECT id || '|' || artist_name || '|' || track_name || '|' || release_name || '|' ||
		origin || '|' || local_ts || '|' || track_id || '|' || release_id || '|' || credit_id FROM listens`)
	oldCredit := sqlInt(t, f.db, "SELECT credit_id FROM listens")
	gen, _ := f.store.DBGeneration(t.Context())

	sync := remapped(l)
	sync.TrackName = "T (Live)" // a submitted column: never rewritten, never used
	sync.ReleaseName = "Other"
	if res := f.ingest(t, 1, listen.OriginAPI, sync); res.Updated != 1 || res.Inserted != 0 || res.Duplicates != 0 {
		t.Fatalf("Result = %+v", res)
	}
	after := sqlStrings(t, f.db, `SELECT id || '|' || artist_name || '|' || track_name || '|' || release_name || '|' ||
		origin || '|' || local_ts || '|' || track_id || '|' || release_id || '|' || credit_id FROM listens`)
	newCredit := sqlInt(t, f.db, "SELECT credit_id FROM listens")
	if newCredit == oldCredit {
		t.Fatal("the listen kept its credit although LB's list (part of the credit identity) changed")
	}
	if want := []string{replaceLast(before[0], oldCredit, newCredit)}; !slices.Equal(after, want) {
		t.Fatalf("submitted or derived columns changed:\n got %q\nwant %q", after, want)
	}
	got := sqlStrings(t, f.db, `SELECT recording_mbid || '|' || release_mbid || '|' || caa_release_mbid || '|' || artist_mbids || '|' ||
		mb_artists FROM listens`)
	want := []string{mbidRec + `|rel-2|caa-2|["` + mbidA + `"]|[{"artist_credit_name":"A","artist_mbid":"` + mbidA + `","join_phrase":""}]`}
	if !slices.Equal(got, want) {
		t.Fatalf("mapping %q, want %q", got, want)
	}
	if got := sqlStrings(t, f.db, "SELECT kind || ' ' || mbid FROM entity_mbids ORDER BY kind"); !slices.Equal(got,
		[]string{"artist " + mbidA, "track " + mbidRec}) {
		t.Fatalf("entity_mbids %q", got)
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != gen+1 {
		t.Fatalf("generation %d, want %d", g, gen+1)
	}

	rows := listenRows(t, f.db)
	if res := f.ingest(t, 1, listen.OriginAPI, sync); res.Duplicates != 1 || res.Updated != 0 {
		t.Fatalf("an identical sync copy: %+v", res)
	}
	if !slices.Equal(rows, listenRows(t, f.db)) {
		t.Fatal("an identical sync copy changed the row")
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != gen+1 {
		t.Fatal("an identical sync copy bumped db_generation")
	}
}

func replaceLast(row string, from, to int64) string {
	i := len(row) - len(itoa(from))
	return row[:i] + itoa(to)
}
