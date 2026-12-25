package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/services/health"
)

// HealthChecker reports readiness; services/health implements it.
type HealthChecker interface {
	Ready(ctx context.Context) health.Report
}

// strictServer implements the generated strict server interface.
type strictServer struct {
	version       string
	health        HealthChecker
	auth          Authenticator
	setup         Setup
	settings      SettingsService
	timezone      TimezoneChanger
	imports       Importer
	syncs         Syncer
	stats         Stats
	rewind        Rewind
	viewer        ViewerService
	art           Art
	backups       Backups
	restores      Restores
	download      downloadLimits
	secureCookies bool
}

var _ gen.StrictServerInterface = strictServer{}

func (s strictServer) GetLivez(context.Context, gen.GetLivezRequestObject) (gen.GetLivezResponseObject, error) {
	return gen.GetLivez200JSONResponse{Status: gen.LivenessStatusOk, Version: s.version}, nil
}

func (s strictServer) GetReadyz(ctx context.Context, _ gen.GetReadyzRequestObject) (gen.GetReadyzResponseObject, error) {
	var rep health.Report // no checker: not ready
	if s.health != nil {
		rep = s.health.Ready(ctx)
	}
	body := gen.Readiness{Status: gen.ReadinessStatusOk, Version: s.version}
	if !rep.Ready {
		body.Status = gen.ReadinessStatusUnavailable
		return gen.GetReadyz503JSONResponse(body), nil
	}
	return gen.GetReadyz200JSONResponse(body), nil
}
