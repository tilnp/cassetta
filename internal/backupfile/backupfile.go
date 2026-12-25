// Package backupfile is the format of a Cassetta backup (ADR-0019): a zip of NDJSON files with what can't be derived again, and a
// manifest written last. The writer keeps the limits the reader enforces, so a finished backup can always be read.
package backupfile

import (
	"encoding/json/jsontext"

	"github.com/tilnp/cassetta/internal/safezip"
)

// Format names a backup in its manifest, and Version is the format this binary writes. A table, a setting or a member that joins
// the backup makes a new version (ADR-0019).
const (
	Format  = "cassetta-backup"
	Version = 1
)

// The files of a backup, in the order they are written.
const (
	accountsFile  = "accounts.ndjson"
	settingsFile  = "settings.ndjson"
	syncRunsFile  = "sync_runs.ndjson"
	listensFormat = "listens/%06d.ndjson" // numbered from 1
	manifestFile  = "manifest.json"
)

// HoldsListens reports whether the i-th file of a manifest holds listens.
func HoldsListens(i int) bool { return i >= len(fixedFiles) }

// Limits bound a backup. They are the same for writing and for reading one.
type Limits struct {
	MaxZipBytes       int64
	MaxEntries        int
	MaxDirectoryBytes int64 // the zip's central directory
	MaxEntryBytes     int64 // of one file, unpacked
	MaxTotalBytes     int64 // of all files, unpacked
	MaxLineBytes      int   // of one record, without its line break
	MaxManifestBytes  int64
	MaxAccounts       int // the only records a reader keeps
}

// DefaultLimits are the limits of ADR-0019.
func DefaultLimits() Limits {
	return Limits{
		MaxZipBytes: 1 << 30, MaxEntries: 100, MaxDirectoryBytes: 64 << 10, MaxEntryBytes: 512 << 20, MaxTotalBytes: 8 << 30,
		MaxLineBytes: 32 << 20, MaxManifestBytes: 64 << 10, MaxAccounts: 100,
	}
}

// ErrTooLarge means more data than a limit allows, while writing or reading.
var ErrTooLarge = safezip.ErrTooLarge

// Account is a line of accounts.ndjson. Times are Unix seconds, here and below.
type Account struct {
	ID        int64  `json:"id"` // what the other files call it
	Username  string `json:"username"`
	CreatedAt int64  `json:"createdAt"`
	Current   bool   `json:"current"`
}

// Setting is a line of settings.ndjson.
type Setting struct {
	Key   string         `json:"key"`
	Value jsontext.Value `json:"value"`
}

// SyncRun is a line of sync_runs.ndjson: a finished run.
type SyncRun struct {
	Account    int64            `json:"account"`
	Mode       string           `json:"mode"`
	Status     string           `json:"status"`
	StartedAt  int64            `json:"startedAt"`
	FinishedAt int64            `json:"finishedAt"`
	Fetched    int64            `json:"fetched"`
	Inserted   int64            `json:"inserted"`
	Updated    int64            `json:"updated"`
	Vanished   int64            `json:"vanished"`
	Rejected   map[string]int64 `json:"rejected,omitempty"`
	Reconciled *Reconciled      `json:"reconciled,omitempty"`
	Error      string           `json:"error,omitempty"`
}

// Reconciled is a full sync's count against ListenBrainz's.
type Reconciled struct {
	LBCount    int64 `json:"lbCount"`
	LocalCount int64 `json:"localCount"`
}

// Listen is a line of a listens file: a listen as it was received. A member that is empty wasn't sent.
type Listen struct {
	Account           int64    `json:"account"`
	Origin            string   `json:"origin"`
	ListenedAt        int64    `json:"listenedAt"`
	RecordingMSID     string   `json:"recordingMsid"`
	InsertedAt        int64    `json:"insertedAt,omitzero"`
	ArtistName        string   `json:"artistName"`
	TrackName         string   `json:"trackName"`
	ReleaseName       string   `json:"releaseName,omitempty"`
	ReleaseArtistName string   `json:"releaseArtistName,omitempty"`
	ArtistNames       []string `json:"artistNames,omitempty"`
	ReleaseGroupMBID  string   `json:"releaseGroupMbid,omitempty"`
	DurationMS        int64    `json:"durationMs,omitzero"`
	Mapping           Mapping  `json:"mapping,omitzero"`
}

// Mapping is what ListenBrainz matched the listen to.
type Mapping struct {
	RecordingMBID  string         `json:"recordingMbid,omitempty"`
	ReleaseMBID    string         `json:"releaseMbid,omitempty"`
	CAAReleaseMBID string         `json:"caaReleaseMbid,omitempty"`
	ArtistMBIDs    []string       `json:"artistMbids,omitempty"`
	Artists        []MappedArtist `json:"artists,omitempty"`
}

// MappedArtist is one artist of MusicBrainz's credit.
type MappedArtist struct {
	Name       string `json:"name"`
	MBID       string `json:"mbid,omitempty"`
	JoinPhrase string `json:"joinPhrase,omitempty"`
}

// Manifest is manifest.json. Only a complete backup has one.
type Manifest struct {
	Format    string `json:"format"`
	Version   int    `json:"version"`
	App       string `json:"app"` // the version of Cassetta that made it
	CreatedAt int64  `json:"createdAt"`
	Files     []File `json:"files"`
}

// File describes a file of the backup other than the manifest.
type File struct {
	Name    string `json:"name"`
	Records int64  `json:"records"` // lines
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"` // in hexadecimal
}
