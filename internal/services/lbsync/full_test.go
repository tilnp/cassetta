package lbsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// ADR-0017: a full sync stages what LB has and swaps it in: new listens inserted, re-mapped ones updated in place
// (their ids kept), the stored ones LB no longer has removed with what only they used; then ANALYZE.
func TestFullSyncSwapsIn(t *testing.T) {
	f := newFixture(t)
	kept, remapped, gone := raw(4*day, "kept", "A", "T"), raw(3*day, "remapped", "B", "U"), raw(2*day, "gone", "Solo", "V")
	f.importListens(t, kept, remapped, gone)
	ids := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens WHERE recording_msid != 'gone' ORDER BY id")
	lbCopy := remapped
	lbCopy.Mapping = listen.Mapping{RecordingMBID: "11111111-1111-1111-1111-111111111111"}
	f.onLB(kept, lbCopy, raw(day, "new", "A", "W"), raw(100*day, "old", "C", "X"))

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Error != "" {
		t.Fatalf("run %+v", run)
	}
	if run.Fetched != 4 || run.Inserted != 2 || run.Updated != 1 || run.Vanished != 1 {
		t.Fatalf("fetched %d inserted %d updated %d vanished %d, want 4 2 1 1", run.Fetched, run.Inserted, run.Updated,
			run.Vanished)
	}
	got := sqlStrings(t, f.db, "SELECT recording_msid || ' ' || origin FROM listens ORDER BY listened_at")
	if want := []string{"old api", "kept export", "remapped export", "new api"}; !slices.Equal(got, want) {
		t.Fatalf("listens %q, want %q", got, want)
	}
	if after := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens WHERE recording_msid IN ('kept', 'remapped') ORDER BY id"); !slices.Equal(after, ids) {
		t.Fatalf("ids %q, want %q kept", after, ids)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM artists WHERE name = 'Solo'"); n[0] != "0" {
		t.Fatal("the vanished listen's artist stays")
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM staging_listens"); n[0] != "0" {
		t.Fatalf("%s staged listens left", n[0])
	}
	if kinds := f.store.Kinds(); !slices.Equal(kinds, []persistence.BulkKind{persistence.BulkSwap}) {
		t.Fatalf("AfterBulkWrite %v, want swap", kinds)
	}
	noViolations(t, f)
}

// A sync that changes nothing refreshes no statistics.
func TestFullSyncNothingChanged(t *testing.T) {
	f := newFixture(t)
	l := raw(day, "a", "A", "T")
	f.importListens(t, l)
	f.onLB(l)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Fetched != 1 || run.Inserted+run.Updated+run.Vanished != 0 {
		t.Fatalf("run %+v", run)
	}
	if kinds := f.store.Kinds(); len(kinds) != 0 {
		t.Fatalf("AfterBulkWrite %v", kinds)
	}
}

// Rejected listens are counted once, at staging; they never reach the listens.
func TestFullSyncCountsRejections(t *testing.T) {
	f := newFixture(t)
	frac := raw(2*day, "frac", "A", "T")
	frac.ListenedAt += ".5"
	f.onLB(raw(day, "ok", "A", "T"), frac, raw(3*day, "", "A", "T"), raw(4*day, "blank", " ", "T"),
		raw(5*day, "ok2", "B", "U"))
	f.fake.Add("rob", fmt.Appendf(nil, `{"listened_at": %d, "track_metadata": "not an object"}`,
		testNow.Add(-3*day-day/2).Unix()))
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	want := map[listen.Reason]int64{
		listen.ReasonMissingMSID: 1, listen.ReasonBlankArtist: 1, listen.ReasonFractional: 1, listen.ReasonMalformed: 1,
	}
	if run.Status != persistence.SyncOK || run.Fetched != 6 || run.Inserted != 2 || !maps.Equal(run.Rejected, want) {
		t.Fatalf("run %+v, want rejected %v", run, want)
	}
}

// A listen whose submitted part is over 10,240 bytes, which ListenBrainz never accepted, is skipped and counted as
// malformed (question 45), in every mode; one of exactly 10,240 bytes, and any mapping, is stored.
func TestSyncSkipsAListenOverTheLimit(t *testing.T) {
	from, to := testNow.Add(-10*day), testNow
	for name, req := range map[string]Request{
		"incremental": {Mode: persistence.SyncIncremental},
		"full":        {Mode: persistence.SyncFull},
		"range":       {Mode: persistence.SyncRange, From: &from, To: &to},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			mapping := `{"recording_mbid":"` + strings.Repeat("m", 100_000) + `"}`
			f.fake.Add("rob",
				lbfake.SizedListen(testNow.Add(-3*day).Unix(), "at", "A", "At", listen.MaxSubmittedBytes, ""),
				lbfake.SizedListen(testNow.Add(-2*day).Unix(), "over", "A", "Over", listen.MaxSubmittedBytes+1, ""),
				lbfake.SizedListen(testNow.Add(-day).Unix(), "mapped", "A", "Mapped", listen.MaxSubmittedBytes, mapping))
			run := f.sync(t, req)
			want := map[listen.Reason]int64{listen.ReasonMalformed: 1}
			if run.Status != persistence.SyncOK || run.Fetched != 3 || run.Inserted != 2 || !maps.Equal(run.Rejected, want) {
				t.Fatalf("run %+v, want 3 fetched, 2 inserted, rejected %v", run, want)
			}
			if got := sqlStrings(t, f.db, "SELECT recording_msid FROM listens ORDER BY listened_at"); !slices.Equal(got, []string{"at", "mapped"}) {
				t.Fatalf("stored %q", got)
			}
		})
	}
}

// undecodable are LB's copies of the listen msid, heard ago before testNow, that don't decode for their JSON alone. Each
// holds the artist name given.
func undecodable(ago time.Duration, msid, artist string) map[string][]byte {
	listenOf := func(names string) []byte {
		return fmt.Appendf(nil, `{"listened_at":%d,"recording_msid":%q,"track_metadata":{%s,"track_name":"T"}}`,
			testNow.Add(-ago).Unix(), msid, names)
	}
	return map[string][]byte{
		"lone surrogate":   listenOf(`"artist_name":"` + artist + `\ud800"`),
		"invalid UTF-8":    listenOf(`"artist_name":"` + artist + "\xff\""),
		"duplicate member": listenOf(`"artist_name":"` + artist + `","artist_name":"B"`),
	}
}

// One listen that doesn't decode costs only itself, in every mode (ADR-0017, amendment of 2026-12-20): it is counted as
// malformed and logged in the page's line, without anything of it or the decoder's text, and the others are stored.
func TestSyncSkipsAnUndecodableListen(t *testing.T) {
	const secret = "s3cr3t"
	from, to := testNow.Add(-10*day), testNow
	for name, req := range map[string]Request{
		"incremental": {Mode: persistence.SyncIncremental},
		"full":        {Mode: persistence.SyncFull},
		"range":       {Mode: persistence.SyncRange, From: &from, To: &to},
	} {
		for kind, bad := range undecodable(2*day, "msid-"+secret, secret) {
			t.Run(name+"/"+kind, func(t *testing.T) {
				f := newFixture(t)
				f.onLB(raw(day, "a", "A", "T"), raw(3*day, "b", "A", "T"))
				f.fake.Add("rob", bad)
				run := f.sync(t, req)
				want := map[listen.Reason]int64{listen.ReasonMalformed: 1}
				if run.Status != persistence.SyncOK || run.Fetched != 3 || run.Inserted != 2 || !maps.Equal(run.Rejected, want) {
					t.Fatalf("run %+v, want ok, 3 fetched, 2 inserted, rejected %v", run, want)
				}
				if got := sqlStrings(t, f.db, "SELECT recording_msid FROM listens ORDER BY listened_at"); !slices.Equal(got, []string{"b", "a"}) {
					t.Fatalf("stored %q", got)
				}
				log := f.log.String()
				if n := strings.Count(log, fmt.Sprintf(`"msg":"malformed listens skipped","run":%d,"malformed":1,"overLimit":0}`, run.ID)); n != 1 {
					t.Fatalf("%d lines for the skipped listen:\n%s", n, log)
				}
				for _, text := range []string{secret, "jsontext", "surrogate", "UTF-8", "duplicate object"} {
					if strings.Contains(log, text) {
						t.Fatalf("the log has %q:\n%s", text, log)
					}
				}
				noViolations(t, f)
			})
		}
	}
}

// The accepted limit of 2026-12-23 (ADR-0017): a stored listen whose LB copy doesn't decode is, as with any malformed
// copy, rejected and gone from what was fetched, so a full sync removes it, and its count check holds.
func TestFullSyncRemovesAStoredListenWithAnUndecodableCopy(t *testing.T) {
	for kind, bad := range undecodable(2*day, "b", "A") {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			f.importListens(t, raw(day, "a", "A", "T"), raw(2*day, "b", "A", "T"))
			f.onLB(raw(day, "a", "A", "T"))
			f.fake.Add("rob", bad)
			run := f.sync(t, Request{Mode: persistence.SyncFull})
			want := map[listen.Reason]int64{listen.ReasonMalformed: 1}
			if run.Status != persistence.SyncOK || run.Fetched != 2 || run.Vanished != 1 || !maps.Equal(run.Rejected, want) {
				t.Fatalf("run %+v, want ok, 2 fetched, 1 vanished, rejected %v", run, want)
			}
			if got := sqlStrings(t, f.db, "SELECT recording_msid FROM listens"); !slices.Equal(got, []string{"a"}) {
				t.Fatalf("stored %q", got)
			}
			noViolations(t, f)
		})
	}
}

// The listens a sync skips are logged in one line per page: how many are malformed, how many of those are over the size
// limit, and nothing of theirs. A page without any logs no such line.
func TestSyncLogsTheSkippedListensPerPage(t *testing.T) {
	const secret = "s3cr3t"
	for _, mode := range []Mode{persistence.SyncIncremental, persistence.SyncFull} {
		t.Run(string(mode), func(t *testing.T) {
			f := newFixturePaged(t, 3)
			bad := func(ago time.Duration) []byte {
				return fmt.Appendf(nil, `{"listened_at": %d, "recording_msid": 7, "track_metadata": {"artist_name": %q}}`,
					testNow.Add(-ago).Unix(), secret)
			}
			over := func(ago time.Duration) []byte {
				return lbfake.SizedListen(testNow.Add(-ago).Unix(), "msid-"+secret, secret, secret, listen.MaxSubmittedBytes+1, "")
			}
			// Pages of three, the last listen of one fetched again with the next: (a, bad, over), (over, bad, b),
			// then the rest without any.
			f.onLB(raw(day, "a", "A", "T"), raw(5*day, "b", "A", "T"), raw(6*day, "c", "A", "T"))
			f.fake.Add("rob", bad(2*day), over(3*day), bad(4*day))
			run := f.sync(t, Request{Mode: mode})
			if run.Status != persistence.SyncOK || run.Rejected[listen.ReasonMalformed] != 3 {
				t.Fatalf("run %+v, want ok, 3 malformed", run)
			}
			var got []string
			for l := range strings.Lines(f.log.String()) {
				if _, rest, ok := strings.Cut(l, `"msg":"malformed listens skipped",`); ok {
					got = append(got, strings.TrimSpace(rest))
				}
			}
			want := []string{
				fmt.Sprintf(`"run":%d,"malformed":2,"overLimit":1}`, run.ID),
				fmt.Sprintf(`"run":%d,"malformed":1,"overLimit":0}`, run.ID),
			}
			if !slices.Equal(got, want) {
				t.Fatalf("log lines %q, want %q", got, want)
			}
			if strings.Contains(f.log.String(), secret) || strings.Contains(f.log.String(), "xxx") {
				t.Fatalf("the log quotes a listen:\n%s", f.log)
			}
		})
	}
}

// A full sync that fails while it fetches leaves every table as it was, its staging cleared.
func TestFullSyncFetchFailureChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, raw(5*day, "a", "A", "T"), raw(4*day, "b", "B", "U"), raw(3*day, "c", "C", "V"))
	f.onLB(raw(5*day, "a", "A", "T"), raw(2*day, "d", "D", "W"), raw(day, "e", "E", "X"), raw(6*day, "f", "F", "Y"))
	before := dump(t, f.db)
	f.flaky.failFrom.Store(2) // the first page is staged, the second request fails

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncFailed || run.Error != ClassUpstream {
		t.Fatalf("run %+v", run)
	}
	if run.Fetched != pageSize || run.Inserted+run.Updated+run.Vanished != 0 {
		t.Fatalf("run %+v: only the fetch counts", run)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
	if kinds := f.store.Kinds(); len(kinds) != 0 {
		t.Fatalf("AfterBulkWrite %v", kinds)
	}
}

// failingRemove fails the swap after its listens were ingested.
type failingRemove struct{ *ingest.Service }

var errRemove = errors.New("remove failed")

func (r failingRemove) RemoveTx(ctx context.Context, tx persistence.Tx, ids []int64) (int, error) {
	if _, err := r.Service.RemoveTx(ctx, tx, ids); err != nil {
		return 0, err
	}
	return 0, errRemove
}

// A full sync that fails in the swap rolls the whole swap back: every table as it was, the staging cleared, no
// listen counted as written.
func TestFullSyncSwapFailureChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, raw(5*day, "a", "A", "T"), raw(4*day, "b", "B", "U"), raw(3*day, "c", "C", "V"))
	remapped := raw(4*day, "b", "B", "U")
	remapped.Mapping = listen.Mapping{RecordingMBID: "11111111-1111-1111-1111-111111111111"}
	f.onLB(raw(5*day, "a", "A", "T"), remapped, raw(day, "e", "E", "X"))
	before := dump(t, f.db)
	f.svc.ingester = failingRemove{f.ingest}

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncFailed || run.Error != ClassInternal {
		t.Fatalf("run %+v", run)
	}
	if run.Fetched != 3 || run.Inserted+run.Updated+run.Vanished != 0 {
		t.Fatalf("run %+v: nothing was written", run)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
}

// Question 27 (ADR-0017): after a full sync's swap the account's listens must be the distinct listens fetched minus
// the rejected ones. A difference is a bug (here: staging that loses a listen): the swap rolls back, every table as
// it was, and the run fails as count_mismatch, logged at error with the counts and not the username.
func TestFullSyncCountMismatchRollsBack(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, raw(5*day, "a", "A", "T"))
	f.onLB(raw(5*day, "a", "A", "T"), raw(4*day, "b", "B", "U"), raw(3*day, "c", "C", "V"), raw(2*day, "", "D", "W"))
	before := dump(t, f.db)
	f.store.dropMSID = "c"

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncFailed || run.Error != ClassCountMismatch || run.Reconciled {
		t.Fatalf("run %+v, want failed as %s", run, ClassCountMismatch)
	}
	if run.Fetched != 4 || run.Inserted+run.Updated+run.Vanished != 0 {
		t.Fatalf("run %+v: nothing was written", run)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
	log := f.log.String()
	for _, want := range []string{`"level":"ERROR","msg":"sync failed"`, `"class":"count_mismatch"`, "2 listens, want 3"} {
		if !strings.Contains(log, want) {
			t.Fatalf("log lacks %s: %s", want, log)
		}
	}
	if strings.Contains(log, "rob") {
		t.Fatalf("the username is logged: %s", log)
	}
}

// The same listen twice inside one page, not at its oldest second (one identity, ADR-0006), is one listen fetched:
// the full sync stores it once and the swap's count check passes, instead of failing every full sync of the account
// as count_mismatch.
func TestFullSyncCountsAListenSentTwiceOnce(t *testing.T) {
	f := newFixturePaged(t, 10) // one page
	twice := raw(3*day, "twice", "A", "T")
	f.onLB(raw(4*day, "a", "A", "U"), twice, twice, raw(2*day, "b", "B", "V"))

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Error != "" || run.Fetched != 3 || run.Inserted != 3 {
		t.Fatalf("run %+v, want ok with 3 fetched and inserted", run)
	}
	if run.LocalCount != 3 || run.Mismatch {
		t.Fatalf("run %+v, want 3 here and no mismatch", run)
	}
	noViolations(t, f)
}

// A range sync stages and swaps only [From, To): a stored listen outside it that LB doesn't have stays, and LB's
// listens outside it aren't fetched into the store.
func TestRangeSyncStaysInRange(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, raw(10*day, "outside-old", "A", "T"), raw(5*day, "in-gone", "B", "U"),
		raw(4*day, "in-kept", "C", "V"), raw(day, "outside-new", "D", "W"))
	f.onLB(raw(11*day, "lb-old", "E", "X"), raw(4*day, "in-kept", "C", "V"), raw(3*day, "in-new", "F", "Y"),
		raw(2*day, "lb-new", "G", "Z"))

	run := f.sync(t, Request{Mode: persistence.SyncRange, From: ptr(testNow.Add(-6 * day)), To: ptr(testNow.Add(-2 * day))})
	if run.Status != persistence.SyncOK || run.Inserted != 1 || run.Vanished != 1 {
		t.Fatalf("run %+v", run)
	}
	got := sqlStrings(t, f.db, "SELECT recording_msid FROM listens ORDER BY listened_at")
	if want := []string{"outside-old", "in-kept", "in-new", "outside-new"}; !slices.Equal(got, want) {
		t.Fatalf("listens %q, want %q", got, want)
	}
	for _, r := range f.fake.Requests() {
		if r.Query.Get("max_ts") == "" {
			t.Fatalf("a request without max_ts: %v", r.Query)
		}
	}
	noViolations(t, f)
}

// To is exclusive: a listen at To is outside the range.
func TestRangeSyncToIsExclusive(t *testing.T) {
	f := newFixture(t)
	at := raw(2*day, "at-to", "A", "T")
	f.importListens(t, at)
	run := f.sync(t, Request{Mode: persistence.SyncRange, From: ptr(testNow.Add(-3 * day)), To: ptr(testNow.Add(-2 * day))})
	if run.Status != persistence.SyncOK || run.Vanished != 0 {
		t.Fatalf("run %+v: the listen at To is outside the range", run)
	}
}

// A listen that goes through staging is stored exactly as when ingested directly: every submitted and mapping
// column survives the round trip.
func TestFullSyncStoresWhatIncrementalDoes(t *testing.T) {
	l := listen.Raw{
		ListenedAt: json.Number(fmt.Sprint(testNow.Add(-day).Unix())), RecordingMSID: "m", InsertedAt: testNow.Unix(),
		ArtistName: "A feat. B", TrackName: "Song", ReleaseName: "Album", ReleaseArtistName: "A",
		ArtistNames: []string{"A", "B"}, ReleaseGroupMBID: "33333333-3333-3333-3333-333333333333", DurationMS: 200_000,
		Mapping: listen.Mapping{
			RecordingMBID: "11111111-1111-1111-1111-111111111111", ReleaseMBID: "44444444-4444-4444-4444-444444444444",
			CAAReleaseMBID: "55555555-5555-5555-5555-555555555555",
			ArtistMBIDs:    []string{"22222222-2222-2222-2222-222222222222"},
			MBArtists: []credits.MBArtist{
				{CreditName: "A", MBID: "22222222-2222-2222-2222-222222222222", JoinPhrase: " feat. "},
				{CreditName: "B", MBID: "66666666-6666-6666-6666-666666666666"},
			},
		},
	}
	rows := func(f fixture) []string {
		return sqlStrings(t, f.db, `SELECT quote(listened_at) || quote(recording_msid) || quote(inserted_at) ||
			quote(artist_name) || quote(track_name) || quote(release_name) || quote(release_artist_name) ||
			quote(artist_names) || quote(release_group_mbid) || quote(duration_ms) || quote(recording_mbid) ||
			quote(release_mbid) || quote(caa_release_mbid) || quote(artist_mbids) || quote(mb_artists) || quote(origin)
			FROM listens`)
	}
	inc, full := newFixture(t), newFixture(t)
	inc.onLB(l)
	full.onLB(l)
	if run := inc.incremental(t); run.Inserted != 1 {
		t.Fatalf("incremental %+v", run)
	}
	if run := full.sync(t, Request{Mode: persistence.SyncFull}); run.Inserted != 1 {
		t.Fatalf("full %+v", run)
	}
	if a, b := rows(inc), rows(full); !slices.Equal(a, b) {
		t.Fatalf("incremental %q\nfull        %q", a, b)
	}
}

// A second with more listens than a page can't be paged through: the walk skips the rest of it (ADR-0017). The
// stored listens of that second aren't vanished, since LB wasn't asked for them: the swap keeps them as they are,
// and still removes a listen gone from elsewhere.
func TestFullSyncKeepsTheStoredListensOfASkippedSecond(t *testing.T) {
	f := newFixture(t) // pages of 2
	var crowd []listen.Raw
	for _, msid := range []string{"a", "b", "c", "d"} {
		crowd = append(crowd, raw(3*day, msid, "A", "T "+msid))
	}
	gone := raw(day, "gone", "B", "U")
	f.importListens(t, append(crowd, gone)...)
	before := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens WHERE recording_msid != 'gone' ORDER BY id")
	f.onLB(crowd...)

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Vanished != 1 || run.Inserted != 0 || run.Updated != 0 {
		t.Fatalf("run %+v, want ok with only the gone listen vanished", run)
	}
	if got := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens ORDER BY id"); !slices.Equal(got, before) {
		t.Fatalf("listens %v, want %v", got, before)
	}
	noViolations(t, f)
}

// Question 28: a stored listen of a skipped second whose LB copy was fetched malformed is kept, and that copy isn't
// counted as rejected: it is the same listen, counted as stored. A malformed copy of a listen not stored still is.
// LB's count (four listens) then equals the stored and the rejected ones: lbBehind 0, and the count check passes.
func TestFullSyncDoesNotRejectAKeptListensMalformedCopy(t *testing.T) {
	f := newFixturePaged(t, 3)
	second := testNow.Add(-3 * day).Unix()
	malformed := func(msid string) []byte {
		return fmt.Appendf(nil, `{"listened_at": %d, "recording_msid": %q, "track_metadata": "not an object"}`, second, msid)
	}
	stored := []listen.Raw{raw(3*day, "a", "A", "T a"), raw(3*day, "b", "A", "T b"), raw(3*day, "c", "A", "T c")}
	f.importListens(t, stored...)
	before := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens ORDER BY id")
	// The pages hold a's and x's malformed copies and b: c, the second's fourth listen, isn't fetched.
	f.fake.Add("rob", malformed("a"), malformed("x"))
	f.onLB(stored[1], stored[2])

	run := f.sync(t, Request{Mode: persistence.SyncFull})
	want := map[listen.Reason]int64{listen.ReasonMalformed: 1}
	if run.Status != persistence.SyncOK || run.Fetched != 3 || run.Inserted+run.Updated+run.Vanished != 0 ||
		!maps.Equal(run.Rejected, want) {
		t.Fatalf("run %+v, want ok, 3 fetched, only x rejected", run)
	}
	if !run.Reconciled || run.LBCount != 4 || run.LocalCount != 3 || run.Mismatch || run.LBBehind != 0 {
		t.Fatalf("run %+v, want 3 here + 1 rejected against LB's 4", run)
	}
	if got := sqlStrings(t, f.db, "SELECT id || ' ' || recording_msid FROM listens ORDER BY id"); !slices.Equal(got, before) {
		t.Fatalf("listens %v, want %v", got, before)
	}
	if log := f.log.String(); strings.Contains(log, "listen-count is behind") || strings.Contains(log, "mismatch") {
		t.Fatalf("log %s", log)
	}
	noViolations(t, f)
}

// copies holds only the malformed listens of the last pages' seconds (bounded memory): a page drops those after
// its newest second, a page without a readable time drops none, and a skip moves only its second's.
func TestCopiesStayBounded(t *testing.T) {
	var c copies
	c.page(90, []identity{{90, "a"}, {80, "b"}})
	c.page(math.MinInt64, nil)
	c.page(80, []identity{{80, "c"}, {70, "d"}})
	if want := []identity{{80, "b"}, {80, "c"}, {70, "d"}}; !slices.Equal(c.recent, want) {
		t.Fatalf("recent %v, want %v", c.recent, want)
	}
	c.skip(80)
	c.skip(80)
	if want := []identity{{80, "b"}, {80, "c"}}; !slices.Equal(c.skipped, want) || !slices.Equal(c.recent, []identity{{70, "d"}}) {
		t.Fatalf("skipped %v, recent %v", c.skipped, c.recent)
	}
}
