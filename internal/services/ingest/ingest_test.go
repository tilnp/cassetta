package ingest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

var ljubljana = mustZone("Europe/Ljubljana")

func mustZone(name string) *time.Location {
	loc, err := domaintime.LoadZone(name)
	if err != nil {
		panic(err)
	}
	return loc
}

type fixture struct {
	svc   *Service
	store *sqlite.Store
	db    *sqlite.DB
	log   *bytes.Buffer
}

// newFixture: a migrated store seeded with the defaults (timezone Europe/Ljubljana), accounts 1 (current) and 2.
func newFixture(t *testing.T) fixture {
	t.Helper()
	s, db := testStore(t)
	if err := settings.Seed(t.Context(), s, ljubljana); err != nil {
		t.Fatal(err)
	}
	// serve's start stores the zone's rules (ADR-0014); `cassetta check` expects them.
	rules, err := json.Marshal(domaintime.Fingerprint(ljubljana))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(t.Context(), persistence.SettingTimezoneRules, rules); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "bob"} {
		if _, err := s.CreateAccount(t.Context(), u, u == "alice", testNow); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	svc := NewService(s, slog.New(slog.NewJSONHandler(&log, nil)))
	svc.now = func() time.Time { return testNow }
	return fixture{svc: svc, store: s, db: db, log: &log}
}

// ingest stores a batch and recounts what it queued, as a job of one batch does.
func (f fixture) ingest(t *testing.T, account int64, origin listen.Origin, batch ...listen.Raw) Result {
	t.Helper()
	res, err := f.svc.IngestBatch(t.Context(), account, origin, batch)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	return res
}

// rawListen is a listen with an artist, a track and nothing else.
func rawListen(ts int64, msid, artist, track string) listen.Raw {
	return listen.Raw{ListenedAt: json.Number(fmt.Sprint(ts)), RecordingMSID: msid, ArtistName: artist, TrackName: track}
}

func TestIngestStoresAListen(t *testing.T) {
	f := newFixture(t)
	l := listen.Raw{
		ListenedAt: "1678376068.0", RecordingMSID: "msid-1", InsertedAt: 1678376070,
		ArtistName: "A feat. B", TrackName: "Song (feat. C)", ReleaseName: "Album (Deluxe)",
		ReleaseArtistName: "A", ArtistNames: []string{"A", "B"}, ReleaseGroupMBID: mbidRG, DurationMS: 200_000,
		Mapping: listen.Mapping{
			RecordingMBID: mbidRec, ReleaseMBID: "rel", CAAReleaseMBID: "caa", ArtistMBIDs: []string{mbidA},
			MBArtists: []credits.MBArtist{{CreditName: "A", MBID: mbidA, JoinPhrase: " feat. "}},
		},
	}
	res := f.ingest(t, 1, listen.OriginExport, l)
	if res.Inserted != 1 || res.Duplicates != 0 || res.Updated != 0 || len(res.Rejected) != 0 {
		t.Fatalf("Result = %+v", res)
	}
	got := sqlStrings(t, f.db, `SELECT account_id || '|' || listened_at || '|' || recording_msid || '|' || inserted_at || '|' ||
		artist_name || '|' || track_name || '|' || release_name || '|' || release_artist_name || '|' || artist_names || '|' ||
		release_group_mbid || '|' || duration_ms || '|' || origin || '|' || recording_mbid || '|' || release_mbid || '|' ||
		caa_release_mbid || '|' || artist_mbids || '|' || mb_artists || '|' || local_ts || '|' || excluded
		FROM listens`)
	want := []string{"1|1678376068|msid-1|1678376070|A feat. B|Song (feat. C)|Album (Deluxe)|A|[\"A\",\"B\"]|" + mbidRG +
		"|200000|export|" + mbidRec + "|rel|caa|[\"" + mbidA + "\"]|[{\"artist_credit_name\":\"A\",\"artist_mbid\":\"" + mbidA +
		"\",\"join_phrase\":\" feat. \"}]|" + fmt.Sprint(domaintime.LocalTS(1678376068, ljubljana)) + "|0"}
	if !slices.Equal(got, want) {
		t.Fatalf("listen row\n got %q\nwant %q", got, want)
	}
	got = sqlStrings(t, f.db, `SELECT c.display_name || '|' || t.title || '|' || r.title || '|' || ta.name || '|' || ra.name
		FROM listens l JOIN credits c ON c.id = l.credit_id JOIN tracks t ON t.id = l.track_id
		JOIN releases r ON r.id = l.release_id JOIN artists ta ON ta.id = t.artist_id JOIN artists ra ON ra.id = r.artist_id`)
	if want := []string{"A, B, C|Song (feat. C)|Album (Deluxe)|A|A"}; !slices.Equal(got, want) {
		t.Fatalf("entities %q, want %q", got, want)
	}
}

// TestIngestLocalTS: local_ts is LocalTS in the timezone setting (ADR-0014), on both sides of a DST change.
func TestIngestLocalTS(t *testing.T) {
	f := newFixture(t)
	winter, summer := int64(1_700_000_000), int64(1_690_000_000)
	f.ingest(t, 1, listen.OriginAPI, rawListen(winter, "w", "A", "T"), rawListen(summer, "s", "A", "T"))
	got := sqlStrings(t, f.db, "SELECT (local_ts - listened_at) || '' FROM listens ORDER BY listened_at")
	if want := []string{"7200", "3600"}; !slices.Equal(got, want) {
		t.Fatalf("local offsets %q, want %q", got, want)
	}
}

// TestIngestRejections: every rejection reason is counted and nothing is written for it (ADR-0006).
func TestIngestRejections(t *testing.T) {
	f := newFixture(t)
	bad := []listen.Raw{
		rawListen(1, "", "A", "T"),
		{ListenedAt: "1.5", RecordingMSID: "m", ArtistName: "A", TrackName: "T"},
		{ListenedAt: "-5", RecordingMSID: "m", ArtistName: "A", TrackName: "T"},
		{RecordingMSID: "m", ArtistName: "A", TrackName: "T"},
		rawListen(1, "m", " ", "T"),
		rawListen(1, "m", "A", ""),
	}
	res := f.ingest(t, 1, listen.OriginExport, bad...)
	want := map[listen.Reason]int{
		listen.ReasonMissingMSID: 1, listen.ReasonFractional: 1, listen.ReasonInvalidListenedAt: 2,
		listen.ReasonBlankArtist: 1, listen.ReasonBlankTrack: 1,
	}
	if res.Inserted != 0 || !maps.Equal(res.Rejected, want) {
		t.Fatalf("Result = %+v, want rejected %v", res, want)
	}
	for _, table := range []string{"listens", "artists", "credits", "tracks", "releases", "entity_mbids"} {
		if n := sqlInt(t, f.db, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s has %d rows after a batch of rejected listens", table, n)
		}
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != 0 {
		t.Errorf("a batch that stored nothing bumped db_generation to %d", g)
	}
}

// TestIngestDedupe: the API and export copies of a listen are one listen; another account's copy is its own.
func TestIngestDedupe(t *testing.T) {
	f := newFixture(t)
	l := rawListen(1_700_000_000, "m", "A", "T")
	if res := f.ingest(t, 1, listen.OriginExport, l, l); res.Inserted != 1 || res.Duplicates != 1 {
		t.Fatalf("a batch with two copies: %+v", res)
	}
	l.ListenedAt = "1700000000.0"
	if res := f.ingest(t, 1, listen.OriginAPI, l); res.Inserted != 0 || res.Duplicates != 1 {
		t.Fatalf("the API copy: %+v", res)
	}
	if res := f.ingest(t, 2, listen.OriginAPI, l); res.Inserted != 1 {
		t.Fatalf("another account's copy: %+v", res)
	}
	got := sqlStrings(t, f.db, "SELECT account_id || ' ' || origin FROM listens ORDER BY id")
	if want := []string{"1 export", "2 api"}; !slices.Equal(got, want) {
		t.Fatalf("listens %q, want %q", got, want)
	}
	if n := sqlInt(t, f.db, "SELECT count(*) FROM tracks"); n != 1 {
		t.Fatalf("%d tracks, want 1 (shared catalog)", n)
	}
}

// TestIngestBumpsGenerationOnce: a batch that stores listens bumps db_generation once; re-ingesting it doesn't.
func TestIngestBumpsGenerationOnce(t *testing.T) {
	f := newFixture(t)
	batch := []listen.Raw{rawListen(1, "a", "A", "T"), rawListen(2, "b", "B", "U"), rawListen(3, "c", "C", "V")}
	f.ingest(t, 1, listen.OriginExport, batch...)
	if g, _ := f.store.DBGeneration(t.Context()); g != 1 {
		t.Fatalf("generation %d after one batch, want 1", g)
	}
	if res := f.ingest(t, 1, listen.OriginExport, batch...); res.Duplicates != 3 {
		t.Fatalf("re-ingest: %+v", res)
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != 1 {
		t.Fatalf("generation %d after a no-op re-ingest, want 1", g)
	}
}

func TestIngestRefusesAnotherKeyVersion(t *testing.T) {
	f := newFixture(t)
	sqlExec(t, f.db, `UPDATE settings SET value = '2' WHERE key = 'key_version'`)
	_, err := f.svc.IngestBatch(t.Context(), 1, listen.OriginExport, []listen.Raw{rawListen(1, "a", "A", "T")})
	if !errors.Is(err, ErrKeyVersion) {
		t.Fatalf("err = %v, want ErrKeyVersion", err)
	}
	if n := sqlInt(t, f.db, "SELECT count(*) FROM listens"); n != 0 {
		t.Fatalf("%d listens stored", n)
	}
}

func TestIngestRefusesBadArguments(t *testing.T) {
	f := newFixture(t)
	one := []listen.Raw{rawListen(1, "a", "A", "T")}
	if _, err := f.svc.IngestBatch(t.Context(), 1, "file", one); err == nil {
		t.Error("an unknown origin was accepted")
	}
	if _, err := f.svc.IngestBatch(t.Context(), 99, listen.OriginExport, one); err == nil {
		t.Error("an unknown account was accepted")
	}
	// An unknown zone, UTC by another name, the process's zone, and names only the host's zoneinfo resolves.
	for _, zone := range []string{`"Mars/Olympus"`, `""`, `"Local"`, `"localtime"`, `"Europe/./Ljubljana"`} {
		sqlExec(t, f.db, `UPDATE settings SET value = '`+zone+`' WHERE key = 'timezone'`)
		if _, err := f.svc.IngestBatch(t.Context(), 1, listen.OriginExport, one); err == nil {
			t.Errorf("the timezone setting %s was accepted", zone)
		}
	}
	if n := sqlInt(t, f.db, "SELECT count(*) FROM listens"); n != 0 {
		t.Fatalf("%d listens stored", n)
	}
}

// TestIngestLogsCountsOnly: the batch's log line has counts, never a submitted value (ADR-0020).
func TestIngestLogsCountsOnly(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "secret-msid", "Secret Artist", "Secret Track"),
		rawListen(2, "m", "Secret Artist", ""))
	out := f.log.String()
	for _, s := range []string{"Secret", "secret-msid"} {
		if strings.Contains(out, s) {
			t.Fatalf("the log holds %q:\n%s", s, out)
		}
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &line); err != nil {
		t.Fatalf("one JSON line expected: %v\n%s", err, out)
	}
	if line["inserted"] != float64(1) || line["rejected"].(map[string]any)["blank_track_name"] != float64(1) {
		t.Fatalf("log line %v", line)
	}
}

// TestIngestBoundsOptionalNumbers (review): a duration_ms outside (0, 24 h] or an inserted_at outside the
// listened_at range is stored as unknown (NULL): a sum of durations must not overflow or go negative.
func TestIngestBoundsOptionalNumbers(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		duration, inserted int64
		want               string
	}{
		{200_000, 1_700_000_100, "200000 1700000100"},
		{86_400_000, 0, "86400000 NULL"},
		{86_400_001, -1, "NULL NULL"},
		{-5, listen.MaxListenedAt, "NULL NULL"},
		{9_000_000_000_000_000_000, 1, "NULL 1"},
	}
	for i, c := range cases {
		l := rawListen(int64(1_700_000_000+i), "m", "A", "T")
		l.DurationMS, l.InsertedAt = c.duration, c.inserted
		f.ingest(t, 1, listen.OriginExport, l)
	}
	got := sqlStrings(t, f.db, "SELECT ifnull(duration_ms, 'NULL') || ' ' || ifnull(inserted_at, 'NULL') FROM listens ORDER BY id")
	for i, c := range cases {
		if got[i] != c.want {
			t.Errorf("duration %d, inserted_at %d: stored %q, want %q", c.duration, c.inserted, got[i], c.want)
		}
	}
}
