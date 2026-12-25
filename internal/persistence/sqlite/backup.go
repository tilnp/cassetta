package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Snapshot runs fn in one read transaction on the read pool: in WAL mode its snapshot holds until it ends.
func (s *Store) Snapshot(ctx context.Context, fn func(persistence.BackupTx) error) error {
	tx, err := s.db.Read.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // read-only: nothing to keep
	return fn(&backupTx{tx: tx, q: sqlcgen.New(tx)})
}

type backupTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

// Accounts are all accounts.
func (b *backupTx) Accounts(ctx context.Context) ([]persistence.Account, error) {
	rows, err := b.q.Accounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: accounts: %w", err)
	}
	out := make([]persistence.Account, len(rows))
	for i, r := range rows {
		out[i] = persistence.Account{ID: r.ID, LBUsername: r.LbUsername, CreatedAt: time.Unix(r.CreatedAt, 0), IsCurrent: r.IsCurrent == 1}
	}
	return out, nil
}

// Settings are all settings.
func (b *backupTx) Settings(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := b.q.AllSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: settings: %w", err)
	}
	out := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r.Key] = json.RawMessage(r.Value)
	}
	return out, nil
}

// FinishedSyncRuns are the sync runs that ended.
func (b *backupTx) FinishedSyncRuns(ctx context.Context) ([]persistence.SyncRun, error) {
	rows, err := b.q.FinishedSyncRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: finished sync runs: %w", err)
	}
	return syncRuns(rows)
}

// rawListens is written here and not in queries/: sqlc's code would read every row into a slice.
const rawListens = `SELECT account_id, origin, listened_at, recording_msid, coalesce(inserted_at, 0), artist_name, track_name,
	coalesce(release_name, ''), coalesce(release_artist_name, ''), coalesce(artist_names, ''), coalesce(release_group_mbid, ''),
	coalesce(duration_ms, 0), coalesce(recording_mbid, ''), coalesce(release_mbid, ''), coalesce(caa_release_mbid, ''),
	coalesce(artist_mbids, ''), coalesce(mb_artists, '')
FROM listens ORDER BY id`

// EachListen calls fn with every listen, one at a time.
func (b *backupTx) EachListen(ctx context.Context, fn func(persistence.StoredRaw) error) error {
	rows, err := b.tx.QueryContext(ctx, rawListens)
	if err != nil {
		return fmt.Errorf("sqlite: raw listens: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			l      persistence.StoredRaw
			origin string
		)
		if err := rows.Scan(&l.AccountID, &origin, &l.ListenedAt, &l.RecordingMSID, &l.InsertedAt, &l.ArtistName, &l.TrackName,
			&l.ReleaseName, &l.ReleaseArtistName, &l.ArtistNames, &l.ReleaseGroupMBID, &l.DurationMS, &l.Mapping.RecordingMBID,
			&l.Mapping.ReleaseMBID, &l.Mapping.CAAReleaseMBID, &l.Mapping.ArtistMBIDs, &l.Mapping.MBArtists); err != nil {
			return fmt.Errorf("sqlite: raw listens: %w", err)
		}
		l.Origin = listen.Origin(origin)
		if err := fn(l); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite: raw listens: %w", err)
	}
	return nil
}
