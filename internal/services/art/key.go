package art

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// keySize is the size of the key that signs the covers' addresses (ADR-0022).
const keySize = 32

// Why there is no key: before the first start, or a stored value that is none, which the error never quotes. Neither wraps a
// typed error: without a key an answer is a 500, not a 404.
var (
	errNoKey      = errors.New("art: no key is stored")
	errDamagedKey = errors.New("art: the stored key isn't one")
)

// EnsureKey makes the key at the first start and keeps it from then on. A damaged one is replaced: the addresses given
// out with it are invalid either way. serve calls it before the first request.
func (s *Service) EnsureKey(ctx context.Context) error {
	switch _, err := s.key(ctx); {
	case errors.Is(err, errDamagedKey):
		s.log.WarnContext(ctx, "the key that signs the covers' addresses was damaged: a new one replaces it")
		return s.RotateKey(ctx)
	case errors.Is(err, errNoKey):
		return s.RotateKey(ctx)
	default:
		return err
	}
}

// key reads the key. It is read again for every answer, never kept: `cassetta rotate-art-key` changes it from another
// process while the server runs.
func (s *Service) key(ctx context.Context) ([]byte, error) {
	v, err := s.store.Setting(ctx, persistence.SettingArtKey)
	if errors.Is(err, errs.ErrNotFound) {
		return nil, errNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("art: key: %w", err)
	}
	var k []byte // base64 in JSON
	if json.Unmarshal(v, &k) != nil || len(k) != keySize {
		return nil, errDamagedKey
	}
	return k, nil
}

// RotateKey stores a new random key: every address given out so far ends at once.
func (s *Service) RotateKey(ctx context.Context) error {
	k := make([]byte, keySize)
	_, _ = rand.Read(k) // never fails (crypto/rand)
	v, err := json.Marshal(k)
	if err != nil {
		return fmt.Errorf("art: key: %w", err)
	}
	if err := s.store.SetSetting(ctx, persistence.SettingArtKey, v); err != nil {
		return fmt.Errorf("art: store the key: %w", err)
	}
	return nil
}
