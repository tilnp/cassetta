package ingest

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Display names (ADR-0010): an entity is named by its most-played spelling; a tie goes to the spelling heard
// first, then to the byte-wise smallest. The rule depends only on the stored listens, never on the order they
// arrived in, so incremental ingest and a rebuild agree (ADR-0028). A locked name (an admin rename) never changes.
//
// A track's spellings are its listens' track_name, a release's their release_name, an artist's its credited
// names, each counted once per listen of its credit; an artist credited nowhere (an album artist only) takes the
// first artist of its releases' release_artist_name.
//
// A batch counts nothing: it queues an entity it spelled otherwise than its current name, or that lost listens, and
// Recount counts it once at the end of the job. An entity that isn't queued has its winning spelling: another listen of
// that spelling only makes it win by more. So names are right whenever the queue is empty.

// recountName stores an entity's winning spelling as its display name and reports whether that changed it.
func recountName(ctx context.Context, tx persistence.Tx, rules credits.Rules, kind persistence.Kind, id int64) (bool, error) {
	name, found, err := tx.WinningSpelling(ctx, kind, id)
	if err != nil {
		return false, err
	}
	if kind == persistence.KindArtist && !found {
		if name, found, err = tx.WinningAlbumArtist(ctx, id, rules); err != nil {
			return false, err
		}
	}
	if !found {
		return false, nil // no listens left: the orphan cleanup removes it, or did
	}
	return tx.SetDisplayName(ctx, kind, id, name)
}

// observe queues e's name for a recount when a listen spells it otherwise.
func (b *batchRun) observe(what persistence.StaleWhat, e persistence.Entity, spelling string) {
	if !e.Locked && spelling != e.Name {
		b.queue(what, e.ID)
	}
}

// observeAlbumArtist queues an album artist's name for a recount when it is spelled otherwise and credited nowhere: a
// credited artist is named by its credits alone.
func (b *batchRun) observeAlbumArtist(e persistence.Entity, spelling string) error {
	if e.Locked || spelling == e.Name || b.stale[persistence.Stale{What: persistence.StaleArtistName, ID: e.ID}] {
		return nil
	}
	credited, ok := b.credited[e.ID]
	if !ok {
		var err error
		if credited, err = b.tx.ArtistIsCredited(b.ctx, e.ID); err != nil {
			return err
		}
		b.credited[e.ID] = credited
	}
	if !credited {
		b.queue(persistence.StaleArtistName, e.ID)
	}
	return nil
}
