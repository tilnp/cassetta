package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	_ "time/tzdata" // the timezone setting must not depend on the system's zoneinfo

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ErrKeyVersion means the catalog was derived with key rules other than the binary's, so new listens would be keyed
// differently from the stored ones; `cassetta rebuild` re-derives it first (ADR-0028).
var ErrKeyVersion = errors.New("ingest: the catalog's key version differs from the binary's: run cassetta rebuild")

// Service stores listens through one path for import and sync.
type Service struct {
	store persistence.Writer
	log   *slog.Logger
	now   func() time.Time
}

// NewService returns the ingest service.
func NewService(store persistence.Writer, log *slog.Logger) *Service {
	return &Service{store: store, log: log, now: time.Now}
}

// Result counts what a batch did.
type Result struct {
	Inserted   int // new listens
	Updated    int // stored listens whose LB mapping a sync changed, re-resolved
	Duplicates int // copies of stored listens that changed nothing
	Rejected   map[listen.Reason]int
}

// IngestBatch stores a batch of listens of one account in one write transaction (ADR-0006, ADR-0017): each is
// validated (a rejected one is only counted), deduplicated on (account, listened_at, recording_msid), resolved
// and inserted with its entities. The log gets counts only, never a submitted value (ADR-0020).
func (s *Service) IngestBatch(ctx context.Context, accountID int64, origin listen.Origin, batch []listen.Raw) (Result, error) {
	if origin != listen.OriginAPI && origin != listen.OriginExport {
		return Result{}, fmt.Errorf("ingest: unknown origin %q", origin)
	}
	var res Result
	err := s.store.Write(ctx, func(tx persistence.Tx) error {
		res = Result{Rejected: map[listen.Reason]int{}}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		b := &batchRun{
			ctx: ctx, tx: tx, cfg: cfg, account: accountID, origin: origin, res: &res,
			r: newResolver(ctx, tx, s.now()),
		}
		for _, raw := range batch {
			if err := b.add(raw); err != nil {
				return err
			}
		}
		if res.Inserted+res.Updated > 0 {
			tx.StatsChanged()
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	s.logResult(ctx, origin, res)
	return res, nil
}

func (s *Service) logResult(ctx context.Context, origin listen.Origin, res Result) {
	rejected := make([]any, 0, len(listen.Reasons))
	for _, r := range listen.Reasons {
		if n := res.Rejected[r]; n > 0 {
			rejected = append(rejected, slog.Int(string(r), n))
		}
	}
	s.log.InfoContext(ctx, "ingest batch", "origin", string(origin), "inserted", res.Inserted, "updated", res.Updated,
		"duplicates", res.Duplicates, slog.Group("rejected", rejected...))
}

// config is what a batch reads from the settings: the timezone and the credit rules.
type config struct {
	tz    *time.Location
	rules credits.Rules
}

// errBadSetting never quotes the stored value.
var errBadSetting = errors.New("ingest: a setting holds an invalid value")

func loadConfig(ctx context.Context, tx persistence.Tx) (config, error) {
	var (
		version    int
		zone       string
		cfg        config
		separators []string
		neverSplit []string
	)
	for key, dst := range map[string]any{
		persistence.SettingKeyVersion: &version,
		persistence.SettingTimezone:   &zone,
		persistence.SettingSeparators: &separators,
		persistence.SettingNeverSplit: &neverSplit,
	} {
		v, err := tx.Setting(ctx, key)
		if err != nil {
			return config{}, fmt.Errorf("ingest: setting %s: %w", key, err)
		}
		if err := json.Unmarshal(v, dst); err != nil {
			return config{}, fmt.Errorf("ingest: setting %s: %w", key, errBadSetting)
		}
	}
	if version != keys.Version {
		return config{}, ErrKeyVersion
	}
	tz, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return config{}, fmt.Errorf("ingest: setting %s: %w", persistence.SettingTimezone, errBadSetting)
	}
	overrides, err := tx.CreditOverrides(ctx)
	if err != nil {
		return config{}, err
	}
	cfg.tz = tz
	cfg.rules = credits.Rules{Separators: separators, NeverSplit: neverSplit, Overrides: overrides}
	return cfg, nil
}

// batchRun is one IngestBatch call inside its transaction.
type batchRun struct {
	ctx     context.Context
	tx      persistence.Tx
	cfg     config
	account int64
	origin  listen.Origin
	res     *Result
	r       *resolver
}

// add stores one listen, or counts it as rejected or a duplicate.
func (b *batchRun) add(raw listen.Raw) error {
	ts, reason := listen.Validate(raw)
	if reason != listen.Valid {
		b.res.Rejected[reason]++
		return nil
	}
	if _, found, err := b.tx.FindListen(b.ctx, b.account, ts, raw.RecordingMSID); err != nil {
		return err
	} else if found {
		b.res.Duplicates++
		return nil
	}
	res, err := resolve.Listen(input(raw), b.cfg.rules)
	if err != nil { // Validate rejects blank names first; this keeps the rule in one place if they ever diverge
		b.res.Rejected[blankReason(err)]++
		return nil
	}
	creditID, err := b.r.credit(res)
	if err != nil {
		return err
	}
	track, rel, err := b.r.trackAndRelease(res)
	if err != nil {
		return err
	}
	if err := b.r.addMBIDs(track, rel, raw.Mapping.RecordingMBID, raw.ReleaseGroupMBID); err != nil {
		return err
	}
	l := persistence.NewListen{
		AccountID: b.account, ListenedAt: ts, RecordingMSID: raw.RecordingMSID, InsertedAt: raw.InsertedAt,
		ArtistName: raw.ArtistName, TrackName: raw.TrackName, ReleaseName: raw.ReleaseName,
		ReleaseArtistName: raw.ReleaseArtistName, ArtistNames: credits.CanonicalNames(raw.ArtistNames),
		ReleaseGroupMBID: raw.ReleaseGroupMBID, DurationMS: raw.DurationMS, Origin: b.origin,
		Mapping: mappingColumns(raw.Mapping), LocalTS: domaintime.LocalTS(ts, b.cfg.tz),
		TrackID: track.ID, CreditID: creditID,
	}
	if rel != nil {
		l.ReleaseID = rel.ID
	}
	if _, err := b.tx.InsertListen(b.ctx, l); err != nil {
		return err
	}
	b.res.Inserted++
	return nil
}

func blankReason(err error) listen.Reason {
	if errors.Is(err, resolve.ErrBlankTrack) {
		return listen.ReasonBlankTrack
	}
	return listen.ReasonBlankArtist
}

// input is the resolution input of a raw listen.
func input(raw listen.Raw) resolve.Input {
	return resolve.Input{
		ArtistName: raw.ArtistName, TrackName: raw.TrackName, ArtistNames: raw.ArtistNames,
		ReleaseName: raw.ReleaseName, ReleaseArtistName: raw.ReleaseArtistName, MBArtists: raw.Mapping.MBArtists,
		ReleaseGroupMBID: raw.ReleaseGroupMBID, RecordingMBID: raw.Mapping.RecordingMBID,
		ReleaseMBID: raw.Mapping.ReleaseMBID,
	}
}

// mappingColumns is the LB mapping as stored: the lists in canonical JSON (ADR-0008).
func mappingColumns(m listen.Mapping) persistence.MappingColumns {
	return persistence.MappingColumns{
		RecordingMBID: m.RecordingMBID, ReleaseMBID: m.ReleaseMBID, CAAReleaseMBID: m.CAAReleaseMBID,
		ArtistMBIDs: credits.CanonicalNames(m.ArtistMBIDs), MBArtists: credits.CanonicalMBArtists(m.MBArtists),
	}
}
