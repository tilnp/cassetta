package ingest

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

// recomputeCompilations sets is_compilation of each release with a re-resolved listen.
func (b *batchRun) recomputeCompilations() error {
	for _, id := range slices.Sorted(maps.Keys(b.reresolved)) {
		if _, err := recountCompilation(b.ctx, b.tx, b.cfg.rules, id); err != nil {
			return err
		}
	}
	return nil
}

// recountCompilation sets a release's is_compilation and reports whether that changed it: a release is a compilation
// while any of its listens resolves its album artist to Various Artists (ADR-0009). Within a release the album
// artist's name is the same for every listen (it scopes the release key), so only LB's MBID can differ: a re-map
// that takes it away can clear the flag, while an insert only ever sets it (the resolver does).
func recountCompilation(ctx context.Context, tx persistence.Tx, rules credits.Rules, id int64) (bool, error) {
	compilation := false
	err := tx.EachReleaseInput(ctx, id, func(in persistence.ReleaseInput) (bool, error) {
		var err error
		compilation, err = isCompilation(in, rules)
		return !compilation, err
	})
	if err != nil {
		return false, fmt.Errorf("ingest: release %d: %w", id, err)
	}
	return tx.SetCompilation(ctx, id, compilation)
}

// isCompilation resolves one stored input and reports whether it makes its release a compilation.
func isCompilation(in persistence.ReleaseInput, rules credits.Rules) (bool, error) {
	names, err := credits.ParseNames(in.ArtistNames)
	if err != nil {
		return false, fmt.Errorf("stored artist_names: %w", err)
	}
	mb, err := credits.ParseMBArtists(in.MBArtists)
	if err != nil {
		return false, fmt.Errorf("stored mb_artists: %w", err)
	}
	res, err := resolve.Listen(resolve.Input{
		ArtistName: in.ArtistName, TrackName: in.TrackName, ArtistNames: names, ReleaseName: in.ReleaseName,
		ReleaseArtistName: in.ReleaseArtistName, MBArtists: mb,
	}, rules)
	if err != nil {
		return false, err
	}
	return res.Release != nil && res.Release.IsCompilation, nil
}
