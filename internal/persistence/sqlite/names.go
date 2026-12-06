package sqlite

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Spellings lists an entity's spellings over the listens of every account.
func (t *Tx) Spellings(ctx context.Context, kind persistence.Kind, id int64) ([]persistence.Spelling, error) {
	var out []persistence.Spelling
	add := func(name string, plays, first int64) {
		out = append(out, persistence.Spelling{Name: name, Plays: plays, FirstHeard: first})
	}
	switch kind {
	case persistence.KindTrack:
		rows, err := t.q.TrackSpellings(ctx, id)
		for _, r := range rows {
			add(r.Spelling, r.Plays, r.FirstHeard)
		}
		return out, wrap("track spellings", err)
	case persistence.KindRelease:
		rows, err := t.q.ReleaseSpellings(ctx, nullInt(id))
		for _, r := range rows {
			add(r.Spelling, r.Plays, r.FirstHeard)
		}
		return out, wrap("release spellings", err)
	case persistence.KindArtist:
		rows, err := t.q.ArtistCreditSpellings(ctx, id)
		for _, r := range rows {
			add(r.Spelling, r.Plays, r.FirstHeard)
		}
		return out, wrap("artist spellings", err)
	}
	return nil, fmt.Errorf("sqlite: spellings of an unknown kind %q", kind)
}

// AlbumArtistSpellings lists the release_artist_name strings of the listens of an artist's releases.
func (t *Tx) AlbumArtistSpellings(ctx context.Context, artistID int64) ([]persistence.Spelling, error) {
	rows, err := t.q.AlbumArtistSpellings(ctx, artistID)
	out := make([]persistence.Spelling, 0, len(rows))
	for _, r := range rows {
		out = append(out, persistence.Spelling{Name: r.Spelling, Plays: r.Plays, FirstHeard: r.FirstHeard})
	}
	return out, wrap("album artist spellings", err)
}

// SetDisplayName sets an entity's display name unless it is locked.
func (t *Tx) SetDisplayName(ctx context.Context, kind persistence.Kind, id int64, name string) error {
	var err error
	switch kind {
	case persistence.KindArtist:
		err = t.q.SetArtistName(ctx, sqlcgen.SetArtistNameParams{Name: name, ID: id})
	case persistence.KindTrack:
		err = t.q.SetTrackTitle(ctx, sqlcgen.SetTrackTitleParams{Title: name, ID: id})
	case persistence.KindRelease:
		err = t.q.SetReleaseTitle(ctx, sqlcgen.SetReleaseTitleParams{Title: name, ID: id})
	default:
		return fmt.Errorf("sqlite: display name of an unknown kind %q", kind)
	}
	return wrap("set display name", err)
}

// wrap adds context to a non-nil error.
func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("sqlite: %s: %w", what, err)
	}
	return nil
}

// ArtistIsCredited reports whether a credit of the artist has listens.
func (t *Tx) ArtistIsCredited(ctx context.Context, artistID int64) (bool, error) {
	ok, err := t.q.ArtistIsCredited(ctx, artistID)
	return ok, wrap("artist is credited", err)
}

// CreditArtists lists a credit's artists and credited names.
func (t *Tx) CreditArtists(ctx context.Context, creditID int64) ([]persistence.CreditArtist, error) {
	rows, err := t.q.CreditArtistNames(ctx, creditID)
	if err != nil {
		return nil, wrap("credit artists", err)
	}
	out := make([]persistence.CreditArtist, len(rows))
	for i, r := range rows {
		out[i] = persistence.CreditArtist{ArtistID: r.ArtistID, CreditedName: r.CreditedName}
	}
	return out, nil
}

// ReleaseArtist is a release's album artist.
func (t *Tx) ReleaseArtist(ctx context.Context, releaseID int64) (int64, error) {
	id, err := t.q.ReleaseArtist(ctx, releaseID)
	return id, wrap("release artist", err)
}
