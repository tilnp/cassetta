package art

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/mbid"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// errNoCover is every "no cover now" (ADR-0022): one error, so nothing tells a wrong address from something hidden.
var errNoCover = fmt.Errorf("art: no cover: %w", errs.ErrNotFound)

// Cover returns an entity's cover, a JPEG, for an address that Cassetta signed; errs.ErrNotFound when there is none to show the
// caller now, errs.ErrUnavailable when the server stops while it is fetched. The signature is verified first, with nothing read
// but the setting and the key; only then is the entity looked up, and the address must be that of its cover as it is now. A
// signature only says that Cassetta gave the address out: what a guest may see is decided here, every time (ADR-0012), and
// it is nothing while neither a timeframe nor Rewind is open to guests. Nothing is sent to the archive for an address that isn't valid.
func (s *Service) Cover(ctx context.Context, kind Kind, id int64, size Size, a Signed) ([]byte, error) {
	on, err := s.enabled(ctx)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, errNoCover
	}
	sg, err := s.signer(ctx)
	if err != nil {
		return nil, err
	}
	if !sg.verify(a, kind, id) {
		return nil, errNoCover
	}
	c, err := s.store.CoverOf(ctx, kind, id)
	if errors.Is(err, errs.ErrNotFound) || err == nil && !mbid.Valid(c.MBID) {
		return nil, errNoCover
	}
	if err != nil {
		return nil, fmt.Errorf("art: %w", err)
	}
	if !sg.names(a, kind, id, c.MBID) || c.Hidden && access.RoleOf(ctx) != access.Admin {
		return nil, errNoCover
	}
	if err := s.periods.AuthorizeAny(ctx); errors.Is(err, errs.ErrForbidden) {
		return nil, errNoCover
	} else if err != nil {
		return nil, fmt.Errorf("art: %w", err)
	}
	data, err := s.stored(ctx, c.MBID, size)
	if errors.Is(err, errNotStored) {
		data, err = s.fetcher.get(ctx, c.MBID, size)
	}
	if errors.Is(err, errNoneNow) {
		return nil, errNoCover
	}
	return data, err
}

// stored returns a stored cover, or errNotStored. If it has to wait until others are checked, it waits as for a fetch: at most
// waitLimit (then errNoneNow), and not once the server stops (boundwait.ErrStopping) or the caller left (ctx's error).
func (s *Service) stored(ctx context.Context, mbid string, size Size) (data []byte, err error) {
	err = boundwait.Do(ctx, s.fetcher.ctx, waitLimit, func(ctx context.Context) error {
		data, err = s.files.get(ctx, mbid, size)
		return err
	})
	if errors.Is(err, boundwait.ErrLimit) {
		return nil, errNoneNow
	}
	return data, err
}

// enabled reads the setting cover_art. Its errors never wrap a typed one: a setting that is unset or malformed is a 500, not
// a 404, and nothing is sent.
func (s *Service) enabled(ctx context.Context) (bool, error) {
	raw, err := s.store.Setting(ctx, persistence.SettingCoverArt)
	if errors.Is(err, errs.ErrNotFound) {
		return false, errors.New("art: the setting cover_art is unset")
	}
	if err != nil {
		return false, fmt.Errorf("art: read the setting cover_art: %w", err)
	}
	var on *bool
	if json.Unmarshal(raw, &on) != nil || on == nil {
		return false, errors.New("art: the setting cover_art is malformed")
	}
	return *on, nil
}
