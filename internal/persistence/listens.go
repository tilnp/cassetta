package persistence

import (
	"context"
	"encoding/json"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// ListenTx stores listens (ADR-0006) and reads what ingest needs inside its transaction.
type ListenTx interface {
	// FindListen is the stored listen with this identity; found is false when there is none.
	FindListen(ctx context.Context, accountID, listenedAt int64, recordingMSID string) (StoredListen, bool, error)
	// InsertListen inserts a new listen.
	InsertListen(ctx context.Context, l NewListen) (int64, error)

	// Setting is key's value as this transaction sees it; errs.ErrNotFound when it is unset.
	Setting(ctx context.Context, key string) (json.RawMessage, error)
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
