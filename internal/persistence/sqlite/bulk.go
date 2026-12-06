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
		return fmt.Errorf("sqlite: after %s: %w", kind, err)
	}
	return nil
}
