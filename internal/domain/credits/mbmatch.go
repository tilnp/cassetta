package credits

import (
	"fmt"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// MBMatch records how LB's MusicBrainz list compares with a credit's artists, by identity fold. It decides nothing:
// the submitted name does (ADR-0008 amendment of 2026-12-06). It is kept for future merge suggestions.
type MBMatch int

// The comparisons, from no list to a list that names another artist.
const (
	MBNone      MBMatch = iota // no LB list, or only blank names
	MBAgrees                   // the same artists in the same order
	MBReordered                // LB names only credited artists, in another order or fewer of them
	MBDisagrees                // LB names an artist the credit lacks
)

func (m MBMatch) String() string {
	switch m {
	case MBNone:
		return "none"
	case MBAgrees:
		return "agrees"
	case MBReordered:
		return "reordered"
	case MBDisagrees:
		return "disagrees"
	}
	return fmt.Sprintf("MBMatch(%d)", int(m))
}

// compareMB compares LB's list (deduped by fold) with the credited artists in order.
func compareMB(mb []MBArtist, artists []Artist) MBMatch {
	var lb []string
	seen := map[string]bool{}
	for _, a := range mb {
		if k := keys.Fold(a.CreditName); k != "" && !seen[k] {
			seen[k] = true
			lb = append(lb, k)
		}
	}
	if len(lb) == 0 {
		return MBNone
	}
	credited := make([]string, len(artists))
	isCredited := map[string]bool{}
	for i, a := range artists {
		credited[i] = keys.Fold(a.Name)
		isCredited[credited[i]] = true
	}
	if slices.Equal(lb, credited) {
		return MBAgrees
	}
	for _, k := range lb {
		if !isCredited[k] {
			return MBDisagrees
		}
	}
	return MBReordered
}
