// Package backup makes a backup of what can't be derived again, and restores one (ADR-0019).
package backup

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/persistence"
)

// keptSettings are the settings in a backup: those the admin can change, by key.
var keptSettings = []string{
	persistence.SettingCoverArt, persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore, persistence.SettingGuestTimeframes,
	persistence.SettingSyncSchedule, persistence.SettingTimezone,
}

// leftSettings are left out: secrets, what belongs to one database or binary, and the credit rules, which nothing can change
// before M11.
var leftSettings = []string{
	persistence.SettingAdminCredential, persistence.SettingArtKey, persistence.SettingCoversGeneration, persistence.SettingDBGeneration,
	persistence.SettingKeyVersion, persistence.SettingNeverSplit, persistence.SettingSeparators, persistence.SettingTimezoneRules,
}

// WriteOptions configure Write. Zero limits are backupfile.DefaultLimits, a zero time is now.
type WriteOptions struct {
	Limits backupfile.Limits
	App    string // the version of Cassetta, for the manifest
	Now    time.Time
}

// Write writes a backup of one snapshot of src to w, as a stream. It asks for no role: the API does (Service), and whoever can
// run the command can read the database. On an error what was written isn't a complete backup. The snapshot is open until w
// has taken everything, so the caller bounds how long w may take.
func Write(ctx context.Context, src persistence.BackupSource, w io.Writer, opts WriteOptions) error {
	if opts.Limits == (backupfile.Limits{}) {
		opts.Limits = backupfile.DefaultLimits()
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	return src.Snapshot(ctx, func(tx persistence.BackupTx) error {
		b := backupfile.NewWriter(w, opts.Limits, opts.App, opts.Now)
		if err := writeRecords(ctx, tx, b); err != nil {
			return err
		}
		return b.Close()
	})
}

func writeRecords(ctx context.Context, tx persistence.BackupTx, b *backupfile.Writer) error {
	accounts, err := tx.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		if err := b.Account(backupfile.Account{ID: a.ID, Username: a.LBUsername, CreatedAt: a.CreatedAt.Unix(), Current: a.IsCurrent}); err != nil {
			return err
		}
	}
	settings, err := tx.Settings(ctx)
	if err != nil {
		return err
	}
	for _, key := range keptSettings {
		if v, ok := settings[key]; ok {
			if err := b.Setting(backupfile.Setting{Key: key, Value: jsontext.Value(v)}); err != nil {
				return err
			}
		}
	}
	runs, err := tx.FinishedSyncRuns(ctx)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if err := b.SyncRun(syncRunRecord(r)); err != nil {
			return err
		}
	}
	return tx.EachListen(ctx, func(l persistence.StoredRaw) error {
		rec, err := listenRecord(l)
		if err != nil {
			return err
		}
		return b.Listen(rec)
	})
}

func syncRunRecord(r persistence.SyncRun) backupfile.SyncRun {
	out := backupfile.SyncRun{
		Account: r.AccountID, Mode: string(r.Mode), Status: string(r.Status), StartedAt: r.StartedAt.Unix(), FinishedAt: r.FinishedAt.Unix(),
		Fetched: r.Fetched, Inserted: r.Inserted, Updated: r.Updated, Vanished: r.Vanished, Error: r.Error,
	}
	if len(r.Rejected) > 0 {
		out.Rejected = make(map[string]int64, len(r.Rejected))
		for reason, n := range r.Rejected {
			out.Rejected[string(reason)] = n
		}
	}
	if c := r.Reconciliation; c != nil {
		out.Reconciled = &backupfile.Reconciled{LBCount: c.LBCount, LocalCount: c.LocalCount}
	}
	return out
}

func listenRecord(l persistence.StoredRaw) (backupfile.Listen, error) {
	names, err1 := credits.ParseNames(l.ArtistNames)
	mbids, err2 := credits.ParseNames(l.Mapping.ArtistMBIDs)
	artists, err3 := credits.ParseMBArtists(l.Mapping.MBArtists)
	if err := cmp.Or(err1, err2, err3); err != nil {
		return backupfile.Listen{}, fmt.Errorf("backup: a stored list: %w", err)
	}
	out := backupfile.Listen{
		Account: l.AccountID, Origin: string(l.Origin), ListenedAt: l.ListenedAt, RecordingMSID: l.RecordingMSID, InsertedAt: l.InsertedAt,
		ArtistName: l.ArtistName, TrackName: l.TrackName, ReleaseName: l.ReleaseName, ReleaseArtistName: l.ReleaseArtistName,
		ArtistNames: names, ReleaseGroupMBID: l.ReleaseGroupMBID, DurationMS: l.DurationMS,
		Mapping: backupfile.Mapping{
			RecordingMBID: l.Mapping.RecordingMBID, ReleaseMBID: l.Mapping.ReleaseMBID, CAAReleaseMBID: l.Mapping.CAAReleaseMBID, ArtistMBIDs: mbids,
		},
	}
	for _, a := range artists {
		out.Mapping.Artists = append(out.Mapping.Artists, backupfile.MappedArtist{Name: a.CreditName, MBID: a.MBID, JoinPhrase: a.JoinPhrase})
	}
	return out, nil
}
