package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// errInvalidJSON never quotes the value: settings may hold anything an admin typed.
var errInvalidJSON = errors.New("sqlite: a setting value must be valid JSON")

// compactJSON validates a setting value and removes insignificant whitespace.
func compactJSON(v json.RawMessage) (string, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, v); err != nil {
		return "", errInvalidJSON
	}
	return b.String(), nil
}

// Setting returns key's value from the read pool; errs.ErrNotFound when it is unset.
func (s *Store) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	return setting(ctx, s.read, key)
}

// Settings returns the values of the keys that are set, read in one statement: all from one state.
func (s *Store) Settings(ctx context.Context, keys ...string) (persistence.Settings, error) {
	rows, err := s.read.AllSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: settings: %w", err)
	}
	out := make(persistence.Settings, len(keys))
	for _, r := range rows {
		if slices.Contains(keys, r.Key) {
			out[r.Key] = json.RawMessage(r.Value)
		}
	}
	return out, nil
}

func setting(ctx context.Context, q *sqlcgen.Queries, key string) (json.RawMessage, error) {
	v, err := q.Setting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("sqlite: setting %s: %w", key, errs.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: setting %s: %w", key, err)
	}
	return json.RawMessage(v), nil
}

// SetSetting stores key's value; ctx bounds only the wait for the writer (finish). It never bumps db_generation (ADR-0013).
func (s *Store) SetSetting(ctx context.Context, key string, value json.RawMessage) error {
	v, err := compactJSON(value)
	if err != nil {
		return err
	}
	return s.finish(ctx, func(ctx context.Context, t *Tx) error {
		if err := t.q.SetSetting(ctx, sqlcgen.SetSettingParams{Key: key, Value: v}); err != nil {
			return fmt.Errorf("sqlite: set setting %s: %w", key, err)
		}
		return nil
	})
}

// SeedSettings stores each value whose key is unset, in one transaction.
func (s *Store) SeedSettings(ctx context.Context, values map[string]json.RawMessage) error {
	compact := make(map[string]string, len(values))
	for k, v := range values {
		c, err := compactJSON(v)
		if err != nil {
			return fmt.Errorf("sqlite: seed setting %s: %w", k, err)
		}
		compact[k] = c
	}
	return s.write(ctx, func(t *Tx) error {
		for _, k := range slices.Sorted(maps.Keys(compact)) {
			if err := t.q.SeedSetting(ctx, sqlcgen.SeedSettingParams{Key: k, Value: compact[k]}); err != nil {
				return fmt.Errorf("sqlite: seed setting %s: %w", k, err)
			}
		}
		return nil
	})
}

// SetSettings stores every value in one transaction: all of them, or none when one isn't valid JSON. It never bumps
// db_generation (ADR-0013). ctx bounds only the wait for the writer (finish).
func (s *Store) SetSettings(ctx context.Context, values map[string]json.RawMessage) error {
	compact := make(map[string]string, len(values))
	for k, v := range values {
		c, err := compactJSON(v)
		if err != nil {
			return fmt.Errorf("sqlite: set setting %s: %w", k, err)
		}
		compact[k] = c
	}
	return s.finish(ctx, func(ctx context.Context, t *Tx) error {
		for _, k := range slices.Sorted(maps.Keys(compact)) {
			if err := t.q.SetSetting(ctx, sqlcgen.SetSettingParams{Key: k, Value: compact[k]}); err != nil {
				return fmt.Errorf("sqlite: set setting %s: %w", k, err)
			}
		}
		return nil
	})
}

// SetSetting stores key's value inside the transaction.
func (t *Tx) SetSetting(ctx context.Context, key string, value json.RawMessage) error {
	v, err := compactJSON(value)
	if err != nil {
		return err
	}
	if err := t.q.SetSetting(ctx, sqlcgen.SetSettingParams{Key: key, Value: v}); err != nil {
		return fmt.Errorf("sqlite: set setting %s: %w", key, err)
	}
	return nil
}
