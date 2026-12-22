package ingest

import (
	"context"

	"github.com/tilnp/cassetta/internal/persistence"
)

// RemoveTx deletes listens inside the caller's transaction and cleans up what they leave, as a batch does for the
// listens it re-resolves: the entities only they used (with keys and MBIDs) and the MBIDs no listen carries any more;
// it queues the compilation flags and display names they counted in for Recount; then it marks the statistics changed
// (ADR-0017). It cleans up in between when there is much to queue, so that memory doesn't grow with the listens'
// artists. It returns how many it deleted; an id that names no listen is errs.ErrNotFound.
func (s *Service) RemoveTx(ctx context.Context, tx persistence.Tx, listenIDs []int64) (int, error) {
	if len(listenIDs) == 0 {
		return 0, nil
	}
	cfg, err := loadConfig(ctx, tx)
	if err != nil {
		return 0, err
	}
	b := &batchRun{
		ctx: ctx, tx: tx, cfg: cfg, res: &Result{}, stale: map[persistence.Stale]bool{}, credited: map[int64]bool{},
	}
	for _, id := range listenIDs {
		ids, err := tx.DeleteListen(ctx, id)
		if err != nil {
			return 0, err
		}
		if err := b.dropped(ids); err != nil {
			return 0, err
		}
		b.removed++
		if len(b.stale) > s.maxCached {
			if err := b.finish(); err != nil {
				return 0, err
			}
			b.touched = persistence.Touched{}
		}
	}
	if err := b.finish(); err != nil {
		return 0, err
	}
	return b.removed, nil
}

// dropped marks what a deleted listen resolved to: for the cleanup, and for a recount of the display names and
// the compilation flag it counted in.
func (b *batchRun) dropped(ids persistence.Resolution) error {
	b.touch(ids)
	b.queue(persistence.StaleTrackTitle, ids.TrackID)
	if ids.ReleaseID != 0 {
		b.queue(persistence.StaleRelease, ids.ReleaseID)
		b.queue(persistence.StaleCompilation, ids.ReleaseID)
		album, err := b.tx.ReleaseArtist(b.ctx, ids.ReleaseID)
		if err != nil {
			return err
		}
		b.queue(persistence.StaleArtistName, album)
	}
	credited, err := b.tx.CreditArtists(b.ctx, ids.CreditID)
	if err != nil {
		return err
	}
	for _, a := range credited {
		b.queue(persistence.StaleArtistName, a.ArtistID)
	}
	return nil
}
