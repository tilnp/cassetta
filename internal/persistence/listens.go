package persistence

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// ListenTx stores listens (ADR-0006) and reads what ingest needs inside its transaction.
type ListenTx interface {
	// FindListen is the stored listen with this identity; found is false when there is none.
	FindListen(ctx context.Context, accountID, listenedAt int64, recordingMSID string) (StoredListen, bool, error)
	// InsertListen inserts a new listen.
	InsertListen(ctx context.Context, l NewListen) (int64, error)
	// ListenSubmitted reads a stored listen's submitted columns and resolved ids, for re-resolution.
	ListenSubmitted(ctx context.Context, id int64) (Submitted, error)
	// DeleteListen deletes a listen and returns what it resolved to; errs.ErrNotFound when there is none. The
	// caller cleans up what the listen leaves (ingest.RemoveTx).
	DeleteListen(ctx context.Context, id int64) (Resolution, error)
	// Reresolve stores a listen's new LB mapping and resolved ids (ADR-0017); its submitted columns stay.
	Reresolve(ctx context.Context, id int64, m MappingColumns, ids Resolution) error
	// RecomputeExcluded sets bit 2 of each listen's excluded to whether its track, release or a credited artist
	// is excluded (visibility 2), keeping bit 1 (ADR-0012). It is bit 2's only writer.
	RecomputeExcluded(ctx context.Context, listenIDs []int64) error
	// EachReleaseInput calls fn with the distinct stored inputs of the listens of a release, of every account, in no
	// particular order, until fn returns false or an error, which it returns: for recomputing what they resolve to.
	// They are never all in memory (ADR-0018). fn must not use the transaction: its connection is reading.
	EachReleaseInput(ctx context.Context, releaseID int64, fn func(ReleaseInput) (more bool, err error)) error

	// RebuildLocalTS sets every listen's local_ts, of every account, to localTS(listened_at) (ADR-0014), writing
	// only the rows that change; it returns how many did.
	RebuildLocalTS(ctx context.Context, localTS func(listenedAt int64) int64) (int, error)
	// CreditOverrides are the admin's split overrides (credit_split_overrides): raw artist string → names.
	CreditOverrides(ctx context.Context) (map[string][]string, error)
}

// StoredListen is a stored listen's id and LB mapping columns.
type StoredListen struct {
	ID      int64
	Mapping MappingColumns
}

// MappingColumns are the LB mapping columns as stored: lists as canonical JSON, "" for NULL.
type MappingColumns struct {
	RecordingMBID  string
	ReleaseMBID    string
	CAAReleaseMBID string
	ArtistMBIDs    string
	MBArtists      string
}

// NewListen is a listen to insert: its submitted, LB mapping and derived columns (docs/schema.md). A text column
// that is "" and a number that is 0 are stored as NULL where the column allows it.
type NewListen struct {
	AccountID         int64
	ListenedAt        int64
	RecordingMSID     string
	InsertedAt        int64
	ArtistName        string
	TrackName         string
	ReleaseName       string
	ReleaseArtistName string
	ArtistNames       string // canonical JSON
	ReleaseGroupMBID  string
	DurationMS        int64
	Origin            listen.Origin
	Mapping           MappingColumns
	LocalTS           int64
	TrackID           int64
	ReleaseID         int64 // 0: no release
	CreditID          int64
}

// Submitted is what re-resolution reads of a stored listen: the submitted columns resolution uses ("" for NULL,
// ArtistNames as canonical JSON) and the ids the listen resolves to now.
type Submitted struct {
	ArtistName        string
	TrackName         string
	ReleaseName       string
	ReleaseArtistName string
	ArtistNames       string
	ReleaseGroupMBID  string
	Resolution
}

// Resolution is the catalog entities a listen resolves to.
type Resolution struct {
	TrackID   int64
	ReleaseID int64 // 0: no release
	CreditID  int64
}

// ReleaseInput is what a stored listen resolves its release from: the submitted columns and LB's MusicBrainz list,
// as stored ("" for NULL; the lists in canonical JSON).
type ReleaseInput struct {
	ArtistName        string
	TrackName         string
	ReleaseName       string
	ReleaseArtistName string
	ArtistNames       string
	MBArtists         string
}
