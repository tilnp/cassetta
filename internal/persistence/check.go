package persistence

import (
	"context"
	"encoding/json"
)

// Checker reads the database for `cassetta check` (docs/schema.md, Invariants).
type Checker interface {
	// Check runs fn in one read-only snapshot, so a concurrent write can't make the checks disagree.
	Check(ctx context.Context, fn func(CheckTx) error) error
}

// CheckTx reads one snapshot.
type CheckTx interface {
	// Violations runs the invariants SQL checks by itself and returns the offending row ids of each broken one by
	// name, ascending and distinct; unbroken invariants are left out. Names: foreign_key:<table> (rowids, none in a
	// table without rowids), credit_without_artists, credit_primary, mbid_orphan:<kind> (entity ids), orphan_track,
	// orphan_release, orphan_credit, orphan_artist, excluded_bit (listen ids), current_account, cover_mbid (release ids),
	// cover_hidden_album:track and :artist (their ids).
	Violations(ctx context.Context) (map[string][]int64, error)
	// Setting is key's value; errs.ErrNotFound when it is unset.
	Setting(ctx context.Context, key string) (json.RawMessage, error)
	// EachCreditJSON calls fn with every credit's JSON columns as stored, in id order.
	EachCreditJSON(ctx context.Context, fn func(id int64, artistNames, mbArtists, titleFeats string) error) error
	// EachListenTime calls fn with every listen's listened_at and local_ts, of every account, in id order.
	EachListenTime(ctx context.Context, fn func(id, listenedAt, localTS int64) error) error
}
