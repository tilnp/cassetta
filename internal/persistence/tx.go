package persistence

import (
	"context"
	"time"
)

// Tx is one write transaction on the single writer (ADR-0003).
type Tx interface {
	// StatsChanged records that the transaction changes a statistic; its commit then bumps db_generation once, in
	// the same transaction (ADR-0013).
	StatsChanged()
	CatalogTx
}

// Writer runs write transactions and reads the cache generation.
type Writer interface {
	// Write runs fn in one write transaction: committed when fn returns nil, rolled back otherwise.
	Write(ctx context.Context, fn func(Tx) error) error
	// DBGeneration reads db_generation from the database (ADR-0013), so a bump by another process is seen too.
	DBGeneration(ctx context.Context) (int64, error)
}

// Entity is a catalog row (artist, release or track) with its display name.
type Entity struct {
	ID     int64
	Name   string // the display name (artists.name, releases.title, tracks.title)
	Locked bool   // an admin rename: ingest never changes the name
}

// CatalogTx finds and creates catalog entities by their match keys (ADR-0007). Keys come from domain/keys only.
type CatalogTx interface {
	// ArtistByKey is the artist that key belongs to; found is false when no artist has it.
	ArtistByKey(ctx context.Context, key string) (a Entity, found bool, err error)
	// CreateArtist creates an artist named name with key as its first key.
	CreateArtist(ctx context.Context, key, name string, now time.Time) (Entity, error)
}
