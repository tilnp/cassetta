package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// ArtistByKey is the artist that owns key.
func (t *Tx) ArtistByKey(ctx context.Context, key string) (persistence.Entity, bool, error) {
	r, err := t.q.ArtistByKey(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Entity{}, false, nil
	}
	if err != nil {
		return persistence.Entity{}, false, fmt.Errorf("sqlite: artist by key: %w", err)
	}
	return persistence.Entity{ID: r.ID, Name: r.Name, Locked: r.NameLocked == 1}, true, nil
}

// CreateArtist creates an artist with its first key.
func (t *Tx) CreateArtist(ctx context.Context, key, name string, now time.Time) (persistence.Entity, error) {
	id, err := t.q.CreateArtist(ctx, sqlcgen.CreateArtistParams{Name: name, CreatedAt: now.Unix()})
	if err != nil {
		return persistence.Entity{}, fmt.Errorf("sqlite: create artist: %w", err)
	}
	if err := t.q.AddArtistKey(ctx, sqlcgen.AddArtistKeyParams{Key: key, ArtistID: id}); err != nil {
		return persistence.Entity{}, fmt.Errorf("sqlite: add artist key: %w", err)
	}
	return persistence.Entity{ID: id, Name: name}, nil
}
