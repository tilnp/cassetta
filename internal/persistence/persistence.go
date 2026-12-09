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
	// NewestCoveredListenedAt is the newest listened_at a sync of the account is known to have covered: of a listen
	// listened at or before the start of its latest ok incremental or full sync, or, before any, of its newest
	// exported listen; never one dated after now or after its own submission (a client's clock ahead), which no
	// sync covered, nor by a sync that started after now (the server's clock ahead then). A failed sync's
	// pages don't count, so the next one fetches past them (ADR-0017). found is false when there is none.
	NewestCoveredListenedAt(ctx context.Context, accountID, now int64) (ts int64, found bool, err error)
	// CountListens is how many listens the account has.
	CountListens(ctx context.Context, accountID int64) (int64, error)
}
