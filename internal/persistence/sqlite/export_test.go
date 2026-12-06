package sqlite

import "context"

// SetBulkExec replaces the statement runner of AfterBulkWrite, so a test can record what runs.
func SetBulkExec(s *Store, exec func(ctx context.Context, query string) error) { s.bulkExec = exec }
