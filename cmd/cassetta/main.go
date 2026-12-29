// Command cassetta is the Cassetta server and its maintenance commands.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/domain/setupcode"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/auth"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/health"
	"github.com/tilnp/cassetta/internal/services/importexport"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/lbsync"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/setup"
	"github.com/tilnp/cassetta/internal/services/stats"
	"github.com/tilnp/cassetta/internal/services/timezone"
	"github.com/tilnp/cassetta/internal/services/uploads"
	"github.com/tilnp/cassetta/internal/version"
	"github.com/tilnp/cassetta/web"
)

// What the data directory holds: the database, the one the last restore replaced (ADR-0019), the uploads and the stored covers,
// which a backup leaves out (ADR-0022).
const (
	dbFile         = "cassetta.db"
	safetyCopyFile = "before-restore.db"
	tmpDir         = "tmp"
	artDir         = "cache/art"
)

const usage = `usage: cassetta <command>

commands:
  backup         write a backup (a zip file) to standard output, also while the server runs
  check          verify the database's invariants: exit 0 none broken, 1 broken (or the check couldn't run)
  hash-password  read the admin password from standard input and print its argon2id hash for
                 CASSETTA_ADMIN_PASSWORD_HASH (15 to 1,024 characters; asked twice on a terminal)
  healthcheck    exit 0 if the local server's /readyz answers 200, else 1 (Docker HEALTHCHECK)
  rotate-art-key make a new key for the covers' addresses: those given out so far stop working, also on a running server
  set-password   read a new admin password from standard input (15 to 1,024 characters; asked twice on a terminal) and store it: it
                 counts at once, also on a running server, and everybody is signed out
  serve          run the HTTP server (configuration from CASSETTA_* variables)
  version        print the build version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code: 0 ok, 1 failure, 2 usage error.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage) // nothing left to report to if stderr fails
		return 2
	}
	switch args[0] {
	case "backup":
		return backupCmd(args[1:], stdout, stderr)
	case "check":
		return checkCmd(args[1:], stdout, stderr)
	case "hash-password":
		return hashPassword(args[1:], stdinInput{os.Stdin}, stdout, stderr)
	case "healthcheck":
		return healthcheck(stderr)
	case "rotate-art-key":
		return rotateArtKey(args[1:], stdout, stderr)
	case "set-password":
		return setPassword(args[1:], stdinInput{os.Stdin}, stdout, stderr)
	case "serve":
		return serve(stderr)
	case "version":
		if _, err := fmt.Fprintf(stdout, "cassetta %s\n", version.String()); err != nil {
			return 1
		}
		return 0
	default:
		if cmd, ok := extraCommands[args[0]]; ok {
			return cmd(args[1:], stdout, stderr)
		}
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// extraCommands are the commands of a special build: an e2e build adds fake-lb and fake-caa (ADR-0020); the default build none.
var extraCommands = map[string]func(args []string, stdout, stderr io.Writer) int{}

// serve runs the server until SIGTERM or SIGINT, then shuts down gracefully (exit 0), also while it still starts.
func serve(stderr io.Writer) int {
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	defer takeStdLog(logger)()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := prepareDataDir(ctx, cfg.DataDir, logger); err != nil {
		return startupFailed(ctx, logger, "database unavailable", err)
	}
	db, err := openDB(ctx, cfg.DataDir, cfg.Timezone)
	if err != nil {
		return startupFailed(ctx, logger, "database unavailable", err)
	}
	defer func() { _ = db.Close() }()
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())

	// Before the first request: an installation that isn't new has a password, or doesn't start, and the sessions of another one end.
	needed, err := ensurePassword(ctx, store, readOldVariable(), logger)
	if errors.As(err, new(refusal)) {
		return startupFailed(ctx, logger, "refusing to start without an admin password", err)
	}
	if err != nil {
		return startupFailed(ctx, logger, "database unavailable", err)
	}
	var code setupcode.Code
	if needed {
		code = setupcode.New()
	}
	authSvc := auth.NewService(store, auth.Options{SetupCode: code, Logger: logger, Stopping: ctx})
	if err := authSvc.EnsureCredential(ctx); err != nil {
		return startupFailed(ctx, logger, "database unavailable", err)
	}

	// Before the server listens and before the startup zone check takes the job lock: the uploads, imports, syncs
	// and restores a crash interrupted are cleaned up (ADR-0017, ADR-0018, ADR-0019).
	lock := joblock.New(cfg.DataDir)
	ingestSvc := ingest.NewService(store, logger)
	periodSvc := period.NewService(store, period.Options{})
	statsSvc := newStats(ctx, store, periodSvc) // imports and syncs warm its cache
	rewindSvc := rewind.NewService(store, periodSvc, statsSvc.Results())
	warm := warmer{statsSvc.WarmTotals, rewindSvc.Warm}
	defer statsSvc.Close() // before the database's: a read that was ended may still use it
	artSvc := art.NewService(store, art.Options{
		Logger: logger, Dir: filepath.Join(cfg.DataDir, artDir), Archive: newArchive(userAgent("")), // never the contact
	})
	defer artSvc.Close() // before the database's, as statsSvc: a fetch reads the setting
	if err := artSvc.EnsureKey(ctx); err != nil {
		return startupFailed(ctx, logger, "database unavailable", err)
	}
	artSvc.CleanUp()
	settingsSvc := settings.NewService(store)
	settingsSvc.StopWith(ctx)
	gate := uploads.NewGate(uploads.DefaultRateBurst, uploads.DefaultRateEvery, nil) // one upload at a time, an export or a backup
	importSvc := importexport.NewService(store, ingestSvc, lock, importexport.Options{
		TmpDir: filepath.Join(cfg.DataDir, tmpDir), Gate: gate, Covers: artSvc, Warmer: warm, Logger: logger,
	})
	if err := importSvc.CleanUp(ctx); err != nil {
		return startupFailed(ctx, logger, "import cleanup failed", err)
	}
	syncSvc := lbsync.NewService(store, ingestSvc, newLB(userAgent(cfg.Contact), logger), lock,
		lbsync.Options{Covers: artSvc, Warmer: warm, Logger: logger})
	if err := syncSvc.CleanUp(ctx); err != nil {
		return startupFailed(ctx, logger, "sync cleanup failed", err)
	}
	sched := lbsync.NewScheduler(syncConfig(settingsSvc), syncSvc.RunScheduled, lbsync.SchedulerOptions{Logger: logger})
	restoreSvc := backup.NewRestorer(store, lock, backup.RestoreOptions{
		TmpDir: filepath.Join(cfg.DataDir, tmpDir), SafetyCopy: filepath.Join(cfg.DataDir, safetyCopyFile), Gate: gate,
		OnRestored: sched.Wake, // the runs follow the restored schedule and zone
		Warm:       warm.Warm, Logger: logger,
	})
	if err := restoreSvc.CleanUp(ctx); err != nil {
		return startupFailed(ctx, logger, "restore cleanup failed", err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return startupFailed(ctx, logger, "listen failed", err)
	}
	logger.Info("listening", "addr", ln.Addr().String(), "version", version.String())
	if needed {
		logSetupCode(stderr, code)
	}

	healthSvc := health.NewService(store, logger)
	tzSvc := timezone.NewService(store, lock, logger) // one: a change wakes the startup check
	backupSvc := backup.NewService(store, backup.Options{App: version.String(), Logger: logger})
	settingsSvc.OnScheduleChange(sched.Wake) // the runs follow the schedule and the zone without a restart
	tzSvc.OnChange(sched.Wake)
	tzSvc.ComputeCovers(artSvc.Recompute)
	tzSvc.WarmWith(warm.Warm)
	rulesDone := ensureRules(ctx, healthSvc, tzSvc)
	leftoversDone := finishLeftovers(ctx, rulesDone, ingestSvc, artSvc, lock, warm, logger)
	srv := api.NewHTTPServer(newHandler(ctx, cfg, logger, services{
		health: healthSvc, auth: authSvc, setup: setup.NewService(store, nil, logger),
		settings: settingsSvc, timezone: tzSvc, imports: importSvc, syncs: syncSvc, stats: statsSvc,
		rewind: rewindSvc, viewer: periodSvc, art: artSvc, backups: backupSvc, restores: restoreSvc,
	}), logger)
	// Once the shutdown begins, an upload waiting for the job lock and a request waiting for a cover are answered (503) at
	// once, as a JSON body still being received is (newHandler's ctx), and a running import, restore or
	// sync is interrupted: none holds the shutdown up.
	srv.RegisterOnShutdown(artSvc.Close)
	srv.RegisterOnShutdown(importSvc.Close)
	srv.RegisterOnShutdown(restoreSvc.Close)
	srv.RegisterOnShutdown(func() { sched.Close(); syncSvc.Close() })
	sched.Start()
	err = api.Run(ctx, srv, ln, api.ShutdownTimeout)
	stop() // ends a rebuild that still waits for the job lock (when Run failed), then waits for it
	<-rulesDone
	<-leftoversDone
	importSvc.Close()  // waits: an interrupted import is recorded (failed, interrupted) before the database closes
	restoreSvc.Close() // waits: an interrupted restore removes its files, one that is swapping in its database finishes
	sched.Close()      // waits, as the sync service does: an interrupted sync is recorded before the database closes
	syncSvc.Close()
	tzSvc.Close() // a timezone change the API started finishes; a handler that outlived the shutdown starts none
	if err != nil {
		logger.Error("server stopped with an error", "err", err)
		return 1
	}
	logger.Info("stopped")
	return 0
}

// startupFailed logs why a startup step failed and returns serve's exit code: 1, or 0 when serve was told to stop
// meanwhile, which is what ends a step early then. A database with a newer schema is an error even so (ADR-0029).
func startupFailed(ctx context.Context, logger *slog.Logger, msg string, err error) int {
	var newer *sqlite.NewerSchemaError
	if ctx.Err() != nil && !errors.As(err, &newer) {
		logger.Info("stopped", "during", "startup", "err", err)
		return 0
	}
	logger.Error(msg, "err", err)
	return 1
}

// newLB is the ListenBrainz client serve syncs with: the real API through the allowlisted outbound client
// (ADR-0020). The tests replace it with one for a fake LB, so that no test reaches ListenBrainz.
var newLB = func(userAgent string, logger *slog.Logger) lbsync.LB {
	return lbclient.NewDefault(userAgent, logger)
}

// newArchive is the Cover Art Archive serve gets covers from (ADR-0022), through the allowlisted outbound client. The tests
// replace it, as newLB.
var newArchive = func(userAgent string) art.Archive { return caaclient.NewDefault(userAgent) }

// userAgent is what ListenBrainz asks for (question 26): "cassetta/<version>", with the operator's contact
// (CASSETTA_CONTACT, validated by config) as a comment when one is set. It is never logged.
func userAgent(contact string) string {
	ua := "cassetta/" + version.String()
	if contact != "" {
		ua += " (" + contact + ")"
	}
	return ua
}

// syncConfig reads the scheduler's config from the settings: the schedule and the zone.
func syncConfig(s *settings.Service) func(context.Context) (lbsync.ScheduleConfig, error) {
	return func(ctx context.Context) (lbsync.ScheduleConfig, error) {
		sch, loc, err := s.SyncConfig(ctx)
		if err != nil {
			return lbsync.ScheduleConfig{}, err
		}
		return lbsync.ScheduleConfig{Enabled: sch.Enabled, IntervalHours: sch.IntervalHours, Zone: loc}, nil
	}
}

// ensureRules makes local_ts follow this binary's zone rules (ADR-0014) in the background, holding readiness until
// it has: /readyz answers 503 meanwhile. It retries until it succeeds or ctx ends; the channel closes when it is done.
func ensureRules(ctx context.Context, h *health.Service, tz *timezone.Service) <-chan struct{} {
	release := h.Hold()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if tz.EnsureRulesAtStartup(ctx, timezone.StartupBackoff) == nil {
			release()
		}
	}()
	return done
}

// warmer reads the statistics that are opened first into the result cache, one part after the other (ADR-0013, ADR-0033).
type warmer []func(context.Context) error

// Warm runs every part, also when an earlier one failed, until ctx ends.
func (w warmer) Warm(ctx context.Context) error {
	var failed error
	for _, part := range w {
		if err := ctx.Err(); err != nil {
			return errors.Join(failed, err)
		}
		failed = errors.Join(failed, part(ctx))
	}
	return failed
}

// finishLeftovers does in the background what a job that was killed or cut off left: it recounts the queued names
// (ADR-0010) and computes the covers, after an upgrade too (ADR-0022). Then it warms the result cache, which starts empty. It runs after the zone check, which needs the job
// lock first. Readiness doesn't wait for it: until it is done only names and covers can be out of date, as while a job
// runs. The channel closes when it is done or ctx ends.
func finishLeftovers(ctx context.Context, rulesDone <-chan struct{}, names *ingest.Service, covers *art.Service,
	lock *joblock.Lock, warm warmer, logger *slog.Logger,
) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-rulesDone
		names.RecountAtStartup(ctx, lock, timezone.StartupBackoff)
		covers.RecomputeAtStartup(ctx, lock, timezone.StartupBackoff)
		if err := warm.Warm(ctx); err != nil && ctx.Err() == nil { // a shutdown is no failure
			logger.WarnContext(ctx, "warming the statistics at the start failed", "err", err.Error())
		}
	}()
	return done
}

// makePrivate is how the database's files get their mode (ADR-0015). The tests replace it with that of a file system that keeps none.
var makePrivate = func(create bool, path string) error {
	if create {
		return sqlite.CreatePrivate(path)
	}
	return sqlite.MakePrivate(path)
}

// prepareDataDir creates the data directory if needed and makes the files with the database's content readable by their owner only: the
// password's hash is in them (ADR-0015). Some network drives can't do that, which is a warning, not a failed start.
func prepareDataDir(ctx context.Context, dataDir string, logger *slog.Logger) error {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return fmt.Errorf("create the data directory: %w", err)
	}
	safetyCopy := filepath.Join(dataDir, safetyCopyFile)
	err := errors.Join(makePrivate(true, filepath.Join(dataDir, dbFile)), makePrivate(false, safetyCopy),
		makePrivate(false, safetyCopy+persistence.UnplacedSuffix))
	if err != nil {
		logger.WarnContext(ctx, "other users of this computer may be able to read the database's files, which hold the password's hash", "err", err.Error())
	}
	return nil
}

// openDB opens the database in the data directory, applies the embedded migrations and seeds the
// settings that are unset (the timezone from CASSETTA_TIMEZONE). A database with a newer schema than the binary's is
// refused before anything is written to it (ADR-0029).
func openDB(ctx context.Context, dataDir string, tz *time.Location) (*sqlite.DB, error) {
	db, err := sqlite.Open(ctx, filepath.Join(dataDir, dbFile))
	if err != nil {
		return nil, err
	}
	if err := sqlite.Migrate(ctx, db, sqlite.EmbeddedMigrations()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := settings.Seed(ctx, sqlite.NewStore(db, sqlite.EmbeddedMigrations()), tz); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// services are what the HTTP layer calls; nil ones answer 503.
type services struct {
	health   *health.Service // shared with the startup jobs that hold readiness
	auth     api.Authenticator
	setup    api.Setup
	settings api.SettingsService
	timezone api.TimezoneChanger
	imports  api.Importer
	syncs    api.Syncer
	stats    api.Stats
	rewind   api.Rewind
	viewer   api.ViewerService
	art      api.Art
	backups  api.Backups
	restores api.Restores
}

// newStats is the statistics service: once ctx is done, what it hasn't answered yet is refused.
func newStats(ctx context.Context, store *sqlite.Store, p *period.Service) *stats.Service {
	return stats.NewService(store, p, stats.Options{Stopping: ctx})
}

// newHandler wires the services to the HTTP layer: the composition root (ADR-0002). Once ctx is done, the server is
// shutting down.
func newHandler(ctx context.Context, cfg config.Config, logger *slog.Logger, svc services) http.Handler {
	return api.NewHandler(api.Options{
		Logger:         logger,
		SecureCookies:  cfg.SecureCookies,
		TrustedProxies: cfg.TrustedProxies,
		Version:        version.String(),
		Health:         svc.health,
		Auth:           svc.auth,
		Setup:          svc.setup,
		Settings:       svc.settings,
		Timezone:       svc.timezone,
		Imports:        svc.imports,
		Syncs:          svc.syncs,
		Stats:          svc.stats,
		Rewind:         svc.rewind,
		Viewer:         svc.viewer,
		Art:            svc.art,
		Backups:        svc.backups,
		Restores:       svc.restores,
		Stopping:       ctx,
		SPA:            web.Dist(),
	})
}
