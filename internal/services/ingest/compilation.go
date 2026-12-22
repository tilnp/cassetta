package ingest

import (
	"fmt"
	"maps"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

// recomputeCompilations sets is_compilation of each release with a re-resolved listen: a release is a compilation
// while any of its listens resolves its album artist to Various Artists (ADR-0009). Within a release the album
// artist's name is the same for every listen (it scopes the release key), so only LB's MBID can differ: a re-map
// that takes it away can clear the flag, while an insert only ever sets it (the resolver does).
func (b *batchRun) recomputeCompilations() error {
	for _, id := range slices.Sorted(maps.Keys(b.reresolved)) {
		compilation := false
		err := b.tx.EachReleaseInput(b.ctx, id, func(in persistence.ReleaseInput) (bool, error) {
			var err error
			compilation, err = b.isCompilation(in.ArtistName, in.TrackName, in.ArtistNames, in.ReleaseName,
				in.ReleaseArtistName, in.MBArtists)
			return !compilation, err
		})
		if err != nil {
			return fmt.Errorf("ingest: release %d: %w", id, err)
		}
		if err := b.tx.SetCompilation(b.ctx, id, compilation); err != nil {
			return err
		}
	}
	return nil
}

// isCompilation resolves one stored input and reports whether it makes its release a compilation.
func (b *batchRun) isCompilation(artist, track, artistNames, release, releaseArtist, mbArtists string) (bool, error) {
	names, err := credits.ParseNames(artistNames)
	if err != nil {
		return false, fmt.Errorf("stored artist_names: %w", err)
	}
	mb, err := credits.ParseMBArtists(mbArtists)
	if err != nil {
		return false, fmt.Errorf("stored mb_artists: %w", err)
	}
	res, err := resolve.Listen(resolve.Input{
		ArtistName: artist, TrackName: track, ArtistNames: names, ReleaseName: release,
		ReleaseArtistName: releaseArtist, MBArtists: mb,
	}, b.cfg.rules)
	if err != nil {
		return false, err
	}
	return res.Release != nil && res.Release.IsCompilation, nil
}
