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
}
