package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// SettingsService reads and changes the admin's settings; services/settings implements it.
type SettingsService interface {
	Read(ctx context.Context) (settings.Settings, error)
}

func (s strictServer) GetSettings(ctx context.Context, _ gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	st, err := s.settings.Read(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetSettings200JSONResponse{Timezone: st.Timezone}
	if st.LBUsername != "" {
		out.LbUsername = &st.LBUsername
	}
	return out, nil
}
