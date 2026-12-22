package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

func names(t *testing.T, f fixture) []string {
	t.Helper()
	return sqlStrings(t, f.db, `SELECT 'artist ' || name FROM artists UNION ALL SELECT 'track ' || title FROM tracks
		UNION ALL SELECT 'release ' || title FROM releases ORDER BY 1`)
}

func withRelease(l listen.Raw, release, releaseArtist string) listen.Raw {
	l.ReleaseName, l.ReleaseArtistName = release, releaseArtist
	return l
}

// TestDisplayNameMostPlayed: the display name is the most-played spelling (ADR-0010), across batches.
func TestDisplayNameMostPlayed(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(1, "a", "Röyksopp", "Eple"), "Melody A.M.", ""),
		withRelease(rawListen(2, "b", "Röyksopp", "Eple"), "Melody A.M.", ""))
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(3, "c", "RÖYKSOPP", "EPLE"), "MELODY A.M.", ""),
		withRelease(rawListen(4, "d", "RÖYKSOPP", "EPLE"), "MELODY A.M.", ""))
	if got, want := names(t, f), []string{"artist Röyksopp", "release Melody A.M.", "track Eple"}; !slices.Equal(got, want) {
		t.Fatalf("2 vs 2 plays: %q, want the spelling heard first %q", got, want)
	}
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(5, "e", "RÖYKSOPP", "EPLE"), "MELODY A.M.", ""))
	if got, want := names(t, f), []string{"artist RÖYKSOPP", "release MELODY A.M.", "track EPLE"}; !slices.Equal(got, want) {
		t.Fatalf("3 vs 2 plays: %q, want %q", got, want)
	}
}

// TestDisplayNameTieIndependentOfOrder: on a tie the spelling heard first wins, whatever order the listens were
// ingested in, so an incremental database and a rebuild name an entity alike (ADR-0028).
func TestDisplayNameTieIndependentOfOrder(t *testing.T) {
	early := rawListen(100, "a", "Daft Punk", "One More Time")
	late := rawListen(200, "b", "DAFT PUNK", "ONE MORE TIME")
	sameTime := rawListen(100, "c", "daft punk", "one more time")
	for _, order := range [][]listen.Raw{{early, late}, {late, early}} {
		f := newFixture(t)
		for _, l := range order {
			f.ingest(t, 1, listen.OriginExport, l)
		}
		if got, want := names(t, f), []string{"artist Daft Punk", "track One More Time"}; !slices.Equal(got, want) {
			t.Fatalf("order %v: %q, want %q", order[0].ArtistName, got, want)
		}
	}
	for _, batch := range [][]listen.Raw{{early, sameTime}, {sameTime, early}} {
		f := newFixture(t)
		f.ingest(t, 1, listen.OriginExport, batch...)
		if got, want := names(t, f), []string{"artist Daft Punk", "track One More Time"}; !slices.Equal(got, want) {
			t.Fatalf("heard at the same second: %q, want the byte-wise first %q", got, want)
		}
	}
}

func TestDisplayNameLockedNeverChanges(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "Muse", "Uprising"))
	sqlExec(t, f.db, "UPDATE artists SET name = 'MUSE (UK)', name_locked = 1", "UPDATE tracks SET title = 'Up', title_locked = 1")
	f.ingest(t, 1, listen.OriginExport, rawListen(2, "b", "muse", "uprising"), rawListen(3, "c", "muse", "uprising"))
	if got, want := names(t, f), []string{"artist MUSE (UK)", "track Up"}; !slices.Equal(got, want) {
		t.Fatalf("%q, want the locked names %q", got, want)
	}
}

// TestDisplayNameAlbumArtistOnly: an artist credited nowhere is named by the first artist of its releases'
// release artist strings.
func TestDisplayNameAlbumArtistOnly(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(1, "a", "X", "T"), "Hits", "Various Artists, Y"))
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(2, "b", "X", "T"), "Hits", "VARIOUS ARTISTS"),
		withRelease(rawListen(3, "c", "X", "U"), "Hits", "VARIOUS ARTISTS • Z"))
	got := sqlStrings(t, f.db, "SELECT a.name FROM releases r JOIN artists a ON a.id = r.artist_id")
	if want := []string{"VARIOUS ARTISTS"}; !slices.Equal(got, want) {
		t.Fatalf("album artist %q, want %q (2 plays across two strings beat 1)", got, want)
	}
	// A credited artist keeps its credited spelling whatever its releases say.
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(4, "d", "Y", "V"), "Solo", "y"),
		withRelease(rawListen(5, "e", "Y", "V"), "Solo", "y"))
	if got := sqlStrings(t, f.db, "SELECT name FROM artists WHERE name IN ('Y', 'y')"); !slices.Equal(got, []string{"Y"}) {
		t.Fatalf("credited artist named %q, want Y", got)
	}
}

// TestDisplayNameAlbumArtistSkipsBlank: a release artist string that folds to nothing (spaces, format characters) falls
// back to the primary artist in resolution, so it lends the album artist no spelling, however often it is played.
func TestDisplayNameAlbumArtistSkipsBlank(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(1, "a", "A", "T"), "R", "V, Y"))
	copies(t, f.db, 3, map[string]string{"release_artist_name": "'  '"})
	copies(t, f.db, 6, map[string]string{"release_artist_name": "char(8203, 8288)", "recording_msid": "'fmt' || n"})
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(100, "b", "A", "T"), "R", "v"),
		withRelease(rawListen(101, "c", "A", "T"), "R", "v & w"), withRelease(rawListen(102, "d", "A", "T"), "R", "v, w"))
	got := sqlStrings(t, f.db, "SELECT a.name FROM releases r JOIN artists a ON a.id = r.artist_id WHERE a.name LIKE 'v'")
	if want := []string{"v"}; !slices.Equal(got, want) {
		t.Fatalf("album artist %q, want %q", got, want)
	}
}

// TestFormatOnlyReleaseFields: ingest stores no artist or release keyed "" for release fields of format characters.
func TestFormatOnlyReleaseFields(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, withRelease(rawListen(1, "a", "A", "T"), "\u2060", "B"),
		withRelease(rawListen(2, "b", "A", "T"), "Album", "\u200b"))
	if n := sqlInt(t, f.db, "SELECT count(*) FROM artist_keys WHERE key = ''") +
		sqlInt(t, f.db, "SELECT count(*) FROM release_keys WHERE key = ''"); n != 0 {
		t.Fatalf("%d keys are empty", n)
	}
	got := sqlStrings(t, f.db, `SELECT coalesce(r.title, '-') || ' by ' || coalesce(a.name, '-') FROM listens l
		LEFT JOIN releases r ON r.id = l.release_id LEFT JOIN artists a ON a.id = r.artist_id ORDER BY l.id`)
	if want := []string{"- by -", "Album by A"}; !slices.Equal(got, want) {
		t.Fatalf("releases %q, want %q", got, want)
	}
}

// TestRefreshNamesAfterListensAreGone: when the listens of the winning spelling go (a full-sync swap, an account
// delete), a recount gives the name back to the remaining spelling.
func TestRefreshNamesAfterListensAreGone(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "Air", "Sexy Boy"))
	f.ingest(t, 1, listen.OriginExport, rawListen(2, "b", "AIR", "SEXY BOY"), rawListen(3, "c", "AIR", "SEXY BOY"))
	if got := names(t, f); !slices.Equal(got, []string{"artist AIR", "track SEXY BOY"}) {
		t.Fatalf("before: %q", got)
	}
	sqlExec(t, f.db, "DELETE FROM listens WHERE listened_at > 1")
	if err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
		return refreshNames(t.Context(), tx, credits.DefaultRules(), map[entityRef]bool{
			{persistence.KindArtist, 1}: true, {persistence.KindTrack, 1}: true,
		})
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := names(t, f), []string{"artist Air", "track Sexy Boy"}; !slices.Equal(got, want) {
		t.Fatalf("after: %q, want %q", got, want)
	}
}

// TestReresolveMovedListen (review): when a re-resolution moves a listen to another track, release and credit (a
// re-map keeps them today, but the rules may have changed since the insert), the entities it left are recounted:
// their names and the old release's compilation flag follow the listens they keep.
func TestReresolveMovedListen(t *testing.T) {
	f := newFixture(t)
	moved := withRelease(rawListen(1, "a", "A & B", "T"), "R", "")
	moved.Mapping.MBArtists = []credits.MBArtist{{CreditName: "A & B", MBID: resolve.VariousArtistsMBID}}
	f.ingest(t, 1, listen.OriginAPI, moved, withRelease(rawListen(2, "b", "A & B", "t"), "r", ""))
	if got, want := names(t, f), []string{"artist A & B", "release R", "track T"}; !slices.Equal(got, want) {
		t.Fatalf("before: %q, want %q", got, want)
	}
	sqlExec(t, f.db, `UPDATE settings SET value = '[", ", " & "]' WHERE key = 'separators'`)
	moved.Mapping = listen.Mapping{RecordingMBID: mbidRec}
	if res := f.ingest(t, 1, listen.OriginAPI, moved); res.Updated != 1 {
		t.Fatalf("Result = %+v", res)
	}
	got := sqlStrings(t, f.db, `SELECT 'release ' || r.title || ' ' || r.is_compilation || ' by ' || a.name
		FROM releases r JOIN artists a ON a.id = r.artist_id UNION ALL
		SELECT 'track ' || t.title || ' by ' || a.name FROM tracks t JOIN artists a ON a.id = t.artist_id ORDER BY 1`)
	want := []string{"release R 0 by A", "release r 0 by A & B", "track T by A", "track t by A & B"}
	if !slices.Equal(got, want) {
		t.Fatalf("after the move: %q, want %q", got, want)
	}
}
