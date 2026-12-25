package sqlite_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.BackupSource = (*sqlite.Store)(nil)

// TestBackupSnapshot: everything a backup reads comes from one state of the database, whatever is written meanwhile, and as
// it is stored (ADR-0019).
func TestBackupSnapshot(t *testing.T) {
	db := catalogFixture(t)
	exec(t, db, `UPDATE listens SET inserted_at = 1, release_name = 'R', release_artist_name = 'RA', artist_names = '["A","B"]',
		  release_group_mbid = 'rg', duration_ms = 2, recording_mbid = 'r', release_mbid = 're', caa_release_mbid = 'c', artist_mbids = '["x"]',
		  mb_artists = '[{"artist_credit_name":"A","artist_mbid":"x","join_phrase":""}]' WHERE id = 1`,
		`INSERT INTO sync_runs (id, account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected, lb_count, local_count)
		  VALUES (2, 1, 'full', 'ok', 5, 6, 1, 2, 3, 4, '{"malformed":7}', 8, 9)`,
		`INSERT INTO sync_runs (id, account_id, mode, status, started_at, finished_at, error) VALUES (3, 2, 'incremental', 'failed', 7, 8, 'internal')`,
		`INSERT INTO settings (key, value) VALUES ('timezone', '"UTC"')`)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())

	err := s.Snapshot(t.Context(), func(tx persistence.BackupTx) error {
		accounts, err := tx.Accounts(t.Context())
		if err != nil {
			return err
		}
		if want := []persistence.Account{
			{ID: 1, LBUsername: "a", CreatedAt: time.Unix(0, 0), IsCurrent: true}, {ID: 2, LBUsername: "b", CreatedAt: time.Unix(0, 0)},
		}; !reflect.DeepEqual(accounts, want) {
			t.Errorf("accounts %+v, want %+v", accounts, want)
		}
		exec(t, db, `INSERT INTO accounts (lb_username, created_at) VALUES ('later', 0)`, `UPDATE settings SET value = '"later"'`,
			`UPDATE sync_runs SET status = 'ok', finished_at = 1 WHERE id = 1`, `DELETE FROM listens WHERE id = 2`,
			`UPDATE listens SET recording_mbid = 'later'`)

		settings, err := tx.Settings(t.Context())
		if err != nil {
			return err
		}
		if len(settings) != 1 || string(settings["timezone"]) != `"UTC"` {
			t.Errorf("settings %s", settings)
		}
		runs, err := tx.FinishedSyncRuns(t.Context())
		if err != nil {
			return err
		}
		if want := []persistence.SyncRun{
			{
				ID: 2, AccountID: 1, Mode: persistence.SyncFull, Status: persistence.SyncOK, StartedAt: time.Unix(5, 0), FinishedAt: time.Unix(6, 0),
				SyncCounts:     persistence.SyncCounts{Fetched: 1, Inserted: 2, Updated: 3, Vanished: 4, Rejected: map[listen.Reason]int64{listen.ReasonMalformed: 7}},
				Reconciliation: &persistence.Reconciliation{LBCount: 8, LocalCount: 9},
			},
			{
				ID: 3, AccountID: 2, Mode: persistence.SyncIncremental, Status: persistence.SyncFailed, StartedAt: time.Unix(7, 0),
				FinishedAt: time.Unix(8, 0), Error: "internal",
			},
		}; !reflect.DeepEqual(runs, want) {
			t.Errorf("sync runs\n%+v\nwant\n%+v", runs, want)
		}
		var listens []persistence.StoredRaw
		if err := tx.EachListen(t.Context(), func(l persistence.StoredRaw) error { listens = append(listens, l); return nil }); err != nil {
			return err
		}
		if want := []persistence.StoredRaw{
			{
				AccountID: 1, Origin: listen.OriginExport, ListenedAt: 100, RecordingMSID: "m", InsertedAt: 1, ArtistName: "A, B", TrackName: "T",
				ReleaseName: "R", ReleaseArtistName: "RA", ArtistNames: `["A","B"]`, ReleaseGroupMBID: "rg", DurationMS: 2,
				Mapping: persistence.MappingColumns{
					RecordingMBID: "r", ReleaseMBID: "re", CAAReleaseMBID: "c", ArtistMBIDs: `["x"]`,
					MBArtists: `[{"artist_credit_name":"A","artist_mbid":"x","join_phrase":""}]`,
				},
			},
			{AccountID: 2, Origin: listen.OriginAPI, ListenedAt: 100, RecordingMSID: "m", ArtistName: "A, B", TrackName: "T"},
		}; !reflect.DeepEqual(listens, want) {
			t.Errorf("listens\n%+v\nwant\n%+v", listens, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestBackupSnapshotStops: an error of the reader ends the listens at once and the snapshot with it.
func TestBackupSnapshotStops(t *testing.T) {
	db := catalogFixture(t)
	own, n := errors.New("the reader's"), 0
	err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).Snapshot(t.Context(), func(tx persistence.BackupTx) error {
		return tx.EachListen(t.Context(), func(persistence.StoredRaw) error { n++; return own })
	})
	if err != own || n != 1 { //nolint:errorlint // as it is
		t.Errorf("Snapshot = %v after %d listens, want the reader's error after 1", err, n)
	}
	if open := db.Read.Stats().InUse; open != 0 {
		t.Errorf("%d read connections still in use", open)
	}
}
