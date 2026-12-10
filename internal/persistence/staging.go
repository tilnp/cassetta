package persistence

import "context"

// StagedListen is a listen a full or range sync staged (staging_listens, ADR-0017): its submitted and LB mapping
// columns in their stored form (lists as canonical JSON, "" and 0 for NULL).
type StagedListen struct {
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

// StagingStore stages a sync's listens. Each call is a write of its own, never inside Writer.Write.
type StagingStore interface {
	// StageListens stores listens of a run in one transaction. A listen staged again (same listened_at and msid)
	// takes the later copy's columns: LB may re-map it between two pages.
	StageListens(ctx context.Context, runID int64, listens []StagedListen) error
	// ClearStaging deletes a run's staged listens.
	ClearStaging(ctx context.Context, runID int64) error
	// ClearStaleStaging deletes the staged listens of every run that isn't running (at startup: what a stopped
	// process left) and returns how many.
	ClearStaleStaging(ctx context.Context) (int, error)
}

// SwapTx is what a full or range sync's swap reads and deletes inside its transaction (ADR-0017).
type SwapTx interface {
	// StagedListens reads a run's staged listens after (afterTS, afterMSID) in (listened_at, recording_msid) order,
	// at most limit; the first call passes math.MinInt64 and "".
	StagedListens(ctx context.Context, runID, afterTS int64, afterMSID string, limit int) ([]StagedListen, error)
	// ClearStaging deletes a run's staged listens.
	ClearStaging(ctx context.Context, runID int64) error
	// StageStoredSecond stages the account's stored listens of one second as they are stored, those the run didn't
	// stage: a second the walk skipped (more listens than a page) keeps them, since LB wasn't asked (ADR-0017). It
	// returns how many it staged.
	StageStoredSecond(ctx context.Context, runID, accountID, second int64) (int64, error)
	// StoredNotStaged is whether the account has the listen with this identity stored and the run didn't stage it:
	// a malformed LB copy of it in a skipped second is then a copy of a listen the swap keeps (question 28).
	StoredNotStaged(ctx context.Context, runID, accountID, listenedAt int64, recordingMSID string) (bool, error)
	// RangeCounts counts the account's stored listens with listened_at in [from, to), and how many of them the run
	// didn't stage: the listens the swap would remove (ADR-0017).
	RangeCounts(ctx context.Context, runID, accountID, from, to int64) (stored, vanished int64, err error)
	// VanishedListens lists the ids of the listens RangeCounts counts as vanished, in id order.
	VanishedListens(ctx context.Context, runID, accountID, from, to int64) ([]int64, error)
}
