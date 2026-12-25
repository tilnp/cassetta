package backup_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/synth"
)

// source is a database as Cassetta fills it: two accounts, imported and synced listens, unusual values, finished runs.
func source(t testing.TB, listens int) (*sqlite.Store, *sqlite.DB) {
	t.Helper()
	store, db := testStore(t)
	ctx := t.Context()
	if err := settings.Seed(ctx, store, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(ctx, persistence.SettingTimezone, json.RawMessage(`"Europe/Ljubljana"`)); err != nil {
		t.Fatal(err)
	}
	old, err1 := store.CreateAccount(ctx, "alice", false, time.Unix(5, 0))
	cur, err2 := store.CreateAccount(ctx, "Rob \u017e", true, time.Unix(6, 0))
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	ing := ingest.NewService(store, slog.New(slog.DiscardHandler))
	put := func(account int64, origin listen.Origin, batch []listen.Raw) {
		t.Helper()
		res, err := ing.IngestBatch(ctx, account, origin, batch)
		if err != nil || res.Inserted != len(batch) {
			t.Fatalf("ingest: %+v, %v", res, err)
		}
	}
	cfg := synth.Demo(1, time.Unix(1_700_000_000, 0))
	cfg.Listens = listens
	all := slices.Collect(cfg.Listen)
	put(cur.ID, listen.OriginExport, all[:len(all)/2])
	put(old.ID, listen.OriginExport, all[:10])
	put(cur.ID, listen.OriginAPI, all[len(all)/2:])
	put(cur.ID, listen.OriginAPI, []listen.Raw{
		{ListenedAt: "0", RecordingMSID: " x ", ArtistName: " A\u0301 & <B>\u2028\t", TrackName: "\U0001F3B5 (feat. \u00c5ngstr\u00f6m)", InsertedAt: 7},
		{
			ListenedAt: json.Number(strconv.Itoa(listen.MaxListenedAt - 1)), RecordingMSID: "\"\\\u0000", ArtistName: "Duo", TrackName: "T", ReleaseName: "R",
			ReleaseArtistName: "Various Artists", ArtistNames: []string{"D", "", "Uo, <x>"}, ReleaseGroupMBID: "not an mbid", DurationMS: listen.MaxDurationMS,
			Mapping: listen.Mapping{
				RecordingMBID: "r", ReleaseMBID: "l", CAAReleaseMBID: "c", ArtistMBIDs: []string{"a", "b"},
				MBArtists: []credits.MBArtist{{CreditName: "D", MBID: "a", JoinPhrase: " \u00d7 "}, {CreditName: "Uo", MBID: ""}},
			},
		},
	})
	for _, r := range []persistence.SyncRun{
		{
			Mode: persistence.SyncFull, Status: persistence.SyncOK, Reconciliation: &persistence.Reconciliation{LBCount: 3, LocalCount: 4},
			SyncCounts: persistence.SyncCounts{Fetched: 1, Inserted: 2, Updated: 3, Vanished: 4, Rejected: map[listen.Reason]int64{listen.ReasonMalformed: 5}},
		},
		{Mode: persistence.SyncIncremental, Status: persistence.SyncFailed, Error: "rate_limited"},
		{Mode: persistence.SyncRange, Status: persistence.SyncSkipped},
	} {
		r.AccountID, r.StartedAt, r.FinishedAt = cur.ID, time.Unix(9, 0), time.Unix(8, 0) // the clock was set back meanwhile
		if err := store.AddSyncRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	return store, db
}

func written(t testing.TB, src persistence.BackupSource) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := backup.Write(t.Context(), src, &buf, backup.WriteOptions{Now: testNow}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func opened(t testing.TB, b []byte) *backupfile.Archive {
	t.Helper()
	a, err := backupfile.Open(bytes.NewReader(b), int64(len(b)), backupfile.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TestRoundTrip: everything a backup holds is in the restored database byte for byte, so a backup of that one is the same.
func TestRoundTrip(t *testing.T) {
	src, _ := source(t, 1500)
	first := written(t, src)
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), opened(t, first), fresh); err != nil {
		t.Fatal(err)
	}
	want, got := contents(t, first), contents(t, written(t, fresh.(*sqlite.Fresh)))
	if len(want["listens/000001.ndjson"]) < 100_000 || !slices.Equal(slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(got))) {
		t.Fatalf("files %v and %v", slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(got)))
	}
	for name := range want {
		if want[name] != got[name] {
			w, g := strings.Split(want[name], "\n"), strings.Split(got[name], "\n")
			for i := range min(len(w), len(g)) {
				if w[i] != g[i] {
					t.Errorf("%s, line %d:\n%s\nwant\n%s", name, i+1, g[i], w[i])
					break
				}
			}
			t.Errorf("%s: %d lines, want %d", name, len(g), len(w))
		}
	}
	if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
		t.Errorf("invariants %v, %v", v, err)
	}
}

// TestRestoreRefusesListensAndRuns: what no database could have held fails the restore, instead of being left out.
func TestRestoreRefusesListensAndRuns(t *testing.T) {
	ok := backupfile.Listen{Account: 7, Origin: "api", ListenedAt: 100, RecordingMSID: "m", ArtistName: "A", TrackName: "T"}
	run := backupfile.SyncRun{Account: 7, Mode: "full", Status: "ok", StartedAt: 1, FinishedAt: 2}
	remapped := with(ok, func(l *backupfile.Listen) { l.Mapping.RecordingMBID = "x" })
	if err := backup.Fill(t.Context(), file(t, rob, zone, run, ok), freshStore(t)); err != nil {
		t.Fatalf("the plain one: %v", err)
	}
	for name, records := range map[string][]any{
		"a listen twice":                  {ok, ok},
		"a listen twice, remapped":        {ok, remapped},
		"of an unknown account":           {with(ok, func(l *backupfile.Listen) { l.Account = 8 })},
		"of an unknown origin":            {with(ok, func(l *backupfile.Listen) { l.Origin = "file" })},
		"without an msid":                 {with(ok, func(l *backupfile.Listen) { l.RecordingMSID = " " })},
		"with a blank artist":             {with(ok, func(l *backupfile.Listen) { l.ArtistName = "\u00a0" })},
		"with a blank track":              {with(ok, func(l *backupfile.Listen) { l.TrackName = "" })},
		"before 1970":                     {with(ok, func(l *backupfile.Listen) { l.ListenedAt = -1 })},
		"after 9999":                      {with(ok, func(l *backupfile.Listen) { l.ListenedAt = listen.MaxListenedAt })},
		"with an impossible duration":     {with(ok, func(l *backupfile.Listen) { l.DurationMS = listen.MaxDurationMS + 1 })},
		"inserted before 1970":            {with(ok, func(l *backupfile.Listen) { l.InsertedAt = -1 })},
		"over the size limit":             {with(ok, func(l *backupfile.Listen) { l.ReleaseName = strings.Repeat("x", listen.MaxSubmittedBytes) })},
		"with a long list of empty names": {with(ok, func(l *backupfile.Listen) { l.ArtistNames = make([]string, listen.MaxSubmittedBytes/3) })},
		"a run of an unknown account":     {with(run, func(r *backupfile.SyncRun) { r.Account = 8 })},
		"a run of an unknown mode":        {with(run, func(r *backupfile.SyncRun) { r.Mode = "turbo" })},
		"a running run":                   {with(run, func(r *backupfile.SyncRun) { r.Status = "running" })},
		"a run before 1970":               {with(run, func(r *backupfile.SyncRun) { r.StartedAt = -1 })},
		"a run ending after 9999":         {with(run, func(r *backupfile.SyncRun) { r.FinishedAt = 1 << 50 })},
		"a run with a negative count":     {with(run, func(r *backupfile.SyncRun) { r.Vanished = -1 })},
		"a run with another reason":       {with(run, func(r *backupfile.SyncRun) { r.Rejected = map[string]int64{"taste": 1} })},
		"a negative reconciliation":       {with(run, func(r *backupfile.SyncRun) { r.Reconciled = &backupfile.Reconciled{LBCount: -1} })},
		"a good run with an error":        {with(run, func(r *backupfile.SyncRun) { r.Error = "internal" })},
		"a failed run without one":        {with(run, func(r *backupfile.SyncRun) { r.Status = "failed" })},
		"a failed run with a text":        {with(run, func(r *backupfile.SyncRun) { r.Status, r.Error = "failed", "It <b>broke</b>" })},
	} {
		if err := backup.Fill(t.Context(), file(t, slices.Concat([]any{rob, zone}, records)...), freshStore(t)); !errors.Is(err, backupfile.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func with[T any](v T, change func(*T)) T {
	change(&v)
	return v
}
