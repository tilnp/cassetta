package sqlite

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/persistence"
)

// AfterBulkWrite refreshes the planner's statistics after a bulk write (ADR-0003): ANALYZE after an operation that
// rewrote much of the data, PRAGMA optimize after an incremental one.
func (s *Store) AfterBulkWrite(ctx context.Context, kind persistence.BulkKind) error {
	var query string
	switch kind {
	case persistence.BulkImport, persistence.BulkSwap, persistence.BulkRestore, persistence.BulkRebuild,
		persistence.BulkTimezone:
		query = "ANALYZE"
	case persistence.BulkSync, persistence.BulkApply:
		query = "PRAGMA optimize"
	default:
		return fmt.Errorf("sqlite: unknown bulk write kind %q", kind)
	}
	if err := s.bulkExec(ctx, query); err != nil {
		return s.writeError(fmt.Errorf("sqlite: after %s: %w", kind, err))
	}
	return nil
}

// reloadStatistics changes the schema and changes it back. SQLite loads the planner's statistics (sqlite_stat1,
// sqlite_stat4) with the schema, and ANALYZE refilling existing tables doesn't change the schema cookie: without
// this the read pool would plan with the statistics it first loaded until the process restarts. A changed cookie
// makes every connection reload the schema, statistics included, before its next statement.
var reloadStatistics = []string{
	"CREATE VIEW cassetta_reload_statistics AS SELECT 1",
	"DROP VIEW cassetta_reload_statistics",
}

// maintain runs a maintenance statement on the writer, then makes every connection load the new statistics, in
// one transaction.
func (s *Store) maintain(ctx context.Context, query string) (err error) {
	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	for _, q := range append([]string{query}, reloadStatistics...) {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
