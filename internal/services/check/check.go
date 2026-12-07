// Package check verifies the database's invariants (docs/schema.md, Invariants) for `cassetta check`: what SQL
// checks by itself, plus canonical credit JSON, local_ts and the zone's rules, which need the domain's rules.
package check

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Violation is a broken invariant and the ids of the rows that break it: never names or other stored values.
type Violation struct {
	Invariant string
	IDs       []int64 // ascending, distinct; empty for a setting or a table without rowids
}

// Run checks every invariant in one snapshot and returns the broken ones, by name.
func Run(ctx context.Context, store persistence.Checker) ([]Violation, error) {
	var out []Violation
	err := store.Check(ctx, func(tx persistence.CheckTx) error {
		found, err := tx.Violations(ctx)
		if err != nil {
			return err
		}
		if ids, err := creditJSON(ctx, tx); err != nil {
			return err
		} else if len(ids) > 0 {
			found["credit_json"] = ids
		}
		loc, err := timezone(ctx, tx)
		if err != nil {
			return err
		}
		if loc == nil {
			found["timezone_setting"] = []int64{}
		} else if ids, err := localTS(ctx, tx, loc); err != nil {
			return err
		} else if len(ids) > 0 {
			found["local_ts"] = ids
		}
		if loc != nil {
			if ok, err := rulesCurrent(ctx, tx, loc); err != nil {
				return err
			} else if !ok {
				found["timezone_rules"] = []int64{}
			}
		}
		for name, ids := range found {
			out = append(out, Violation{Invariant: name, IDs: ids})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("check: %w", err)
	}
	slices.SortFunc(out, func(a, b Violation) int { return cmp.Compare(a.Invariant, b.Invariant) })
	return out, nil
}

// creditJSON lists the credits whose JSON columns aren't canonical: re-serializing them must change nothing
// (ADR-0008); a column that doesn't parse isn't canonical either.
func creditJSON(ctx context.Context, tx persistence.CheckTx) ([]int64, error) {
	var ids []int64
	err := tx.EachCreditJSON(ctx, func(id int64, artistNames, mbArtists, titleFeats string) error {
		names, err1 := credits.ParseNames(artistNames)
		mb, err2 := credits.ParseMBArtists(mbArtists)
		feats, err3 := credits.ParseNames(titleFeats)
		if err1 != nil || err2 != nil || err3 != nil || credits.CanonicalNames(names) != artistNames ||
			credits.CanonicalMBArtists(mb) != mbArtists || credits.CanonicalNames(feats) != titleFeats {
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

// timezone loads the timezone setting; nil when it is missing or doesn't name an IANA zone (ADR-0014).
func timezone(ctx context.Context, tx persistence.CheckTx) (*time.Location, error) {
	v, err := tx.Setting(ctx, persistence.SettingTimezone)
	if errors.Is(err, errs.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseZone(v), nil
}

// parseZone is the zone a setting value names (domaintime.LoadZone), or nil.
func parseZone(v json.RawMessage) *time.Location {
	var zone string
	if json.Unmarshal(v, &zone) != nil {
		return nil
	}
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		return nil
	}
	return loc
}

// rulesCurrent reports whether the stored timezone_rules are Same as this binary's fingerprint of loc (ADR-0014):
// missing or undecodable rules are not. serve's start rebuilds local_ts and stores them when they aren't.
func rulesCurrent(ctx context.Context, tx persistence.CheckTx, loc *time.Location) (bool, error) {
	v, err := tx.Setting(ctx, persistence.SettingTimezoneRules)
	if errors.Is(err, errs.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var stored domaintime.ZoneRules
	return json.Unmarshal(v, &stored) == nil && stored.Same(domaintime.Fingerprint(loc)), nil
}

// localTS lists the listens whose local_ts isn't LocalTS(listened_at) in the configured zone.
func localTS(ctx context.Context, tx persistence.CheckTx, loc *time.Location) ([]int64, error) {
	var ids []int64
	err := tx.EachListenTime(ctx, func(id, listenedAt, local int64) error {
		if domaintime.LocalTS(listenedAt, loc) != local {
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}
