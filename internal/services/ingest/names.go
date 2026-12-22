package ingest

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Display names (ADR-0010): an entity is named by its most-played spelling; a tie goes to the spelling heard
// first, then to the byte-wise smallest. The rule depends only on the stored listens, never on the order they
// arrived in, so incremental ingest and a rebuild agree (ADR-0028). A locked name (an admin rename) never changes.
//
// A track's spellings are its listens' track_name, a release's their release_name, an artist's its credited
// names, each counted once per listen of its credit; an artist credited nowhere (an album artist only) takes the
// first artist of its releases' release_artist_name. Only entities whose batch brought another spelling, or that
// lost listens, are recounted, so a batch never scans the listens of every entity it touches.

// entityRef names a catalog entity.
type entityRef struct {
	kind persistence.Kind
	id   int64
}

// refreshNames recounts the spellings of each entity in dirty and stores the winner as its display name.
func refreshNames(ctx context.Context, tx persistence.Tx, rules credits.Rules, dirty map[entityRef]bool) error {
	refs := slices.SortedFunc(maps.Keys(dirty), func(a, b entityRef) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id))
	})
	for _, ref := range refs {
		name, found, err := tx.WinningSpelling(ctx, ref.kind, ref.id)
		if err != nil {
			return err
		}
		if ref.kind == persistence.KindArtist && !found {
			raw, err := tx.AlbumArtistSpellings(ctx, ref.id)
			if err != nil {
				return err
			}
			if sp := albumArtistNames(raw, rules); len(sp) > 0 {
				name, found = pickSpelling(sp), true
			}
		}
		if !found {
			continue // no listens left: the orphan cleanup removes it
		}
		if err := tx.SetDisplayName(ctx, ref.kind, ref.id, name); err != nil {
			return err
		}
	}
	return nil
}

// albumArtistNames turns release artist strings into the album artist's spellings: the first artist of each,
// split by the credit rules as resolution does (ADR-0009), merged when two strings start with the same name.
func albumArtistNames(raw []persistence.Spelling, rules credits.Rules) []persistence.Spelling {
	merged := map[string]persistence.Spelling{}
	for _, s := range raw {
		if resolve.Blank(s.Name) {
			continue // a blank release artist falls back to the primary artist, a credited one
		}
		artists, _ := rules.Artists(s.Name, nil, nil)
		name := artists[0].Name
		m, ok := merged[name]
		if !ok {
			m = persistence.Spelling{Name: name, FirstHeard: s.FirstHeard}
		}
		m.Plays += s.Plays
		m.FirstHeard = min(m.FirstHeard, s.FirstHeard)
		merged[name] = m
	}
	return slices.Collect(maps.Values(merged))
}

// pickSpelling is the most-played spelling; on a tie the one heard first, then the byte-wise smallest.
func pickSpelling(sp []persistence.Spelling) string {
	return slices.MinFunc(sp, func(a, b persistence.Spelling) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.FirstHeard, b.FirstHeard), strings.Compare(a.Name, b.Name))
	}).Name
}

// observe marks e for a recount when a listen spells it otherwise than its current name.
func (b *batchRun) observe(kind persistence.Kind, e persistence.Entity, spelling string) {
	if !e.Locked && spelling != e.Name {
		b.dirty[entityRef{kind, e.ID}] = true
	}
}

// observeAlbumArtist marks an album artist for a recount when it is spelled otherwise and credited nowhere: a
// credited artist is named by its credits alone.
func (b *batchRun) observeAlbumArtist(e persistence.Entity, spelling string) error {
	if e.Locked || spelling == e.Name || b.dirty[entityRef{persistence.KindArtist, e.ID}] {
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
		b.dirty[entityRef{persistence.KindArtist, e.ID}] = true
	}
	return nil
}
