package persistence

import "context"

// Tx is one write transaction on the single writer (ADR-0003).
type Tx interface {
	// StatsChanged records that the transaction changes a statistic; its commit then bumps db_generation once, in
	// the same transaction (ADR-0013).
	StatsChanged()
}

// Writer runs write transactions and reads the cache generation.
type Writer interface {
	// Write runs fn in one write transaction: committed when fn returns nil, rolled back otherwise.
	Write(ctx context.Context, fn func(Tx) error) error
	// DBGeneration reads db_generation from the database (ADR-0013), so a bump by another process is seen too.
	DBGeneration(ctx context.Context) (int64, error)
}
