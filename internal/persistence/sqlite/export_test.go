package sqlite

import "context"

// SetBulkExec replaces the statement runner of AfterBulkWrite, so a test can record what runs.
func SetBulkExec(s *Store, exec func(ctx context.Context, query string) error) { s.bulkExec = exec }

// SetChunkSize sets how many rows a chunked read takes at a time.
func SetChunkSize(n int64) (restore func()) {
	old := chunkSize
	chunkSize = n
	return func() { chunkSize = old }
}
