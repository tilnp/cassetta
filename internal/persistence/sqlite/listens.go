package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// FindListen is the stored listen with this identity (ADR-0006).
func (t *Tx) FindListen(ctx context.Context, accountID, listenedAt int64, msid string) (persistence.StoredListen, bool, error) {
	r, err := t.q.FindListen(ctx, sqlcgen.FindListenParams{AccountID: accountID, ListenedAt: listenedAt, RecordingMsid: msid})
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.StoredListen{}, false, nil
	}
	if err != nil {
		return persistence.StoredListen{}, false, fmt.Errorf("sqlite: find listen: %w", err)
	}
	return persistence.StoredListen{ID: r.ID, Mapping: persistence.MappingColumns{
		RecordingMBID: r.RecordingMbid.String, ReleaseMBID: r.ReleaseMbid.String, CAAReleaseMBID: r.CaaReleaseMbid.String,
		ArtistMBIDs: r.ArtistMbids.String, MBArtists: r.MbArtists.String,
	}}, true, nil
}

// InsertListen inserts a new listen; "" and 0 become NULL where the column allows it.
func (t *Tx) InsertListen(ctx context.Context, l persistence.NewListen) (int64, error) {
	id, err := t.q.InsertListen(ctx, sqlcgen.InsertListenParams{
		AccountID: l.AccountID, ListenedAt: l.ListenedAt, RecordingMsid: l.RecordingMSID,
		InsertedAt: nullInt(l.InsertedAt), ArtistName: l.ArtistName, TrackName: l.TrackName,
		ReleaseName: nullString(l.ReleaseName), ReleaseArtistName: nullString(l.ReleaseArtistName),
		ArtistNames: nullString(l.ArtistNames), ReleaseGroupMbid: nullString(l.ReleaseGroupMBID),
		DurationMs: nullInt(l.DurationMS), Origin: string(l.Origin),
		RecordingMbid: nullString(l.Mapping.RecordingMBID), ReleaseMbid: nullString(l.Mapping.ReleaseMBID),
		CaaReleaseMbid: nullString(l.Mapping.CAAReleaseMBID), ArtistMbids: nullString(l.Mapping.ArtistMBIDs),
		MbArtists: nullString(l.Mapping.MBArtists),
		LocalTs:   l.LocalTS, TrackID: l.TrackID, ReleaseID: nullInt(l.ReleaseID), CreditID: l.CreditID,
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: insert listen: %w", err)
	}
	return id, nil
}

// Setting is key's value inside the transaction.
func (t *Tx) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	return setting(ctx, t.q, key)
}

// errBadOverride never quotes the stored value.
var errBadOverride = errors.New("sqlite: a credit split override is not a JSON list of names")

// CreditOverrides reads every split override.
func (t *Tx) CreditOverrides(ctx context.Context) (map[string][]string, error) {
	rows, err := t.q.CreditOverrides(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: credit overrides: %w", err)
	}
	out := make(map[string][]string, len(rows))
	for _, r := range rows {
		var names []string
		if err := json.Unmarshal([]byte(r.Names), &names); err != nil {
			return nil, errBadOverride
		}
		out[r.RawName] = names
	}
	return out, nil
}

// nullInt stores 0 as NULL.
func nullInt(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: n != 0} }

// ListenSubmitted reads a stored listen's submitted columns and resolved ids.
func (t *Tx) ListenSubmitted(ctx context.Context, id int64) (persistence.Submitted, error) {
	r, err := t.q.ListenSubmitted(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Submitted{}, fmt.Errorf("sqlite: listen %d: %w", id, errs.ErrNotFound)
	}
	if err != nil {
		return persistence.Submitted{}, fmt.Errorf("sqlite: listen submitted: %w", err)
	}
	return persistence.Submitted{
		ArtistName: r.ArtistName, TrackName: r.TrackName, ReleaseName: r.ReleaseName.String,
		ReleaseArtistName: r.ReleaseArtistName.String, ArtistNames: r.ArtistNames.String,
		ReleaseGroupMBID: r.ReleaseGroupMbid.String,
		Resolution:       persistence.Resolution{TrackID: r.TrackID, ReleaseID: r.ReleaseID.Int64, CreditID: r.CreditID},
	}, nil
}

// DeleteListen deletes a listen and returns what it resolved to.
func (t *Tx) DeleteListen(ctx context.Context, id int64) (persistence.Resolution, error) {
	r, err := t.q.DeleteListen(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Resolution{}, fmt.Errorf("sqlite: listen %d: %w", id, errs.ErrNotFound)
	}
	if err != nil {
		return persistence.Resolution{}, fmt.Errorf("sqlite: delete listen: %w", err)
	}
	return persistence.Resolution{TrackID: r.TrackID, ReleaseID: r.ReleaseID.Int64, CreditID: r.CreditID}, nil
}

// Reresolve stores a listen's new LB mapping and resolved ids; the submitted columns stay as they are.
func (t *Tx) Reresolve(ctx context.Context, id int64, m persistence.MappingColumns, ids persistence.Resolution) error {
	if err := t.q.Reresolve(ctx, sqlcgen.ReresolveParams{
		RecordingMbid: nullString(m.RecordingMBID), ReleaseMbid: nullString(m.ReleaseMBID),
		CaaReleaseMbid: nullString(m.CAAReleaseMBID), ArtistMbids: nullString(m.ArtistMBIDs),
		MbArtists: nullString(m.MBArtists), TrackID: ids.TrackID, ReleaseID: nullInt(ids.ReleaseID),
		CreditID: ids.CreditID, ID: id,
	}); err != nil {
		return fmt.Errorf("sqlite: re-resolve listen: %w", err)
	}
	return nil
}

// RecomputeExcluded sets bit 2 of each listen's excluded from the visibility of its entities (ADR-0012), writing
// only the rows whose bit changes.
func (t *Tx) RecomputeExcluded(ctx context.Context, listenIDs []int64) error {
	if len(listenIDs) == 0 {
		return nil
	}
	ids := idList(listenIDs)
	if err := t.q.SetExcludedByEntity(ctx, ids); err != nil {
		return fmt.Errorf("sqlite: recompute excluded: %w", err)
	}
	if err := t.q.ClearExcludedByEntity(ctx, ids); err != nil {
		return fmt.Errorf("sqlite: recompute excluded: %w", err)
	}
	return nil
}

// idList encodes ids as a JSON array, for json_each: one prepared statement for any number of ids.
func idList(ids []int64) string {
	b := make([]byte, 0, len(ids)*8+2)
	b = append(b, '[')
	for i, id := range ids {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(b, id, 10)
	}
	return string(append(b, ']'))
}

// releaseInputs is written here and not in queries/: sqlc's code would read every row into a slice.
const releaseInputs = `SELECT DISTINCT artist_name, track_name, coalesce(release_name, ''), coalesce(release_artist_name, ''),
	coalesce(artist_names, ''), coalesce(mb_artists, '')
FROM listens
WHERE account_id IN (SELECT id FROM accounts) AND release_id = ?`

// EachReleaseInput calls fn with the distinct stored inputs of a release's listens, one at a time.
func (t *Tx) EachReleaseInput(ctx context.Context, releaseID int64, fn func(persistence.ReleaseInput) (bool, error)) error {
	rows, err := t.tx.QueryContext(ctx, releaseInputs, releaseID)
	if err != nil {
		return fmt.Errorf("sqlite: release inputs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var in persistence.ReleaseInput
		if err := rows.Scan(&in.ArtistName, &in.TrackName, &in.ReleaseName, &in.ReleaseArtistName, &in.ArtistNames,
			&in.MBArtists); err != nil {
			return fmt.Errorf("sqlite: release inputs: %w", err)
		}
		if more, err := fn(in); err != nil || !more {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite: release inputs: %w", err)
	}
	return nil
}

// chunkSize is how many rows a chunked read takes at a time. RebuildLocalTS needs chunks: the writer connection
// can't update while a result set is open on it.
var chunkSize int64 = 10_000

// RebuildLocalTS rewrites local_ts chunk by chunk in id order, writing only the rows that change: local_ts is in
// every covering index.
func (t *Tx) RebuildLocalTS(ctx context.Context, localTS func(listenedAt int64) int64) (int, error) {
	changed := 0
	for after := int64(0); ; {
		rows, err := t.q.ListenTimes(ctx, sqlcgen.ListenTimesParams{ID: after, Limit: chunkSize})
		if err != nil {
			return changed, fmt.Errorf("sqlite: rebuild local_ts: %w", err)
		}
		for _, r := range rows {
			if want := localTS(r.ListenedAt); want != r.LocalTs {
				if err := t.q.SetLocalTS(ctx, sqlcgen.SetLocalTSParams{LocalTs: want, ID: r.ID}); err != nil {
					return changed, fmt.Errorf("sqlite: rebuild local_ts: %w", err)
				}
				changed++
			}
		}
		if int64(len(rows)) < chunkSize {
			return changed, nil
		}
		after = rows[len(rows)-1].ID
	}
}
