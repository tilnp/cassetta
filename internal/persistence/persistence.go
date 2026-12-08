// Package persistence holds the storage interfaces the services depend on (ADR-0002). persistence/sqlite implements
// them; only cmd/… wires the implementation in.
package persistence

import "context"

// HealthStore answers the readiness probe (ADR-0021).
type HealthStore interface {
	// Ping runs a trivial query.
	Ping(ctx context.Context) error
	// MigrationsCurrent reports whether the database's migration version is the binary's.
	MigrationsCurrent(ctx context.Context) (bool, error)
	// LastSync is the latest finished sync that wasn't skipped (see SyncStore).
	LastSync(ctx context.Context) (r SyncRun, found bool, err error)
}

// ListenReader answers what a sync reads about an account's listens, on the read pool.
type ListenReader interface {
	// NewestListenedAt is the account's newest listened_at; found is false when it has no listen.
	NewestListenedAt(ctx context.Context, accountID int64) (ts int64, found bool, err error)
	// CountListens is how many listens the account has.
	CountListens(ctx context.Context, accountID int64) (int64, error)
}
