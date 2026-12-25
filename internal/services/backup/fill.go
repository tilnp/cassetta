package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/account"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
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
}

// fill reads the whole archive into db, which is empty. The archive is checked while it is read, so db is good only when fill
// returns nil.
func fill(ctx context.Context, a *backupfile.Archive, db persistence.FreshDatabase) error {
	f := &filler{ctx: ctx, db: db, accounts: map[int64]int64{}, settings: map[string]json.RawMessage{}}
	if err := a.Read(ctx, backupfile.Handler{Account: f.account, Setting: f.setting, SyncRun: f.syncRun, Listen: f.listen}); err != nil {
		return err
	}
	return f.prepare()
}

func invalid(rule string) error { return fmt.Errorf("%w: %s", backupfile.ErrInvalid, rule) }

// validTime reports whether a Unix time is one of the years JSON can show, as a listen's.
func validTime(ts int64) bool { return ts >= 0 && ts < listen.MaxListenedAt }

func (f *filler) account(a backupfile.Account) error {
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

func (f *filler) syncRun(backupfile.SyncRun) error { return errors.ErrUnsupported }

func (f *filler) listen(backupfile.Listen) error { return errors.ErrUnsupported }

// noLock is the job lock of a database nobody else sees.
type noLock struct{}

func (noLock) TryAcquire() (func() error, error) { return func() error { return nil }, nil }
