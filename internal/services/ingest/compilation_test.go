package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// vaListen is a listen of the release "Mix" by the album artist "VA"; byMBID: LB's list gives "VA" the MBID of
// Various Artists, which makes the release a compilation (ADR-0009).
func vaListen(ts int64, msid string, byMBID bool) listen.Raw {
	l := withRelease(rawListen(ts, msid, "A", "T"), "Mix", "VA")
	if byMBID {
		l.Mapping.MBArtists = []credits.MBArtist{{CreditName: "VA", MBID: resolve.VariousArtistsMBID}}
	}
	return l
}

func compilation(t *testing.T, f fixture) []string {
	t.Helper()
	return sqlStrings(t, f.db, "SELECT title || ' ' || is_compilation FROM releases ORDER BY id")
}

// TestCompilationIsReleaseLevel: a release is a compilation while any of its listens resolves its album artist to
// Various Artists, whatever order they came in.
func TestCompilationIsReleaseLevel(t *testing.T) {
	for _, order := range [][]bool{{true, false}, {false, true}} {
		f := newFixture(t)
		f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", order[0]))
		f.ingest(t, 1, listen.OriginAPI, vaListen(2, "b", order[1]))
		if got := compilation(t, f); !slices.Equal(got, []string{"Mix 1"}) {
			t.Fatalf("order %v: %q, want a compilation", order, got)
		}
	}
}

// TestCompilationReresolved: a sync re-map that drops the Various Artists MBID clears is_compilation, unless another
// listen of the release keeps it.
func TestCompilationReresolved(t *testing.T) {
	dropped := func(l listen.Raw) listen.Raw {
		l.Mapping = listen.Mapping{RecordingMBID: mbidRec}
		return l
	}
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", true), vaListen(2, "b", true))
	if res := f.ingest(t, 1, listen.OriginAPI, dropped(vaListen(1, "a", true))); res.Updated != 1 {
		t.Fatalf("Result = %+v", res)
	}
	if got := compilation(t, f); !slices.Equal(got, []string{"Mix 1"}) {
		t.Fatalf("listen b still says Various Artists: %q", got)
	}
	if res := f.ingest(t, 1, listen.OriginAPI, dropped(vaListen(2, "b", true))); res.Updated != 1 {
		t.Fatalf("Result = %+v", res)
	}
	if got := compilation(t, f); !slices.Equal(got, []string{"Mix 0"}) {
		t.Fatalf("no listen says Various Artists: %q", got)
	}
	f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", true)) // LB maps it back
	if got := compilation(t, f); !slices.Equal(got, []string{"Mix 1"}) {
		t.Fatalf("mapped back: %q", got)
	}
}

// TestCompilationBadStoredList: a stored mb_artists that is not a list fails the release's recount, not the batch that
// queued it; the flag stays as it was.
func TestCompilationBadStoredList(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", true), vaListen(2, "b", false))
	sqlExec(t, f.db, `UPDATE listens SET mb_artists = '{"x":1}' WHERE recording_msid = 'b'`)
	if res, err := f.svc.IngestBatch(t.Context(), 1, listen.OriginAPI, []listen.Raw{vaListen(1, "a", false)}); err != nil || res.Updated != 1 {
		t.Fatalf("IngestBatch = %+v, %v; want 1 updated", res, err)
	}
	if err := f.svc.Recount(t.Context()); err == nil {
		t.Fatal("the recount accepted a broken stored list")
	}
	if got := compilation(t, f); !slices.Equal(got, []string{"Mix 1"}) {
		t.Fatalf("compilations %q, want the flag kept", got)
	}
}
