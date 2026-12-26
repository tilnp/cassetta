//go:build bench

package bench

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/importexport"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
	"github.com/tilnp/cassetta/internal/services/timezone"
	"github.com/tilnp/cassetta/internal/synth"
)

// The stats budgets at 1M listens (ADR-0013): top lists and the heatmap p95 ≤ 250 ms, all time and per year; the
// totals computed cold (not from the result cache) p95 ≤ 1 s.
const (
	chartBudget       = 250 * time.Millisecond
	coldTotalsBudget  = time.Second
	runsPerQuery      = 20
	exportEnvVariable = "CASSETTA_BENCH_EXPORT"
)

// TestBenchStats times the statistics on the M0 shape's 1M listens, ingested and analyzed as an import leaves them,
// against the budgets.
func TestBenchStats(t *testing.T) {
	ctx := t.Context()
	store, acct := benchDB(t)
	svc := ingest.NewService(store, slog.New(slog.DiscardHandler))
	var batch []listen.Raw
	inserted := 0
	timed(t, "ingesting 1M synthetic listens", func() error {
		cfg := synth.M0(1)
		cfg.Covers = synth.RealCovers
		for l := range cfg.Listen {
			if batch = append(batch, l); len(batch) == batchSize {
				inserted += ingestBatch(ctx, t, svc, batch)
				batch = nil
			}
		}
		if len(batch) > 0 {
			inserted += ingestBatch(ctx, t, svc, batch)
		}
		return nil
	})
	timed(t, "computing the covers, which the charts carry", func() error {
		return art.NewService(store, art.Options{Logger: slog.New(slog.DiscardHandler)}).Recompute(ctx)
	})
	timed(t, "ANALYZE", func() error { return store.AfterBulkWrite(ctx, persistence.BulkImport) })
	t.Logf("%d listens", inserted)
	benchStats(t, store, acct, true)
}

// TestBenchStatsExport times the same statistics on a real ListenBrainz export, imported through the import service:
// the path in CASSETTA_BENCH_EXPORT (kept in local/, never committed). Its numbers are reported against the budgets,
// which are set for 1M listens, without failing. Nothing from the export is logged but counts and timings.
func TestBenchStatsExport(t *testing.T) {
	path := os.Getenv(exportEnvVariable)
	if path == "" {
		t.Skipf("%s is unset: no real export to measure", exportEnvVariable)
	}
	ctx := access.WithRole(t.Context(), access.Admin)
	store, acct := benchDB(t)
	logger := slog.New(slog.DiscardHandler)
	imp := importexport.NewService(store, ingest.NewService(store, logger), joblock.New(t.TempDir()),
		importexport.Options{TmpDir: t.TempDir(), Logger: logger, Covers: art.NewService(store, art.Options{Logger: logger})})
	defer imp.Close()
	f, err := os.Open(path) //nolint:gosec // the operator's own file, named by the environment
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var job importexport.Job
	timed(t, "importing the export", func() error {
		started, err := imp.Start(ctx, f, true) // the bench account's name isn't the export's
		if err != nil {
			return err
		}
		imp.Wait()
		job, err = imp.Job(ctx, started.ID)
		return err
	})
	if job.Status != importexport.StatusOK {
		t.Fatalf("the import: status %s, error %s", job.Status, job.Error)
	}
	t.Logf("%d listens inserted (%d read)", job.Progress.Inserted, job.Progress.Listens)
	benchStats(t, store, acct, false)
}

// benchDB is a migrated database in Europe/Ljubljana with its zone rules stored and the current account.
func benchDB(t *testing.T) (*sqlite.Store, int64) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(ctx, db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, _ := domaintime.LoadZone("Europe/Ljubljana")
	if err := settings.Seed(ctx, store, tz); err != nil {
		t.Fatal(err)
	}
	acct, err := store.CreateAccount(ctx, "bench", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tzSvc := timezone.NewService(store, joblock.New(dir), slog.New(slog.DiscardHandler))
	if err := tzSvc.EnsureRulesAtStartup(ctx, timezone.StartupBackoff); err != nil {
		t.Fatal(err)
	}
	tzSvc.Close()
	return store, acct.ID
}

// timing is one query's samples.
type timing struct {
	p50, p95, max time.Duration
}

// measure runs fn once to warm SQLite's page cache, then runsPerQuery times, and returns the nearest-rank
// percentiles.
func measure(t *testing.T, fn func() error) timing {
	t.Helper()
	if err := fn(); err != nil {
		t.Fatal(err)
	}
	d := make([]time.Duration, runsPerQuery)
	for i := range d {
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatal(err)
		}
		d[i] = time.Since(start)
	}
	return percentiles(d)
}

func percentiles(d []time.Duration) timing {
	slices.Sort(d)
	rank := func(p float64) time.Duration { return d[int(math.Ceil(p*float64(len(d))))-1] }
	return timing{p50: rank(0.50), p95: rank(0.95), max: d[len(d)-1]}
}

func ms(d time.Duration) string {
	return strconv.FormatFloat(float64(d.Microseconds())/1000, 'f', 1, 64)
}

// report logs a timing against its budget (0: none) and fails the test when enforce and the p95 is over it.
func report(t *testing.T, what string, tm timing, budget time.Duration, enforce bool) {
	t.Helper()
	verdict := ""
	if budget > 0 {
		verdict = fmt.Sprintf("budget %s: within", budget)
		if tm.p95 > budget {
			verdict = fmt.Sprintf("budget %s: OVER", budget)
		}
	}
	t.Logf("%-34s p50 %7s ms  p95 %7s ms  max %7s ms  %s", what, ms(tm.p50), ms(tm.p95), ms(tm.max), verdict)
	if enforce && budget > 0 && tm.p95 > budget {
		t.Errorf("%s: p95 %s ms is over the budget of %s (ADR-0013)", what, ms(tm.p95), budget)
	}
}

// benchStats times the charts, the heatmap and the totals for all time and every year with listens, and the warm
// totals through the service. Cold means not from the result cache: the store's queries, which the service runs on
// a miss, with SQLite's page cache warmed by a first run.
func benchStats(t *testing.T, store *sqlite.Store, account int64, enforce bool) {
	t.Helper()
	ctx := access.WithRole(t.Context(), access.Admin)
	page := persistence.Page{Limit: stats.DefaultLimit}
	queries := []struct {
		name string
		run  func(context.Context, persistence.StatsRange) error
	}{
		{"top artists", func(ctx context.Context, r persistence.StatsRange) error {
			_, err := store.TopArtists(ctx, r, page)
			return err
		}},
		{"top releases", func(ctx context.Context, r persistence.StatsRange) error {
			_, err := store.TopReleases(ctx, r, page)
			return err
		}},
		{"top tracks", func(ctx context.Context, r persistence.StatsRange) error {
			_, err := store.TopTracks(ctx, r, page)
			return err
		}},
		{"heatmap", func(ctx context.Context, r persistence.StatsRange) error {
			_, err := store.Heatmap(ctx, r)
			return err
		}},
	}
	type span struct {
		label string
		r     persistence.StatsRange
	}
	periods := []span{{"all time", persistence.StatsRange{AccountID: account, Start: math.MinInt64, End: math.MaxInt64}}}
	heat, err := store.Heatmap(ctx, periods[0].r)
	if err != nil {
		t.Fatal(err)
	}
	var years []int
	for _, d := range heat {
		if y := timeframe.DayTime(d.Day).Year(); !slices.Contains(years, y) {
			years = append(years, y)
		}
	}
	for _, y := range years {
		spec, err := timeframe.Parse(timeframe.Year, strconv.Itoa(y), "", "")
		if err != nil {
			t.Fatal(err)
		}
		rng := spec.Range(time.Now(), time.UTC)
		periods = append(periods, span{strconv.Itoa(y), persistence.StatsRange{AccountID: account, Start: rng.Start, End: rng.End}})
	}

	allTime := map[string]timing{} // by query
	worst := map[string]timing{}   // by query, the year with the highest p95
	worstYear := map[string]string{}
	for _, p := range periods {
		for _, q := range queries {
			tm := measure(t, func() error { return q.run(ctx, p.r) })
			if p.label == "all time" {
				allTime[q.name] = tm
			} else if tm.p95 > worst[q.name].p95 {
				worst[q.name], worstYear[q.name] = tm, p.label
			}
			report(t, q.name+", "+p.label, tm, chartBudget, enforce)
		}
		tm := measure(t, func() error { _, err := store.Totals(ctx, p.r); return err })
		if p.label == "all time" {
			allTime["totals cold"] = tm
		} else if tm.p95 > worst["totals cold"].p95 {
			worst["totals cold"], worstYear["totals cold"] = tm, p.label
		}
		report(t, "totals cold, "+p.label, tm, coldTotalsBudget, enforce)
	}

	svc := stats.NewService(store, period.NewService(store, period.Options{}), stats.Options{})
	if err := svc.WarmTotals(ctx); err != nil {
		t.Fatal(err)
	}
	everything := stats.Query{Timeframe: timeframe.AllTime}
	warmAdmin := measure(t, func() error { _, err := svc.Totals(ctx, everything); return err })
	warmGuest := measure(t, func() error { _, err := svc.Totals(t.Context(), everything); return err })

	t.Log("summary, p95 against the ADR-0013 budgets:")
	for _, q := range queries {
		report(t, q.name+", all time", allTime[q.name], chartBudget, false)
		report(t, fmt.Sprintf("%s, per year (worst %s)", q.name, worstYear[q.name]), worst[q.name], chartBudget, false)
	}
	report(t, "totals cold, all time", allTime["totals cold"], coldTotalsBudget, false)
	report(t, fmt.Sprintf("totals cold, per year (worst %s)", worstYear["totals cold"]), worst["totals cold"], coldTotalsBudget, false)
	report(t, "totals warm (cache hit), admin", warmAdmin, 0, false)
	report(t, "totals warm (cache hit), guest", warmGuest, 0, false)

	benchRewind(t, store, account, enforce)
}
