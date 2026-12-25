package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Check runs fn in one read transaction on the read pool: in WAL mode its snapshot holds until it ends.
func (s *Store) Check(ctx context.Context, fn func(persistence.CheckTx) error) error {
	tx, err := s.db.Read.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: check: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // read-only: nothing to keep
	return fn(&checkTx{tx: tx, q: sqlcgen.New(tx)})
}

type checkTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

// Violations runs every SQL-checked invariant.
func (c *checkTx) Violations(ctx context.Context) (map[string][]int64, error) {
	out := map[string][]int64{}
	if err := c.foreignKeys(ctx, out); err != nil {
		return nil, err
	}
	for name, query := range map[string]func(context.Context) ([]int64, error){
		"credit_without_artists": c.q.CreditsWithoutArtists,
		"credit_primary":         c.q.CreditPrimaryMismatches,
		"orphan_track":           c.q.OrphanTracks,
		"orphan_release":         c.q.OrphanReleases,
		"orphan_credit":          c.q.OrphanCredits,
		"orphan_artist":          c.q.OrphanArtists,
		"excluded_bit":           c.q.ExcludedMismatches,
		"current_account":        c.q.CurrentAccountsIfMany,

		"cover_mbid":                c.q.CoversWithoutAnMBID,
		"cover_hidden_album:track":  c.q.TrackCoversFromHiddenAlbums,
		"cover_hidden_album:artist": c.q.ArtistCoversFromHiddenAlbums,
	} {
		ids, err := query(ctx)
		if err != nil {
			return nil, fmt.Errorf("sqlite: check %s: %w", name, err)
		}
		if len(ids) > 0 {
			out[name] = ids
		}
	}
	orphans, err := c.q.MBIDOrphans(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: check MBIDs: %w", err)
	}
	for _, o := range orphans {
		out["mbid_orphan:"+o.Kind] = append(out["mbid_orphan:"+o.Kind], o.EntityID)
	}
	return out, nil
}

// foreignKeys adds the rows of foreign_key_check: every reference must point at an existing row (ADR-0003). The
// table-valued form, because the driver returns no rows for the PRAGMA statement inside a transaction. It returns
// a row per broken reference, so a row breaking two is listed once by DISTINCT. A table without rowids (the key
// tables, credit_artists) has no id to give: its violation is reported with none.
func (c *checkTx) foreignKeys(ctx context.Context, out map[string][]int64) error {
	rows, err := c.tx.QueryContext(ctx,
		`SELECT DISTINCT "table", rowid FROM pragma_foreign_key_check ORDER BY "table", rowid`)
	if err != nil {
		return fmt.Errorf("sqlite: foreign key check: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			table string
			rowid sql.NullInt64
		)
		if err := rows.Scan(&table, &rowid); err != nil {
			return fmt.Errorf("sqlite: foreign key check: %w", err)
		}
		name := "foreign_key:" + table
		if rowid.Valid {
			out[name] = append(out[name], rowid.Int64)
		} else if out[name] == nil {
			out[name] = []int64{}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite: foreign key check: %w", err)
	}
	return nil
}

// Setting reads a setting in the snapshot.
func (c *checkTx) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	return setting(ctx, c.q, key)
}

// EachCreditJSON reads the credits chunk by chunk.
func (c *checkTx) EachCreditJSON(ctx context.Context, fn func(id int64, artistNames, mbArtists, titleFeats string) error) error {
	for after := int64(0); ; {
		rows, err := c.q.CreditJSON(ctx, sqlcgen.CreditJSONParams{ID: after, Limit: chunkSize})
		if err != nil {
			return fmt.Errorf("sqlite: check credits: %w", err)
		}
		for _, r := range rows {
			if err := fn(r.ID, r.ArtistNames, r.MbArtists, r.TitleFeats); err != nil {
				return err
			}
		}
		if int64(len(rows)) < chunkSize {
			return nil
		}
		after = rows[len(rows)-1].ID
	}
}

// EachListenTime reads the listens chunk by chunk.
func (c *checkTx) EachListenTime(ctx context.Context, fn func(id, listenedAt, localTS int64) error) error {
	for after := int64(0); ; {
		rows, err := c.q.ListenTimes(ctx, sqlcgen.ListenTimesParams{ID: after, Limit: chunkSize})
		if err != nil {
			return fmt.Errorf("sqlite: check listens: %w", err)
		}
		for _, r := range rows {
			if err := fn(r.ID, r.ListenedAt, r.LocalTs); err != nil {
				return err
			}
		}
		if int64(len(rows)) < chunkSize {
			return nil
		}
		after = rows[len(rows)-1].ID
	}
}
