package persistence

import (
	"context"
	"encoding/json"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// BackupSource reads what a backup holds (ADR-0019).
type BackupSource interface {
	// Snapshot runs fn in one read-only snapshot: nothing written meanwhile shows. While it runs, SQLite can't move the
	// write-ahead log past it, so fn must be bounded in time.
	Snapshot(ctx context.Context, fn func(BackupTx) error) error
}

// BackupTx reads one snapshot.
type BackupTx interface {
	// Accounts are all accounts, by id.
	Accounts(ctx context.Context) ([]Account, error)
	// Settings are all settings by key, secrets included: the caller chooses.
	Settings(ctx context.Context) (map[string]json.RawMessage, error)
	// FinishedSyncRuns are the sync runs of every account that ended, by id.
	FinishedSyncRuns(ctx context.Context) ([]SyncRun, error)
	// EachListen calls fn with every listen of every account in the order they were stored, one at a time: they are never
	// all in memory (ADR-0018). An error of fn ends it and is returned as it is.
	EachListen(ctx context.Context, fn func(StoredRaw) error) error
}

// StoredRaw is a listen as it was received: its submitted and LB mapping columns as stored ("" and 0 for NULL, lists in
// canonical JSON) and its origin.
type StoredRaw struct {
	AccountID         int64
	Origin            listen.Origin
	ListenedAt        int64
	RecordingMSID     string
	InsertedAt        int64
	ArtistName        string
	TrackName         string
	ReleaseName       string
	ReleaseArtistName string
	ArtistNames       string
	ReleaseGroupMBID  string
	DurationMS        int64
	Mapping           MappingColumns
}
