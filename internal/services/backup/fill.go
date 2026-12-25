package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/account"
	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// filler writes a backup's records into a fresh database. A record that breaks a rule is a backupfile.ErrInvalid, whose text
// names the rule and never a value.
type filler struct {
	ctx context.Context
	db  persistence.FreshDatabase

	accounts map[int64]int64 // the backup's account ids to the database's
	names    []string        // the usernames so far
	current  bool            // one account is the current one
	settings map[string]json.RawMessage
	ready    bool // the settings are stored

	ingest  *ingest.Service
	batch   []listen.Raw // of one account and origin
	bytes   int          // about what batch holds
	account int64        // of batch, the database's id
	origin  listen.Origin
	listens int64       // stored so far
	stored  func(int64) // told listens after each batch
}

// A batch of listens is stored in one transaction: at most this many, and early once it holds about this many bytes.
const (
	batchSize  = 1_000
	batchBytes = 8 << 20
)

// fill reads the whole archive into db, which is empty. The archive is checked while it is read, so db is good only when fill
// returns nil. stored is told the number of listens stored so far.
func fill(ctx context.Context, a *backupfile.Archive, db persistence.FreshDatabase, log *slog.Logger, stored func(listens int64)) error {
	f := &filler{
		ctx: ctx, db: db, accounts: map[int64]int64{}, settings: map[string]json.RawMessage{}, ingest: ingest.NewService(db, log), stored: stored,
	}
	if err := a.Read(ctx, backupfile.Handler{Account: f.addAccount, Setting: f.setting, SyncRun: f.syncRun, Listen: f.listen}); err != nil {
		return err
	}
	if err := f.prepare(); err != nil {
		return err
	}
	return f.flush()
}

func invalid(rule string) error { return fmt.Errorf("%w: %s", backupfile.ErrInvalid, rule) }

// validTime reports whether a Unix time is one of the years JSON can show, as a listen's.
func validTime(ts int64) bool { return ts >= 0 && ts < listen.MaxListenedAt }

func (f *filler) addAccount(a backupfile.Account) error {
	if _, ok := f.accounts[a.ID]; ok {
		return invalid("an account's id is given twice")
	}
	if account.UsernameRule(a.Username) != "" || !validTime(a.CreatedAt) {
		return invalid("an account")
	}
	for _, name := range f.names {
		if account.SameUser(name, a.Username) {
			return invalid("a user has two accounts")
		}
	}
	if a.Current && f.current {
		return invalid("two current accounts")
	}
	stored, err := f.db.CreateAccount(f.ctx, a.Username, a.Current, time.Unix(a.CreatedAt, 0))
	if err != nil {
		return err
	}
	f.accounts[a.ID], f.names, f.current = stored.ID, append(f.names, a.Username), f.current || a.Current
	return nil
}

func (f *filler) setting(s backupfile.Setting) error {
	if _, ok := f.settings[s.Key]; ok {
		return invalid("a setting is given twice")
	}
	v, err := settings.Check(s.Key, json.RawMessage(s.Value))
	if err != nil {
		return invalid("a setting")
	}
	f.settings[s.Key] = v
	return nil
}

// prepare stores the settings, once: the first listen needs them. One that the backup doesn't have gets its default, except the
// timezone, on which every statistic depends.
func (f *filler) prepare() error {
	if f.ready {
		return nil
	}
	if !f.current {
		return invalid("no current account")
	}
	if f.settings[persistence.SettingTimezone] == nil {
		return invalid("no timezone")
	}
	if err := f.db.SetSettings(f.ctx, f.settings); err != nil {
		return err
	}
	if err := settings.Seed(f.ctx, f.db, nil); err != nil {
		return err
	}
	// The rules of the zone, which the times of the listens to come are computed with (ADR-0014).
	if _, err := timezone.NewService(f.db, noLock{}, slog.New(slog.DiscardHandler)).EnsureRules(f.ctx); err != nil {
		return err
	}
	f.ready = true
	return nil
}

// errorClass is what an error class of a sync looks like.
var errorClass = regexp.MustCompile(`^[a-z_]{1,64}$`)

func (f *filler) syncRun(r backupfile.SyncRun) error {
	id, ok := f.accounts[r.Account]
	out := persistence.SyncRun{
		AccountID: id, Mode: persistence.SyncMode(r.Mode), Status: persistence.SyncStatus(r.Status),
		StartedAt: time.Unix(r.StartedAt, 0), FinishedAt: time.Unix(r.FinishedAt, 0), Error: r.Error,
		SyncCounts: persistence.SyncCounts{Fetched: r.Fetched, Inserted: r.Inserted, Updated: r.Updated, Vanished: r.Vanished},
	}
	ok = ok && validTime(r.StartedAt) && validTime(r.FinishedAt) && min(r.Fetched, r.Inserted, r.Updated, r.Vanished) >= 0
	switch out.Mode {
	case persistence.SyncIncremental, persistence.SyncFull, persistence.SyncRange:
	default:
		ok = false
	}
	switch out.Status {
	case persistence.SyncFailed:
		ok = ok && errorClass.MatchString(r.Error)
	case persistence.SyncOK, persistence.SyncSkipped:
		ok = ok && r.Error == ""
	default: // a running one is in no backup
		ok = false
	}
	for reason, n := range r.Rejected {
		ok = ok && n >= 0 && slices.Contains(listen.Reasons, listen.Reason(reason))
		if out.Rejected == nil {
			out.Rejected = make(map[listen.Reason]int64, len(r.Rejected))
		}
		out.Rejected[listen.Reason(reason)] = n
	}
	if c := r.Reconciled; c != nil {
		ok = ok && min(c.LBCount, c.LocalCount) >= 0
		out.Reconciliation = &persistence.Reconciliation{LBCount: c.LBCount, LocalCount: c.LocalCount}
	}
	if !ok {
		return invalid("a sync run")
	}
	return f.db.AddSyncRun(f.ctx, out)
}

func (f *filler) listen(l backupfile.Listen) error {
	if err := f.prepare(); err != nil {
		return err
	}
	id, ok := f.accounts[l.Account]
	origin := listen.Origin(l.Origin)
	raw, size, valid := rawListen(l)
	if !ok || !valid || origin != listen.OriginAPI && origin != listen.OriginExport {
		return invalid("a listen")
	}
	if id != f.account || origin != f.origin || len(f.batch) == batchSize || f.bytes >= batchBytes {
		if err := f.flush(); err != nil {
			return err
		}
	}
	f.account, f.origin, f.batch, f.bytes = id, origin, append(f.batch, raw), f.bytes+size
	return nil
}

// rawListen is a listen as the ingest path takes it and about how many bytes it holds. It is not valid when it can't be from a
// database: one that ingest would change while storing it, or over the size limit every stored listen was held to (ADR-0018).
func rawListen(l backupfile.Listen) (raw listen.Raw, size int, valid bool) {
	raw = listen.Raw{
		ListenedAt: json.Number(strconv.FormatInt(l.ListenedAt, 10)), RecordingMSID: l.RecordingMSID, InsertedAt: l.InsertedAt,
		ArtistName: l.ArtistName, TrackName: l.TrackName, ReleaseName: l.ReleaseName, ReleaseArtistName: l.ReleaseArtistName,
		ArtistNames: l.ArtistNames, ReleaseGroupMBID: l.ReleaseGroupMBID, DurationMS: l.DurationMS,
		Mapping: listen.Mapping{
			RecordingMBID: l.Mapping.RecordingMBID, ReleaseMBID: l.Mapping.ReleaseMBID, CAAReleaseMBID: l.Mapping.CAAReleaseMBID,
			ArtistMBIDs: l.Mapping.ArtistMBIDs,
		},
	}
	submitted := len(l.ArtistName) + len(l.TrackName) + len(l.ReleaseName) + len(l.ReleaseArtistName) + len(l.ReleaseGroupMBID)
	for _, n := range l.ArtistNames {
		submitted += len(n) + 3 // its quotes and a comma or bracket count too, as in the limit an import and a sync apply
	}
	const listItem = 48 // about what an element of a list holds besides its text
	size = submitted + len(l.RecordingMSID) + len(l.Mapping.RecordingMBID) + len(l.Mapping.ReleaseMBID) + len(l.Mapping.CAAReleaseMBID) +
		listItem*(len(l.ArtistNames)+len(l.Mapping.ArtistMBIDs)+len(l.Mapping.Artists))
	for _, id := range l.Mapping.ArtistMBIDs {
		size += len(id)
	}
	for _, a := range l.Mapping.Artists {
		size += len(a.Name) + len(a.MBID) + len(a.JoinPhrase)
		raw.Mapping.MBArtists = append(raw.Mapping.MBArtists, credits.MBArtist{CreditName: a.Name, MBID: a.MBID, JoinPhrase: a.JoinPhrase})
	}
	return raw, size, submitted <= listen.MaxSubmittedBytes && listen.InsertedAt(l.InsertedAt) == l.InsertedAt &&
		listen.DurationMS(l.DurationMS) == l.DurationMS
}

// flush stores the batch through the one ingest path (ADR-0028), which derives its catalog. Every listen must be new and valid:
// the database it is from held it.
func (f *filler) flush() error {
	if len(f.batch) == 0 {
		return nil
	}
	res, err := f.ingest.IngestBatch(f.ctx, f.account, f.origin, f.batch)
	if err != nil {
		return err
	}
	if res.Inserted != len(f.batch) {
		return invalid("a listen that is given twice or that no database holds")
	}
	f.listens += int64(len(f.batch))
	clear(f.batch)
	f.batch, f.bytes = f.batch[:0], 0
	f.stored(f.listens)
	return nil
}

// noLock is the job lock of a database nobody else sees.
type noLock struct{}

func (noLock) TryAcquire() (func() error, error) { return func() error { return nil }, nil }
