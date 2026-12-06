package sqlite

import (
	"context"
	"fmt"
	"slices"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// CleanUp deletes the touched entities no listen uses, then the artists left unused, and refreshes the MBIDs of
// the touched entities that stay. Credits go first, then tracks and releases, then artists: each deletion makes
// the artists it referenced candidates, and an artist can't go while anything references it (RESTRICT).
func (t *Tx) CleanUp(ctx context.Context, touched persistence.Touched) (persistence.Cleaned, error) {
	var n persistence.Cleaned
	artists := slices.Clone(touched.Artists)
	for _, id := range sortedUnique(touched.Credits) {
		used, err := t.q.CreditUsed(ctx, id)
		if err != nil {
			return n, fmt.Errorf("sqlite: clean up credit: %w", err)
		}
		if used {
			continue // a credit has no MBIDs of its own
		}
		ids, err := t.q.CreditArtistIDs(ctx, id)
		if err != nil {
			return n, fmt.Errorf("sqlite: clean up credit: %w", err)
		}
		artists = append(artists, ids...)
		if err := t.q.DeleteCredit(ctx, id); err != nil { // its credit_artists cascade
			return n, fmt.Errorf("sqlite: delete credit: %w", err)
		}
		n.Credits++
	}
	for _, e := range []struct {
		kind    persistence.Kind
		ids     []int64
		used    func(context.Context, int64) (bool, error)
		artists func(context.Context, int64) ([]int64, error)
		del     func(context.Context, int64) error
		refresh func(context.Context, int64) error
		count   *int
	}{
		{persistence.KindTrack, touched.Tracks, t.q.TrackUsed, t.q.TrackArtistIDs, t.q.DeleteTrack, t.q.RefreshTrackMBIDs, &n.Tracks},
		{persistence.KindRelease, touched.Releases, t.releaseUsed, t.q.ReleaseArtistIDs, t.q.DeleteRelease, t.q.RefreshReleaseMBIDs, &n.Releases},
	} {
		for _, id := range sortedUnique(e.ids) {
			used, err := e.used(ctx, id)
			if err != nil {
				return n, fmt.Errorf("sqlite: clean up %s: %w", e.kind, err)
			}
			if used {
				if err := e.refresh(ctx, id); err != nil {
					return n, fmt.Errorf("sqlite: refresh %s MBIDs: %w", e.kind, err)
				}
				continue
			}
			ids, err := e.artists(ctx, id)
			if err != nil {
				return n, fmt.Errorf("sqlite: clean up %s: %w", e.kind, err)
			}
			artists = append(artists, ids...)
			if err := t.deleteEntity(ctx, e.kind, id, e.del); err != nil { // its keys cascade
				return n, err
			}
			*e.count++
		}
	}
	for _, id := range sortedUnique(artists) {
		used, err := t.q.ArtistUsed(ctx, id)
		if err != nil {
			return n, fmt.Errorf("sqlite: clean up artist: %w", err)
		}
		if used.Bool {
			if err := t.q.RefreshArtistMBIDs(ctx, id); err != nil {
				return n, fmt.Errorf("sqlite: refresh artist MBIDs: %w", err)
			}
			continue
		}
		if err := t.deleteEntity(ctx, persistence.KindArtist, id, t.q.DeleteArtist); err != nil { // its keys cascade
			return n, err
		}
		n.Artists++
	}
	return n, nil
}

func (t *Tx) releaseUsed(ctx context.Context, id int64) (bool, error) {
	return t.q.ReleaseUsed(ctx, nullInt(id))
}

// deleteEntity deletes an entity and its MBIDs, which have no foreign key (docs/schema.md).
func (t *Tx) deleteEntity(ctx context.Context, kind persistence.Kind, id int64, del func(context.Context, int64) error) error {
	if err := t.q.DeleteMBIDs(ctx, sqlcgen.DeleteMBIDsParams{Kind: string(kind), EntityID: id}); err != nil {
		return fmt.Errorf("sqlite: delete %s MBIDs: %w", kind, err)
	}
	if err := del(ctx, id); err != nil {
		return fmt.Errorf("sqlite: delete %s: %w", kind, err)
	}
	return nil
}

func sortedUnique(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}
