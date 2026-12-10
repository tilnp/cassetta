package sqlite

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// StageListens stores a run's listens in one transaction; a listen staged again takes the later copy's columns.
func (s *Store) StageListens(ctx context.Context, runID int64, listens []persistence.StagedListen) error {
	return s.write(ctx, func(t *Tx) error {
		for _, l := range listens {
			if err := t.q.StageListen(ctx, sqlcgen.StageListenParams{
				RunID: runID, ListenedAt: l.ListenedAt, RecordingMsid: l.RecordingMSID, InsertedAt: nullInt(l.InsertedAt),
				ArtistName: l.ArtistName, TrackName: l.TrackName, ReleaseName: nullString(l.ReleaseName),
				ReleaseArtistName: nullString(l.ReleaseArtistName), ArtistNames: nullString(l.ArtistNames),
				ReleaseGroupMbid: nullString(l.ReleaseGroupMBID), DurationMs: nullInt(l.DurationMS),
				RecordingMbid: nullString(l.Mapping.RecordingMBID), ReleaseMbid: nullString(l.Mapping.ReleaseMBID),
				CaaReleaseMbid: nullString(l.Mapping.CAAReleaseMBID), ArtistMbids: nullString(l.Mapping.ArtistMBIDs),
				MbArtists: nullString(l.Mapping.MBArtists),
			}); err != nil {
				return fmt.Errorf("sqlite: stage listen: %w", err)
			}
		}
		return nil
	})
}

// ClearStaging deletes a run's staged listens.
func (s *Store) ClearStaging(ctx context.Context, runID int64) error {
	if err := s.writeQ.ClearStaging(ctx, runID); err != nil {
		return fmt.Errorf("sqlite: clear staging: %w", err)
	}
	return nil
}

// ClearStaleStaging deletes the staged listens of every run that isn't running.
func (s *Store) ClearStaleStaging(ctx context.Context) (int, error) {
	n, err := s.writeQ.ClearStaleStaging(ctx)
	if err != nil {
		return 0, fmt.Errorf("sqlite: clear stale staging: %w", err)
	}
	return int(n), nil
}

// StagedListens reads a run's staged listens after (afterTS, afterMSID), in (listened_at, recording_msid) order.
func (t *Tx) StagedListens(ctx context.Context, runID, afterTS int64, afterMSID string, limit int) ([]persistence.StagedListen, error) {
	rows, err := t.q.StagedListens(ctx, sqlcgen.StagedListensParams{RunID: runID, AfterTs: afterTS, AfterMsid: afterMSID, Lim: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("sqlite: staged listens: %w", err)
	}
	out := make([]persistence.StagedListen, len(rows))
	for i, r := range rows {
		out[i] = persistence.StagedListen{
			ListenedAt: r.ListenedAt, RecordingMSID: r.RecordingMsid, InsertedAt: r.InsertedAt.Int64,
			ArtistName: r.ArtistName, TrackName: r.TrackName, ReleaseName: r.ReleaseName.String,
			ReleaseArtistName: r.ReleaseArtistName.String, ArtistNames: r.ArtistNames.String,
			ReleaseGroupMBID: r.ReleaseGroupMbid.String, DurationMS: r.DurationMs.Int64,
			Mapping: persistence.MappingColumns{
				RecordingMBID: r.RecordingMbid.String, ReleaseMBID: r.ReleaseMbid.String,
				CAAReleaseMBID: r.CaaReleaseMbid.String, ArtistMBIDs: r.ArtistMbids.String, MBArtists: r.MbArtists.String,
			},
		}
	}
	return out, nil
}

// ClearStaging deletes a run's staged listens inside the transaction.
func (t *Tx) ClearStaging(ctx context.Context, runID int64) error {
	if err := t.q.ClearStaging(ctx, runID); err != nil {
		return fmt.Errorf("sqlite: clear staging: %w", err)
	}
	return nil
}

// StageStoredSecond stages the account's stored listens of one second as they are stored, unless the run staged them,
// and returns how many it staged.
func (t *Tx) StageStoredSecond(ctx context.Context, runID, accountID, second int64) (int64, error) {
	n, err := t.q.StageStoredSecond(ctx, sqlcgen.StageStoredSecondParams{
		RunID: runID, AccountID: accountID, ListenedAt: second,
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: stage a stored second: %w", err)
	}
	return n, nil
}

// StoredNotStaged is whether the account has this listen stored and the run didn't stage it.
func (t *Tx) StoredNotStaged(ctx context.Context, runID, accountID, listenedAt int64, msid string) (bool, error) {
	found, err := t.q.StoredNotStaged(ctx, sqlcgen.StoredNotStagedParams{
		RunID: runID, AccountID: accountID, ListenedAt: listenedAt, RecordingMsid: msid,
	})
	if err != nil {
		return false, fmt.Errorf("sqlite: stored, not staged: %w", err)
	}
	return found, nil
}

// RangeCounts counts the account's listens in [from, to) and those of them the run didn't stage.
func (t *Tx) RangeCounts(ctx context.Context, runID, accountID, from, to int64) (stored, vanished int64, err error) {
	r, err := t.q.RangeCounts(ctx, sqlcgen.RangeCountsParams{RunID: runID, AccountID: accountID, FromTs: from, ToTs: to})
	if err != nil {
		return 0, 0, fmt.Errorf("sqlite: range counts: %w", err)
	}
	return r.InRange, r.Unstaged, nil
}

// VanishedListens lists the account's listens in [from, to) the run didn't stage.
func (t *Tx) VanishedListens(ctx context.Context, runID, accountID, from, to int64) ([]int64, error) {
	ids, err := t.q.VanishedListens(ctx, sqlcgen.VanishedListensParams{
		RunID: runID, AccountID: accountID, FromTs: from, ToTs: to,
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: vanished listens: %w", err)
	}
	return ids, nil
}
