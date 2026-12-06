package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// TestIngestRecomputesExcluded: a new listen of an excluded track, release or credited artist is excluded through
// bit 2, including listens that arrive after the exclusion (ADR-0012); a re-resolved listen is recomputed too.
func TestIngestRecomputesExcluded(t *testing.T) {
	f := newFixture(t)
	withRelease := func(l listen.Raw, r string) listen.Raw { l.ReleaseName = r; return l }
	f.ingest(t, 1, listen.OriginExport,
		rawListen(1, "a", "A", "Skip"), withRelease(rawListen(2, "b", "B", "Song"), "Sleep"),
		rawListen(3, "c", "C, Noise", "Song"), rawListen(4, "d", "D", "Song"))
	sqlExec(t, f.db, "UPDATE tracks SET visibility = 2 WHERE title = 'Skip'",
		"UPDATE releases SET visibility = 2 WHERE title = 'Sleep'",
		"UPDATE artists SET visibility = 2 WHERE name = 'Noise'")
	f.ingest(t, 1, listen.OriginExport,
		rawListen(11, "a", "A", "Skip"), withRelease(rawListen(12, "b", "B", "Other"), "Sleep"),
		rawListen(13, "c", "Noise feat. E", "Song"), rawListen(14, "d", "D", "Song"))
	got := sqlStrings(t, f.db, "SELECT listened_at || ':' || excluded FROM listens WHERE listened_at > 10 ORDER BY listened_at")
	if want := []string{"11:2", "12:2", "13:2", "14:0"}; !slices.Equal(got, want) {
		t.Fatalf("new listens %q, want %q", got, want)
	}

	sqlExec(t, f.db, "UPDATE listens SET excluded = 0 WHERE listened_at = 1") // as if bit 2 were stale
	f.ingest(t, 1, listen.OriginAPI, remapped(rawListen(1, "a", "A", "Skip")))
	if got := sqlInt(t, f.db, "SELECT excluded FROM listens WHERE listened_at = 1"); got != 2 {
		t.Fatalf("a re-resolved listen has excluded %d, want 2", got)
	}
}
