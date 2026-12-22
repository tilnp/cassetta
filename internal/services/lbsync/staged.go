package lbsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
)

// swapChunk is how many staged listens the swap reads and ingests at a time.
const swapChunk = 1000

// errVanishedGuard is a swap refused by the vanished-listens guard.
var errVanishedGuard = errors.New("lbsync: too many listens would vanish")

// errCountMismatch is a full sync's swap that didn't leave the account the listens the walk fetched (question 27).
var errCountMismatch = errors.New("lbsync: the swapped listens don't match the fetched ones")

// guardRefuses is ADR-0017's vanished-listens guard: a swap may remove at most max(10, 1 % of the range's stored
// listens), so that an LB outage answering empty pages can't wipe the data.
func guardRefuses(vanished, stored int64) bool {
	return vanished > 10 && vanished*100 > stored
}

// staged runs a full or range sync (ADR-0017): what LB has in the range is staged, then swapped in.
func (s *Service) staged(ctx context.Context, j *job) error {
	if err := s.stage(ctx, j); err != nil {
		return err
	}
	return s.swap(ctx, j)
}

// stage fetches the job's window into staging_listens, page by page; a listen ingest would reject is counted
// here and never staged.
func (s *Service) stage(ctx context.Context, j *job) error {
	w := j.window
	w.Skipped = func(second int64) {
		j.skipped = append(j.skipped, second)
		j.copies.skip(second)
	}
	return s.lb.Walk(ctx, j.account.LBUsername, w, func(page []lbclient.Listen) error {
		s.logSkipped(ctx, j.id, page)
		batch := make([]persistence.StagedListen, 0, len(page))
		newest, malformed := int64(math.MinInt64), []identity(nil)
		for _, l := range page {
			j.counts.Fetched++
			if l.Malformed {
				j.counts.Rejected[listen.ReasonMalformed]++
				if l.Identified {
					malformed = append(malformed, identity{l.ListenedAt, l.RecordingMSID})
					newest = max(newest, l.ListenedAt)
				}
				continue
			}
			ts, reason := listen.Validate(l.Raw)
			if reason != listen.Valid {
				j.counts.Rejected[reason]++
				continue
			}
			batch = append(batch, stagedOf(l.Raw, ts))
			newest = max(newest, ts)
		}
		j.copies.page(newest, malformed)
		if err := s.store.StageListens(ctx, j.id, batch); err != nil {
			return err
		}
		return s.store.UpdateSyncProgress(ctx, j.id, j.counts)
	})
}

// identity is a listen's identity (ADR-0006).
type identity struct {
	listenedAt int64
	msid       string
}

// copies follows the identified malformed listens a walk yields for the seconds it skips (question 28): a stored
// listen of such a second whose LB copy is malformed is kept, and that copy isn't a rejection. A skipped second's
// listens come on the page that skips it and the one before it, so a page drops the malformed listens of seconds
// after its newest one: what is held is bounded by two pages.
type copies struct {
	recent  []identity
	skipped []identity // the malformed listens of the skipped seconds
}

// page records a page's malformed listens, newest its newest listened_at (math.MinInt64 when none reads).
func (c *copies) page(newest int64, malformed []identity) {
	if newest != math.MinInt64 {
		c.recent = slices.DeleteFunc(c.recent, func(id identity) bool { return id.listenedAt > newest })
	}
	c.recent = append(c.recent, malformed...)
}

// skip moves the malformed listens of a skipped second to skipped.
func (c *copies) skip(second int64) {
	c.recent = slices.DeleteFunc(c.recent, func(id identity) bool {
		if id.listenedAt == second {
			c.skipped = append(c.skipped, id)
			return true
		}
		return false
	})
}

// swapped is what a committed swap did. copies counts the malformed listens fetched in a skipped second that are a
// kept listen's copies: counted as rejected while staging, they aren't (question 28).
type swapped struct {
	inserted, updated, vanished int
	rejected                    map[listen.Reason]int
	copies                      int64
}

// swap replaces the range's listens with the staged ones in one transaction, unless the vanished-listens guard
// refuses it first: each staged listen goes through the ingest path as a sync's (new ones inserted, re-mapped ones
// updated in place), then the stored listens of the range that weren't staged are removed with what only they
// used, and the staging is cleared. The job counts only a committed swap.
func (s *Service) swap(ctx context.Context, j *job) error {
	var done swapped
	err := s.store.Write(ctx, func(tx persistence.Tx) error {
		done = swapped{rejected: map[listen.Reason]int{}}
		// A second the walk skipped: LB wasn't asked for all of it, so what is stored stays. A malformed copy of
		// one of its stored listens is that listen, kept, not a rejection (question 28). kept counts the stored
		// listens of it that the walk didn't fetch.
		for _, id := range j.copies.skipped {
			found, err := tx.StoredNotStaged(ctx, j.id, j.account.ID, id.listenedAt, id.msid)
			if err != nil {
				return err
			}
			if found {
				done.copies++
			}
		}
		kept := -done.copies // the copies were fetched
		for _, second := range j.skipped {
			n, err := tx.StageStoredSecond(ctx, j.id, j.account.ID, second)
			if err != nil {
				return err
			}
			kept += n
		}
		stored, vanished, err := tx.RangeCounts(ctx, j.id, j.account.ID, j.from, j.to)
		if err != nil {
			return err
		}
		if guardRefuses(vanished, stored) {
			j.counts.Vanished = vanished
			return fmt.Errorf("%w: %d of %d", errVanishedGuard, vanished, stored)
		}
		afterTS, afterMSID := int64(math.MinInt64), ""
		for {
			chunk, err := tx.StagedListens(ctx, j.id, afterTS, afterMSID, swapChunk)
			if err != nil {
				return err
			}
			if len(chunk) == 0 {
				break
			}
			batch := make([]listen.Raw, len(chunk))
			for i, st := range chunk {
				if batch[i], err = rawOf(st); err != nil {
					return err
				}
			}
			res, err := s.ingester.IngestTx(ctx, tx, j.account.ID, listen.OriginAPI, batch)
			if err != nil {
				return err
			}
			done.inserted += res.Inserted
			done.updated += res.Updated
			for r, n := range res.Rejected {
				done.rejected[r] += n
			}
			last := chunk[len(chunk)-1]
			afterTS, afterMSID = last.ListenedAt, last.RecordingMSID
		}
		ids, err := tx.VanishedListens(ctx, j.id, j.account.ID, j.from, j.to)
		if err != nil {
			return err
		}
		if done.vanished, err = s.ingester.RemoveTx(ctx, tx, ids); err != nil {
			return err
		}
		if j.mode == persistence.SyncFull {
			if err := checkCount(ctx, tx, j, done, kept); err != nil {
				return err
			}
		}
		return tx.ClearStaging(ctx, j.id)
	})
	if err != nil {
		return err
	}
	j.add(done.inserted, done.updated, done.rejected)
	j.counts.Vanished += int64(done.vanished)
	if j.counts.Rejected[listen.ReasonMalformed] -= done.copies; j.counts.Rejected[listen.ReasonMalformed] == 0 {
		delete(j.counts.Rejected, listen.ReasonMalformed)
	}
	return nil
}

// checkCount is a full sync's primary reconciliation (ADR-0017, question 27), inside the swap's transaction: the
// account's listens (a full sync's range holds every valid listened_at) must be the distinct listens fetched minus
// the rejected ones (a kept listen's malformed copy isn't one), plus the kept listens of a skipped second that the
// walk didn't fetch. A difference rolls the swap back.
func checkCount(ctx context.Context, tx persistence.Tx, j *job, done swapped, kept int64) error {
	local, _, err := tx.RangeCounts(ctx, j.id, j.account.ID, j.from, j.to)
	if err != nil {
		return err
	}
	rejected := total(j.counts.Rejected) - done.copies
	for _, n := range done.rejected {
		rejected += int64(n)
	}
	if want := j.counts.Fetched - rejected + kept; local != want {
		return fmt.Errorf("%w: %d listens, want %d (fetched %d, rejected %d, kept %d)", errCountMismatch, local, want,
			j.counts.Fetched, rejected, kept)
	}
	return nil
}

// stagedOf is a valid listen as ingest would store it: listened_at parsed, inserted_at and duration_ms bounded,
// the lists in canonical JSON.
func stagedOf(r listen.Raw, listenedAt int64) persistence.StagedListen {
	return persistence.StagedListen{
		ListenedAt: listenedAt, RecordingMSID: r.RecordingMSID, InsertedAt: listen.InsertedAt(r.InsertedAt),
		ArtistName: r.ArtistName, TrackName: r.TrackName, ReleaseName: r.ReleaseName,
		ReleaseArtistName: r.ReleaseArtistName, ArtistNames: credits.CanonicalNames(r.ArtistNames),
		ReleaseGroupMBID: r.ReleaseGroupMBID, DurationMS: listen.DurationMS(r.DurationMS),
		Mapping: persistence.MappingColumns{
			RecordingMBID: r.Mapping.RecordingMBID, ReleaseMBID: r.Mapping.ReleaseMBID,
			CAAReleaseMBID: r.Mapping.CAAReleaseMBID, ArtistMBIDs: credits.CanonicalNames(r.Mapping.ArtistMBIDs),
			MBArtists: credits.CanonicalMBArtists(r.Mapping.MBArtists),
		},
	}
}

// rawOf is a staged listen as the listen it was staged from: ingesting it stores what ingesting that would.
func rawOf(st persistence.StagedListen) (listen.Raw, error) {
	names, err := credits.ParseNames(st.ArtistNames)
	if err != nil {
		return listen.Raw{}, fmt.Errorf("lbsync: staged artist_names: %w", err)
	}
	mbids, err := credits.ParseNames(st.Mapping.ArtistMBIDs)
	if err != nil {
		return listen.Raw{}, fmt.Errorf("lbsync: staged artist_mbids: %w", err)
	}
	mb, err := credits.ParseMBArtists(st.Mapping.MBArtists)
	if err != nil {
		return listen.Raw{}, fmt.Errorf("lbsync: staged mb_artists: %w", err)
	}
	return listen.Raw{
		ListenedAt: json.Number(strconv.FormatInt(st.ListenedAt, 10)), RecordingMSID: st.RecordingMSID,
		InsertedAt: st.InsertedAt, ArtistName: st.ArtistName, TrackName: st.TrackName, ReleaseName: st.ReleaseName,
		ReleaseArtistName: st.ReleaseArtistName, ArtistNames: names, ReleaseGroupMBID: st.ReleaseGroupMBID,
		DurationMS: st.DurationMS,
		Mapping: listen.Mapping{
			RecordingMBID: st.Mapping.RecordingMBID, ReleaseMBID: st.Mapping.ReleaseMBID,
			CAAReleaseMBID: st.Mapping.CAAReleaseMBID, ArtistMBIDs: mbids, MBArtists: mb,
		},
	}, nil
}
