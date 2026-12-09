package lbsync

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

const day = 24 * time.Hour

// ADR-0017: an incremental sync looks back 7 days from the newest stored listen. A late listen (scrobbled offline,
// 3 days before the newest) is caught; one older than the lookback isn't fetched into the store; new ones are.
func TestIncrementalCatchesLateListens(t *testing.T) {
	f := newFixture(t)
	stored := raw(10*day, "stored", "A", "T")
	f.importListens(t, stored)
	late, old, newer := raw(13*day, "late", "A", "U"), raw(18*day, "old", "A", "V"), raw(day, "new", "B", "W")
	f.onLB(stored, late, old, newer)

	run := f.incremental(t)
	if run.Status != persistence.SyncOK || run.Error != "" {
		t.Fatalf("run %+v", run)
	}
	if run.Fetched != 3 || run.Inserted != 2 || run.Updated != 0 {
		t.Fatalf("counts fetched %d inserted %d updated %d, want 3 2 0", run.Fetched, run.Inserted, run.Updated)
	}
	got := sqlStrings(t, f.db, "SELECT recording_msid || ' ' || origin FROM listens ORDER BY listened_at")
	if want := []string{"late api", "stored export", "new api"}; !slices.Equal(got, want) {
		t.Fatalf("listens %q, want %q", got, want)
	}
	if kinds := f.store.Kinds(); !slices.Equal(kinds, []persistence.BulkKind{persistence.BulkSync}) {
		t.Fatalf("AfterBulkWrite %v, want sync", kinds)
	}
	for _, r := range f.fake.Requests() {
		if r.Query.Has("min_ts") {
			t.Fatalf("a request with min_ts: %v", r.Query)
		}
	}
}

// ADR-0017: a stored listen LB re-mapped keeps its id, gets the new mapping and is re-resolved: the run counts it
// as updated. A copy whose mapping is unchanged changes nothing.
func TestIncrementalUpdatesRemappedListens(t *testing.T) {
	f := newFixture(t)
	plain := raw(2*day, "m1", "A & B", "Song")
	same := raw(day, "m2", "C", "Other")
	f.importListens(t, plain, same)
	ids := sqlStrings(t, f.db, "SELECT id || '' FROM listens ORDER BY listened_at")
	credit := sqlStrings(t, f.db, "SELECT credit_id || '' FROM listens WHERE recording_msid = 'm1'")

	remapped := plain
	remapped.Mapping = listen.Mapping{
		RecordingMBID: "11111111-1111-1111-1111-111111111111",
		MBArtists:     []credits.MBArtist{{CreditName: "A & B", MBID: "22222222-2222-2222-2222-222222222222"}},
	}
	f.onLB(remapped, same)
	run := f.incremental(t)
	if run.Status != persistence.SyncOK || run.Fetched != 2 || run.Inserted != 0 || run.Updated != 1 {
		t.Fatalf("run %+v", run)
	}
	if got := sqlStrings(t, f.db, "SELECT id || '' FROM listens ORDER BY listened_at"); !slices.Equal(got, ids) {
		t.Fatalf("ids %v, want %v kept", got, ids)
	}
	if got := sqlStrings(t, f.db, "SELECT ifnull(recording_mbid, '') FROM listens WHERE recording_msid = 'm1'"); got[0] != remapped.Mapping.RecordingMBID {
		t.Fatalf("recording_mbid %q", got[0])
	}
	// The credit's identity includes LB's MusicBrainz list (ADR-0008): the listen is re-resolved to a new credit.
	got := sqlStrings(t, f.db, "SELECT l.credit_id || ' ' || c.mb_artists FROM listens l JOIN credits c ON c.id = l.credit_id WHERE recording_msid = 'm1'")
	if len(got) != 1 || got[0] == credit[0]+" " || !strings.Contains(got[0], "22222222") {
		t.Fatalf("credit %q (was %q), want the re-resolved credit with the MusicBrainz list", got, credit)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM credits"); n[0] != "2" {
		t.Fatalf("%s credits: the old one is cleaned up when unused", n[0])
	}
}

// Rejections are stored per reason (ADR-0006): a malformed listen and a listen without an msid.
func TestIncrementalStoresRejectionsPerReason(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "", "A", "T"), raw(2*day, "ok", "A", "T"))
	f.fake.Add("rob", []byte(`{"listened_at": 1764900000, "recording_msid": 7}`))
	run := f.incremental(t)
	want := map[listen.Reason]int64{listen.ReasonMalformed: 1, listen.ReasonMissingMSID: 1}
	if run.Status != persistence.SyncOK || run.Fetched != 3 || run.Inserted != 1 || !maps.Equal(run.Rejected, want) {
		t.Fatalf("run %+v, want rejected %v", run, want)
	}
}

// With nothing stored, an incremental sync fetches everything; nothing changed refreshes no statistics.
func TestIncrementalFromNothingAndNothingNew(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(400*day, "a", "A", "T"), raw(day, "b", "A", "T"))
	if run := f.incremental(t); run.Inserted != 2 {
		t.Fatalf("first run %+v", run)
	}
	run := f.incremental(t)
	if run.Status != persistence.SyncOK || run.Fetched != 1 || run.Inserted != 0 || run.Updated != 0 {
		t.Fatalf("second run %+v: the lookback reaches only b", run)
	}
	if kinds := f.store.Kinds(); len(kinds) != 1 {
		t.Fatalf("AfterBulkWrite %v: only the first run changed listens", kinds)
	}
}

// A stored listen dated in the future (a scrobbler's wrong clock; ADR-0006 accepts it) doesn't move the lookback
// past now: new listens are still fetched.
func TestIncrementalIgnoresAFutureListenForTheLookback(t *testing.T) {
	f := newFixture(t)
	future, stored := raw(-365*day, "future", "A", "T"), raw(10*day, "stored", "A", "U")
	f.importListens(t, future, stored)
	newer := raw(day, "new", "B", "W")
	f.onLB(future, stored, newer)

	run := f.incremental(t)
	if run.Status != persistence.SyncOK || run.Inserted != 1 {
		t.Fatalf("run %+v, want the new listen inserted", run)
	}
}

// ADR-0017: an incremental sync that fails partway keeps the newest pages it stored, but they don't move the next
// run's bound: the next run fetches past them, so the older listens between them and the export aren't skipped.
func TestIncrementalAfterAPartialFailureLeavesNoGap(t *testing.T) {
	f := newFixture(t)
	stored := raw(40*day, "stored", "A", "T")
	f.importListens(t, stored)
	f.onLB(stored, raw(30*day, "gap1", "A", "U"), raw(20*day, "gap2", "A", "V"), raw(2*day, "new1", "B", "W"),
		raw(day, "new2", "B", "X"))
	f.flaky.failFrom.Store(2) // the newest page (two listens) is stored, then the walk fails
	if run := f.incremental(t); run.Status != persistence.SyncFailed || run.Inserted != 2 {
		t.Fatalf("first run %+v, want failed after one page", run)
	}
	f.flaky.failFrom.Store(0)
	if run := f.incremental(t); run.Status != persistence.SyncOK || run.Inserted != 2 {
		t.Fatalf("second run %+v, want the two older listens inserted", run)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM listens"); n[0] != "5" {
		t.Fatalf("%s listens, want 5", n[0])
	}
}

// A future-dated listen is no listen a sync covered: the bound is the newest one not in the future. Taking the
// future one as now would skip what LB has between the export's real newest listen and a week ago.
func TestIncrementalFutureListenLeavesNoGap(t *testing.T) {
	f := newFixture(t)
	stored, future := raw(20*day, "stored", "A", "T"), raw(-365*day, "future", "A", "U")
	f.importListens(t, stored, future)
	f.onLB(stored, future, raw(15*day, "between", "B", "V"))
	if run := f.incremental(t); run.Status != persistence.SyncOK || run.Inserted != 1 {
		t.Fatalf("run %+v, want the listen between the export and a week ago inserted", run)
	}
}

// Before any ok sync, an exported listen dated after it was submitted (a client's clock ahead) isn't the export's
// newest: once the clock has passed it, it would still lift the bound past what LB has after the export.
func TestIncrementalListenDatedAfterItsSubmissionLeavesNoGap(t *testing.T) {
	f := newFixture(t)
	stored, wrong := raw(20*day, "stored", "A", "T"), raw(10*day, "wrong", "A", "U")
	stored.InsertedAt = testNow.Add(-20 * day).Unix()
	wrong.InsertedAt = testNow.Add(-25 * day).Unix()
	f.importListens(t, stored, wrong)
	f.onLB(stored, wrong, raw(18*day, "between", "B", "V"))
	if run := f.incremental(t); run.Status != persistence.SyncOK || run.Inserted != 1 {
		t.Fatalf("run %+v, want the listen after the export inserted", run)
	}
}
