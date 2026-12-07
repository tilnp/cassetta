package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Session writes are single statements on the writer, outside Write: they never bump db_generation (ADR-0013).
// Errors never include a token hash.

// CreateSession stores a session; errs.ErrConflict when its hash exists.
func (s *Store) CreateSession(ctx context.Context, se persistence.Session) error {
	err := s.writeQ.CreateSession(ctx, sqlcgen.CreateSessionParams{
		TokenHash: se.TokenHash, CreatedAt: se.CreatedAt.Unix(), ExpiresAt: se.ExpiresAt.Unix(),
		LastSeenAt: se.LastSeenAt.Unix(),
	})
	if isUniqueViolation(err) {
		return fmt.Errorf("sqlite: create session: %w", errs.ErrConflict)
	}
	if err != nil {
		return fmt.Errorf("sqlite: create session: %w", err)
	}
	return nil
}

// SessionByHash reads a session from the read pool; errs.ErrNotFound when there is none.
func (s *Store) SessionByHash(ctx context.Context, tokenHash []byte) (persistence.Session, error) {
	r, err := s.read.SessionByHash(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Session{}, fmt.Errorf("sqlite: session: %w", errs.ErrNotFound)
	}
	if err != nil {
		return persistence.Session{}, fmt.Errorf("sqlite: session: %w", err)
	}
	return persistence.Session{
		TokenHash: r.TokenHash, CreatedAt: time.Unix(r.CreatedAt, 0), ExpiresAt: time.Unix(r.ExpiresAt, 0),
		LastSeenAt: time.Unix(r.LastSeenAt, 0),
	}, nil
}

// TouchSession moves last_seen_at forward to at.
func (s *Store) TouchSession(ctx context.Context, tokenHash []byte, at time.Time) error {
	if err := s.writeQ.TouchSession(ctx, sqlcgen.TouchSessionParams{At: at.Unix(), TokenHash: tokenHash}); err != nil {
		return fmt.Errorf("sqlite: touch session: %w", err)
	}
	return nil
}

// DeleteSession deletes one session and reports whether there was one.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) (bool, error) {
	n, err := s.writeQ.DeleteSession(ctx, tokenHash)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete session: %w", err)
	}
	return n > 0, nil
}

// DeleteExpiredSessions deletes the sessions past their absolute expiry (at or before now) or idle since idleCutoff.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now, idleCutoff time.Time) (int64, error) {
	n, err := s.writeQ.DeleteExpiredSessions(ctx, sqlcgen.DeleteExpiredSessionsParams{
		Now: now.Unix(), IdleCutoff: idleCutoff.Unix(),
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: delete expired sessions: %w", err)
	}
	return n, nil
}

// DeleteAllSessions deletes every session.
func (s *Store) DeleteAllSessions(ctx context.Context) (int64, error) {
	n, err := s.writeQ.DeleteAllSessions(ctx)
	if err != nil {
		return 0, fmt.Errorf("sqlite: delete all sessions: %w", err)
	}
	return n, nil
}
