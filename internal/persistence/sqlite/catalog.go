package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/resolve"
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

// CreditByIdentity is the credit with this identity (ADR-0008).
func (t *Tx) CreditByIdentity(ctx context.Context, id resolve.CreditIdentity) (int64, bool, error) {
	c, err := t.q.CreditByIdentity(ctx, sqlcgen.CreditByIdentityParams{
		RawName: id.RawName, ArtistNames: id.ArtistNames, MbArtists: id.MBArtists, TitleFeats: id.TitleFeats,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: credit by identity: %w", err)
	}
	return c, true, nil
}

// errNoCreditArtists: every credit has at least one artist (an invariant of `cassetta check`).
var errNoCreditArtists = errors.New("sqlite: a credit needs at least one artist")

// CreateCredit creates a credit and its artists at positions 0, 1, …; the first is the primary artist.
func (t *Tx) CreateCredit(ctx context.Context, c persistence.NewCredit) (int64, error) {
	if len(c.Artists) == 0 {
		return 0, errNoCreditArtists
	}
	id, err := t.q.CreateCredit(ctx, sqlcgen.CreateCreditParams{
		RawName: c.Identity.RawName, ArtistNames: c.Identity.ArtistNames, MbArtists: c.Identity.MBArtists,
		TitleFeats: c.Identity.TitleFeats, PrimaryArtistID: c.Artists[0].ArtistID, DisplayName: c.DisplayName,
		MbMatch: c.MBMatch,
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: create credit: %w", err)
	}
	for i, a := range c.Artists {
		if err := t.q.AddCreditArtist(ctx, sqlcgen.AddCreditArtistParams{
			CreditID: id, Position: int64(i), ArtistID: a.ArtistID, CreditedName: a.CreditedName, Mbid: nullString(a.MBID),
		}); err != nil {
			return 0, fmt.Errorf("sqlite: add credit artist: %w", err)
		}
	}
	return id, nil
}

// nullString stores "" as NULL.
func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
