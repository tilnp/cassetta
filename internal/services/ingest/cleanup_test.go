package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

const mbidB = "6f1a58bf-9b1b-49cf-a44a-6cefad7ae04f"

// TestReresolveCleansUpOldCredit: a listen re-mapped to a new credit removes the old one once no listen of any
// account uses it (ADR-0017), and keeps it while another does.
func TestReresolveCleansUpOldCredit(t *testing.T) {
	f := newFixture(t)
	a, b := rawListen(1, "a", "A", "T"), rawListen(2, "b", "A", "T")
	f.ingest(t, 1, listen.OriginExport, a)
	f.ingest(t, 2, listen.OriginExport, b) // the dormant account's listen shares the credit
	f.ingest(t, 1, listen.OriginAPI, remapped(a))
	if got := sqlInt(t, f.db, "SELECT count(*) FROM credits"); got != 2 {
		t.Fatalf("%d credits, want 2: account 2's listen still uses the old one", got)
	}
	f.ingest(t, 2, listen.OriginAPI, remapped(b))
	if got := sqlStrings(t, f.db, "SELECT mb_artists FROM credits"); len(got) != 1 || got[0] == "" {
		t.Fatalf("credits %q, want only the re-mapped one", got)
	}
	if got := sqlInt(t, f.db, "SELECT count(*) FROM credit_artists"); got != 1 {
		t.Fatalf("%d credit_artists rows, want 1", got)
	}
}

// TestReresolveRefreshesMBIDs: an MBID that a re-map takes away from every listen goes; one another listen still
// carries stays.
func TestReresolveRefreshesMBIDs(t *testing.T) {
	f := newFixture(t)
	mapped := func(l listen.Raw, rec, artist string) listen.Raw {
		l.Mapping = listen.Mapping{RecordingMBID: rec, MBArtists: []credits.MBArtist{{CreditName: "A", MBID: artist}}}
		return l
	}
	a, b := rawListen(1, "a", "A", "T"), rawListen(2, "b", "A", "T")
	f.ingest(t, 1, listen.OriginAPI, mapped(a, mbidRec, mbidA), mapped(b, mbidRec, mbidA))
	f.ingest(t, 1, listen.OriginAPI, mapped(a, mbidRG, mbidB))
	got := sqlStrings(t, f.db, "SELECT kind || ' ' || mbid FROM entity_mbids ORDER BY 1")
	want := []string{"artist " + mbidA, "artist " + mbidB, "track " + mbidRG, "track " + mbidRec}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("one listen re-mapped: %q, want %q", got, want)
	}
	f.ingest(t, 1, listen.OriginAPI, mapped(b, mbidRG, mbidB))
	want = []string{"artist " + mbidB, "track " + mbidRG}
	slices.Sort(want)
	if got := sqlStrings(t, f.db, "SELECT kind || ' ' || mbid FROM entity_mbids ORDER BY 1"); !slices.Equal(got, want) {
		t.Fatalf("both re-mapped: %q, want %q", got, want)
	}
}
