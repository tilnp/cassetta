package sqlite

import "context"

// SetBulkExec replaces the statement runner of AfterBulkWrite, so a test can record what runs.
func SetBulkExec(s *Store, exec func(ctx context.Context, query string) error) { s.bulkExec = exec }

// SetRebuildChunk sets how many listens RebuildLocalTS reads at a time.
func SetRebuildChunk(n int64) (restore func()) {
	old := rebuildChunk
	rebuildChunk = n
	return func() { rebuildChunk = old }
}
