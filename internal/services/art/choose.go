// Package art decides which cover belongs to an album, a track or an artist, gets covers from the Cover Art Archive,
// keeps them in files and serves them to those who may see them (ADR-0022).
package art

import (
	"cmp"
	"iter"

	"github.com/tilnp/cassetta/internal/domain/mbid"
	"github.com/tilnp/cassetta/internal/persistence"
)

// choose picks an entity's cover among its candidates (ADR-0022): the most plays, then the one heard first, then the
// MBID's byte order. Hidden albums and MBIDs that aren't canonical are no candidates. The order they come in doesn't
// matter. ok is false when none is left.
func choose(from iter.Seq[persistence.CoverCandidate]) (best persistence.CoverCandidate, ok bool) {
	for c := range from {
		if c.Hidden || !mbid.Valid(c.MBID) {
			continue
		}
		if !ok || compare(c, best) < 0 {
			best, ok = c, true
		}
	}
	return best, ok
}

// compare is negative when a goes before b. The row id decides only between two albums with the same cover, so that the
// choice doesn't depend on the order; nothing a client sees depends on it (ADR-0028).
func compare(a, b persistence.CoverCandidate) int {
	return cmp.Or(
		cmp.Compare(b.Plays, a.Plays),
		cmp.Compare(a.FirstHeard, b.FirstHeard),
		cmp.Compare(a.MBID, b.MBID),
		cmp.Compare(a.ReleaseID, b.ReleaseID),
	)
}
