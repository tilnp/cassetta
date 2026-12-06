package persistence

import "context"

// CleanupTx removes what a change left behind (ADR-0016, ADR-0017).
type CleanupTx interface {
	// CleanUp deletes the touched credits, tracks and releases that no listen of any account uses (with their keys,
	// credit artists and MBIDs), then every artist they or the caller touched that is left unused: credited
	// nowhere, owning no track or release, scoping no key. The touched entities that stay lose the MBIDs no source
	// carries any more. Scoped to the touched entities, so a dormant account keeps its catalog.
	CleanUp(ctx context.Context, touched Touched) (Cleaned, error)
}

// Touched lists the entities a change may have left unused or with stale MBIDs, in any order, repeats allowed.
type Touched struct {
	Credits  []int64
	Tracks   []int64
	Releases []int64
	Artists  []int64
}

// Cleaned counts what CleanUp deleted.
type Cleaned struct {
	Credits  int
	Tracks   int
	Releases int
	Artists  int
}
