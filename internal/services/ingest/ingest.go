package ingest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ErrKeyVersion means the catalog was derived with key rules other than the binary's, so new listens would be keyed
// differently from the stored ones. Restoring a backup derives the catalog again with the binary's (ADR-0010, ADR-0028).
var ErrKeyVersion = errors.New("ingest: the catalog's key version differs from the binary's: make a backup and restore it with this version")

// Service stores listens through one path for import and sync.
type Service struct {
	store persistence.Writer
	log   *slog.Logger
	now   func() time.Time

	maxCached int // maxCachedEntries; tests lower it
}

// maxCachedEntries is how many entries a batch's caches and its values to recount hold before they are emptied. The
// bytes of a batch don't bound them: 10 KiB of artist name can list over a thousand artists.
const maxCachedEntries = 20_000

// NewService returns the ingest service.
func NewService(store persistence.Writer, log *slog.Logger) *Service {
	return &Service{store: store, log: log, now: time.Now, maxCached: maxCachedEntries}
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
	var res Result
	err := s.store.Write(ctx, func(tx persistence.Tx) error {
		var err error
		res, err = s.IngestTx(ctx, tx, accountID, origin, batch)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	s.logResult(ctx, origin, res)
	return res, nil
}

// IngestTx is IngestBatch inside the caller's write transaction, which commits or rolls it back: a full sync's
// swap stores many batches in one (ADR-0017). It logs nothing.
func (s *Service) IngestTx(ctx context.Context, tx persistence.Tx, accountID int64, origin listen.Origin,
	batch []listen.Raw,
) (Result, error) {
	if origin != listen.OriginAPI && origin != listen.OriginExport {
		return Result{}, fmt.Errorf("ingest: unknown origin %q", origin)
	}
	res := Result{Rejected: map[listen.Reason]int{}}
	cfg, err := loadConfig(ctx, tx)
	if err != nil {
		return Result{}, err
	}
	b := &batchRun{
		ctx: ctx, tx: tx, cfg: cfg, account: accountID, origin: origin, res: &res,
		r: newResolver(ctx, tx, s.now()), stale: map[persistence.Stale]bool{}, credited: map[int64]bool{},
	}
	for _, raw := range batch {
		if err := b.add(raw); err != nil {
			return Result{}, err
		}
		if b.r.cached()+len(b.credited)+len(b.stale) > s.maxCached {
			if err := b.empty(); err != nil {
				return Result{}, err
			}
		}
	}
	if err := b.finish(); err != nil {
		return Result{}, err
	}
	return res, nil
}

// finish cleans up what the batch left: orphans and stale MBIDs of re-resolved listens, and the excluded bits. The
// display names and compilation flags it may have made stale are queued for the job's recount (Recount): recounting them
// here would read all their listens in every batch. Then it marks the statistics changed.
func (b *batchRun) finish() error {
	if _, err := b.tx.CleanUp(b.ctx, b.touched); err != nil {
		return err
	}
	if err := b.tx.RecomputeExcluded(b.ctx, b.written); err != nil {
		return err
	}
	if err := b.flushStale(); err != nil {
		return err
	}
	if b.res.Inserted+b.res.Updated+b.removed > 0 {
		b.tx.StatsChanged()
	}
	return nil
}

// empty empties the caches, which the next listens fill again from the transaction, and queues the values to recount.
func (b *batchRun) empty() error {
	b.r.empty()
	b.credited = map[int64]bool{}
	return b.flushStale()
}

// flushStale moves the values to recount to the queue; one that is queued already stays queued once.
func (b *batchRun) flushStale() error {
	values := slices.SortedFunc(maps.Keys(b.stale), func(x, y persistence.Stale) int {
		return cmp.Or(cmp.Compare(x.What, y.What), cmp.Compare(x.ID, y.ID))
	})
	b.stale = map[persistence.Stale]bool{}
	return b.tx.QueueStale(b.ctx, values)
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
	tz, err := domaintime.LoadZone(zone)
	if err != nil {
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
	written []int64 // listens inserted or re-resolved

	stale    map[persistence.Stale]bool // names and compilation flags to recount
	credited map[int64]bool             // ArtistIsCredited, cached for the batch

	touched persistence.Touched // the old and new entities of re-resolved or removed listens, for the cleanup
	removed int                 // listens RemoveTx deleted
}

// queue marks a value for the recount.
func (b *batchRun) queue(what persistence.StaleWhat, id int64) {
	b.stale[persistence.Stale{What: what, ID: id}] = true
}

// add stores one listen, or counts it as rejected or a duplicate. A sync copy of a stored listen whose LB mapping
// changed updates the mapping and re-resolves the listen (ADR-0017); any other copy changes nothing (ADR-0006).
func (b *batchRun) add(raw listen.Raw) error {
	ts, reason := listen.Validate(raw)
	if reason != listen.Valid {
		b.res.Rejected[reason]++
		return nil
	}
	mapping := mappingColumns(raw.Mapping)
	stored, found, err := b.tx.FindListen(b.ctx, b.account, ts, raw.RecordingMSID)
	if err != nil {
		return err
	}
	if found {
		if b.origin != listen.OriginAPI || stored.Mapping == mapping {
			b.res.Duplicates++
			return nil
		}
		return b.reresolve(stored.ID, raw.Mapping, mapping)
	}
	ids, err := b.entities(input(raw), raw.ReleaseGroupMBID)
	if errors.Is(err, resolve.ErrBlankArtist) || errors.Is(err, resolve.ErrBlankTrack) {
		// Validate rejects blank names first; this keeps the rule in one place if they ever diverge.
		b.res.Rejected[blankReason(err)]++
		return nil
	}
	if err != nil {
		return err
	}
	id, err := b.tx.InsertListen(b.ctx, persistence.NewListen{
		AccountID: b.account, ListenedAt: ts, RecordingMSID: raw.RecordingMSID, InsertedAt: listen.InsertedAt(raw.InsertedAt),
		ArtistName: raw.ArtistName, TrackName: raw.TrackName, ReleaseName: raw.ReleaseName,
		ReleaseArtistName: raw.ReleaseArtistName, ArtistNames: credits.CanonicalNames(raw.ArtistNames),
		ReleaseGroupMBID: raw.ReleaseGroupMBID, DurationMS: listen.DurationMS(raw.DurationMS), Origin: b.origin,
		Mapping: mapping, LocalTS: domaintime.LocalTS(ts, b.cfg.tz),
		TrackID: ids.TrackID, ReleaseID: ids.ReleaseID, CreditID: ids.CreditID,
	})
	if err != nil {
		return err
	}
	b.written = append(b.written, id)
	b.res.Inserted++
	return nil
}

// reresolve stores a stored listen's new LB mapping and resolves it again from its stored submitted columns: the
// copy's own submitted columns are never used (ADR-0006).
func (b *batchRun) reresolve(id int64, m listen.Mapping, columns persistence.MappingColumns) error {
	sub, err := b.tx.ListenSubmitted(b.ctx, id)
	if err != nil {
		return err
	}
	names, err := credits.ParseNames(sub.ArtistNames)
	if err != nil {
		return fmt.Errorf("ingest: stored artist_names of listen %d: %w", id, err)
	}
	ids, err := b.entities(resolve.Input{
		ArtistName: sub.ArtistName, TrackName: sub.TrackName, ArtistNames: names, ReleaseName: sub.ReleaseName,
		ReleaseArtistName: sub.ReleaseArtistName, MBArtists: m.MBArtists, ReleaseGroupMBID: sub.ReleaseGroupMBID,
		RecordingMBID: m.RecordingMBID, ReleaseMBID: m.ReleaseMBID,
	}, sub.ReleaseGroupMBID)
	if err != nil {
		return err
	}
	if err := b.tx.Reresolve(b.ctx, id, columns, ids); err != nil {
		return err
	}
	if ids.ReleaseID != 0 {
		b.queue(persistence.StaleCompilation, ids.ReleaseID)
	}
	b.touch(sub.Resolution)
	b.touch(ids)
	if err := b.moved(sub.Resolution, ids); err != nil {
		return err
	}
	b.written = append(b.written, id)
	b.res.Updated++
	return nil
}

// entities resolves a listen and finds or creates its credit, track and release, recording their MBIDs.
func (b *batchRun) entities(in resolve.Input, releaseGroupMBID string) (persistence.Resolution, error) {
	res, err := resolve.Listen(in, b.cfg.rules)
	if err != nil {
		return persistence.Resolution{}, err
	}
	creditID, err := b.r.credit(res)
	if err != nil {
		return persistence.Resolution{}, err
	}
	track, rel, err := b.r.trackAndRelease(res)
	if err != nil {
		return persistence.Resolution{}, err
	}
	if err := b.r.addMBIDs(track, rel, in.RecordingMBID, releaseGroupMBID); err != nil {
		return persistence.Resolution{}, err
	}
	for _, a := range res.Artists {
		e, err := b.r.artist(a) // cached by credit above
		if err != nil {
			return persistence.Resolution{}, err
		}
		b.observe(persistence.StaleArtistName, e, a.Name)
	}
	b.observe(persistence.StaleTrackTitle, track, res.Track.Title)
	ids := persistence.Resolution{TrackID: track.ID, CreditID: creditID}
	if rel != nil {
		ids.ReleaseID = rel.ID
		b.observe(persistence.StaleRelease, rel.Entity, res.Release.Title)
		album, err := b.r.artist(res.Release.AlbumArtist)
		if err != nil {
			return persistence.Resolution{}, err
		}
		if err := b.observeAlbumArtist(album, res.Release.AlbumArtist.Name); err != nil {
			return persistence.Resolution{}, err
		}
	}
	return ids, nil
}

// moved marks what a re-resolved listen left for a recount: its old track, its old release (name and compilation
// flag) and album artist, and the old credit's artists whose credited spelling the new credit doesn't carry. A
// re-map alone moves nothing (MusicBrainz data never keys an entity, ADR-0007, ADR-0009), but the credit rules
// can have changed since the insert, and incremental must equal rebuilt (ADR-0028).
func (b *batchRun) moved(old, now persistence.Resolution) error {
	if old.TrackID != now.TrackID {
		b.queue(persistence.StaleTrackTitle, old.TrackID)
	}
	if old.ReleaseID != 0 && old.ReleaseID != now.ReleaseID {
		b.queue(persistence.StaleRelease, old.ReleaseID)
		b.queue(persistence.StaleCompilation, old.ReleaseID)
		album, err := b.tx.ReleaseArtist(b.ctx, old.ReleaseID)
		if err != nil {
			return err
		}
		b.queue(persistence.StaleArtistName, album)
	}
	if old.CreditID == now.CreditID {
		return nil
	}
	before, err := b.tx.CreditArtists(b.ctx, old.CreditID)
	if err != nil {
		return err
	}
	after, err := b.tx.CreditArtists(b.ctx, now.CreditID)
	if err != nil {
		return err
	}
	kept := make(map[persistence.CreditArtist]bool, len(after))
	for _, a := range after {
		kept[a] = true
	}
	for _, a := range before {
		if !kept[a] {
			b.queue(persistence.StaleArtistName, a.ArtistID)
		}
	}
	return nil
}

// touch records a re-resolved listen's entities for the orphan cleanup and the MBID refresh (ADR-0017): its old
// credit may have lost its last listen, and the MBIDs its old mapping lent may be carried by no listen any more.
func (b *batchRun) touch(ids persistence.Resolution) {
	b.touched.Credits = append(b.touched.Credits, ids.CreditID)
	b.touched.Tracks = append(b.touched.Tracks, ids.TrackID)
	if ids.ReleaseID != 0 {
		b.touched.Releases = append(b.touched.Releases, ids.ReleaseID)
	}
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
