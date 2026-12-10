package sqlite

import (
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// A credit row goes to its own track's entry; one for a track that isn't on the page is an error, never attached to
// another entry (the map's zero value would give it to the first, showing its artists as that track's credit).
func TestAttachCredits(t *testing.T) {
	entries := func() []persistence.ChartEntry {
		return []persistence.ChartEntry{
			{ID: 10, Credit: []persistence.CreditedArtist{}}, {ID: 20, Credit: []persistence.CreditedArtist{}},
		}
	}
	at := map[int64]int{10: 0, 20: 1}
	es := entries()
	err := attachCredits(es, at, []sqlcgen.TopTrackCreditsRow{
		{TrackID: 10, ArtistID: 1, ArtistName: "A"},
		{TrackID: 20, ArtistID: 2, ArtistName: "B"},
		{TrackID: 20, ArtistID: 3, ArtistName: "C", ArtistVisibility: 1},
	})
	if err != nil || len(es[0].Credit) != 1 || es[0].Credit[0].ID != 1 ||
		len(es[1].Credit) != 2 || es[1].Credit[1].ID != 3 || !es[1].Credit[1].Hidden {
		t.Fatalf("%+v, %v", es, err)
	}
	es = entries()
	err = attachCredits(es, at, []sqlcgen.TopTrackCreditsRow{{TrackID: 30, ArtistID: 9, ArtistName: "Off page"}})
	if err == nil || !strings.Contains(err.Error(), "not on the page") {
		t.Fatalf("a credit of a track off the page: %v", err)
	}
	if len(es[0].Credit) != 0 || len(es[1].Credit) != 0 {
		t.Fatalf("attached to another entry: %+v", es)
	}
}
