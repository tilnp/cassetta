// Package timezone changes the configured timezone (ADR-0014): every listen's local_ts is rebuilt in one
// transaction under the global job lock (ADR-0017).
package timezone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Store is what a rebuild writes through.
type Store interface {
	persistence.Writer
	persistence.Maintainer
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// Service changes the timezone.
type Service struct {
	store Store
	lock  Locker
	log   *slog.Logger
}

// NewService returns the timezone service.
func NewService(store Store, lock Locker, log *slog.Logger) *Service {
	return &Service{store: store, lock: lock, log: log}
}

// invalidZone never quotes the name.
var invalidZone = &errs.ValidationError{Fields: []errs.FieldError{{Path: "/timezone", Rule: "ianaZone"}}}

// Set makes zone, an IANA name, the configured timezone: in one transaction every listen's local_ts is rebuilt with
// domain/time.LocalTS, the setting and the fingerprint of the zone's rules stored and db_generation bumped
// (ADR-0013), then the planner's statistics are refreshed (ADR-0003). It returns a *errs.ValidationError for a name
// that isn't a zone and errs.ErrBusy while another job holds the lock; a failure leaves the old zone, rules and
// values.
func (s *Service) Set(ctx context.Context, zone string) (err error) {
	loc, err := load(zone)
	if err != nil {
		return err
	}
	value, err := json.Marshal(zone)
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	rules, err := json.Marshal(domaintime.Fingerprint(loc))
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	release, err := s.lock.TryAcquire()
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	defer func() {
		if rerr := release(); rerr != nil {
			err = errors.Join(err, fmt.Errorf("timezone: release the job lock: %w", rerr))
		}
	}()
	var changed int
	if err := s.store.Write(ctx, func(tx persistence.Tx) error {
		var err error
		if changed, err = tx.RebuildLocalTS(ctx, func(ts int64) int64 { return domaintime.LocalTS(ts, loc) }); err != nil {
			return err
		}
		if err := tx.SetSetting(ctx, persistence.SettingTimezone, value); err != nil {
			return err
		}
		if err := tx.SetSetting(ctx, persistence.SettingTimezoneRules, rules); err != nil {
			return err
		}
		tx.StatsChanged() // period boundaries move with the zone even where no listen changed
		return nil
	}); err != nil {
		return fmt.Errorf("timezone: rebuild: %w", err)
	}
	s.log.InfoContext(ctx, "timezone rebuild", "listens", changed)
	if err := s.store.AfterBulkWrite(ctx, persistence.BulkTimezone); err != nil {
		// The rebuild is committed and correct; only the planner works from older statistics until the next one.
		s.log.WarnContext(ctx, "planner statistics not refreshed after the timezone rebuild", "err", err.Error())
	}
	return nil
}

// load resolves an IANA zone name (domaintime.LoadZone).
func load(zone string) (*time.Location, error) {
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		return nil, invalidZone
	}
	return loc, nil
}
