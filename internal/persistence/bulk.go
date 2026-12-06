package persistence

import "context"

// BulkKind names a write that changed many rows, for AfterBulkWrite (ADR-0003).
type BulkKind string

// Bulk kinds. The first five rewrite a large share of the data: the planner's statistics are rebuilt (ANALYZE).
// The last two change little: SQLite decides whether anything needs analyzing (PRAGMA optimize).
const (
	BulkImport   BulkKind = "import"
	BulkSwap     BulkKind = "swap" // a full or range sync's swap
	BulkRestore  BulkKind = "restore"
	BulkRebuild  BulkKind = "rebuild"
	BulkTimezone BulkKind = "timezone"
	BulkSync     BulkKind = "sync" // an incremental sync
	BulkApply    BulkKind = "apply"
)

// Maintainer refreshes the query planner's statistics, whose index choice depends on them (ADR-0013), for every
// connection: the read pool's too.
type Maintainer interface {
	// AfterBulkWrite runs after the write's transaction committed, never inside Writer.Write: it needs the writer.
	AfterBulkWrite(ctx context.Context, kind BulkKind) error
}
