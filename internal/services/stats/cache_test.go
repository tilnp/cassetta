package stats_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// counting counts the statistic reads that reach the database.
type counting struct {
	*sqlite.Store
	reads atomic.Int64
}

func (c *counting) TopArtists(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	c.reads.Add(1)
	return c.Store.TopArtists(ctx, r, p)
}

func (c *counting) TopTracks(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	c.reads.Add(1)
	return c.Store.TopTracks(ctx, r, p)
}

func (c *counting) TopReleases(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	c.reads.Add(1)
	return c.Store.TopReleases(ctx, r, p)
}

func (c *counting) Heatmap(ctx context.Context, r persistence.StatsRange) ([]persistence.DayCount, error) {
	c.reads.Add(1)
	return c.Store.Heatmap(ctx, r)
}

func (c *counting) Totals(ctx context.Context, r persistence.StatsRange) (persistence.Totals, error) {
	c.reads.Add(1)
	return c.Store.Totals(ctx, r)
}

// countingService is the fixture's service over a counting store.
func (f *fixture) countingService(size int) (*stats.Service, *counting) {
	c := &counting{Store: f.store}
	return stats.NewService(c, period.NewService(f.store, period.Options{}), stats.Options{
		Now: func() time.Time { return f.now }, CacheSize: size,
	}), c
}

// reads runs fn and returns how many statistic reads reached the database.
func reads(t *testing.T, c *counting, fn func() error) int64 {
	t.Helper()
	before := c.reads.Load()
	if err := fn(); err != nil {
		t.Fatal(err)
	}
	return c.reads.Load() - before
}

// A repeated read is served from the cache, per operation and page; the streaks reuse the heatmap's days.
func TestCacheHits(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", "LP"))
	svc, c := f.countingService(0)
	ops := map[string]func() error{
		"top artists":  func() error { _, err := svc.TopArtists(admin(t), allTime); return err },
		"top tracks":   func() error { _, err := svc.TopTracks(admin(t), allTime); return err },
		"top releases": func() error { _, err := svc.TopReleases(admin(t), allTime); return err },
		"heatmap":      func() error { _, err := svc.Heatmap(admin(t), allTime); return err },
		"totals":       func() error { _, err := svc.Totals(admin(t), allTime); return err },
	}
	for name, op := range ops {
		if n := reads(t, c, op); n != 1 {
			t.Errorf("%s, first read: %d reads", name, n)
		}
		if n := reads(t, c, op); n != 0 {
			t.Errorf("%s, second read: %d reads, want a cache hit", name, n)
		}
	}
	if n := reads(t, c, func() error { _, err := svc.Streaks(admin(t), allTime); return err }); n != 0 {
		t.Errorf("streaks after the heatmap: %d reads, want its cached days", n)
	}
	page := allTime
	page.Limit = 1
	if n := reads(t, c, func() error { _, err := svc.TopArtists(admin(t), page); return err }); n != 1 {
		t.Errorf("another page: %d reads, want a miss", n)
	}
	if n := reads(t, c, func() error { _, err := svc.TopArtists(admin(t), q("year", "2025")); return err }); n != 1 {
		t.Errorf("another range: %d reads, want a miss", n)
	}
}

// A db_generation bump from another connection (as a CLI rebuild makes it) invalidates the cache; an ingest
// bumps it too, and the next read sees its listens.
func TestCacheFollowsTheGeneration(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", ""))
	svc, c := f.countingService(0)
	total := func() int64 {
		t.Helper()
		got, err := svc.Totals(admin(t), allTime)
		if err != nil {
			t.Fatal(err)
		}
		return got.Plays
	}
	total()
	other, err := sqlite.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	if _, err := other.Write.ExecContext(t.Context(),
		`UPDATE settings SET value = CAST(value AS INTEGER) + 1 WHERE key = 'db_generation'`); err != nil {
		t.Fatal(err)
	}
	if n := reads(t, c, func() error { total(); return nil }); n != 1 {
		t.Fatalf("after another connection's bump: %d reads, want a miss", n)
	}
	f.add(f.play("2025-01-02 10:00", "Alpha", "Song", ""))
	if got := total(); got != 2 {
		t.Fatalf("after an ingest: %d plays, want the new listen counted", got)
	}
}

// The cache keeps at most its size; the least recently used entry goes first.
func TestCacheBound(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", ""))
	svc, c := f.countingService(2)
	read := func(year string) int64 {
		return reads(t, c, func() error { _, err := svc.Totals(admin(t), q("year", year)); return err })
	}
	read("2023")
	read("2024")
	read("2023") // 2024 is now the least recently used
	read("2025") // drops 2024
	if n := read("2023"); n != 0 {
		t.Fatalf("2023: %d reads, want a hit", n)
	}
	if n := read("2024"); n != 1 {
		t.Fatalf("2024: %d reads, want it dropped", n)
	}
}

// One cached totals entry answers the admin and a guest, each with their own distinct counts.
func TestCacheTotalsServeBothRoles(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", ""), f.play("2025-01-01 11:00", "Hush", "Secret", ""))
	f.hide("artists", "Hush")
	svc, c := f.countingService(0)
	var adminTotals, guestTotals stats.Totals
	n := reads(t, c, func() (err error) {
		if adminTotals, err = svc.Totals(admin(t), allTime); err != nil {
			return err
		}
		guestTotals, err = svc.Totals(t.Context(), allTime)
		return err
	})
	if n != 1 || adminTotals.Artists != 2 || guestTotals.Artists != 1 || guestTotals.Plays != 2 {
		t.Fatalf("%d reads; admin %+v, guest %+v", n, adminTotals, guestTotals)
	}
}

// Warming reads the all-time totals once; the admin's and a guest's next reads are hits. Before setup it reads nothing.
func TestWarmTotals(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", ""))
	svc, c := f.countingService(0)
	if n := reads(t, c, func() error { return svc.WarmTotals(t.Context()) }); n != 1 {
		t.Fatalf("warming: %d reads", n)
	}
	n := reads(t, c, func() error {
		if _, err := svc.Totals(admin(t), allTime); err != nil {
			return err
		}
		_, err := svc.Totals(t.Context(), allTime)
		return err
	})
	if n != 0 {
		t.Fatalf("after warming: %d reads, want hits", n)
	}
	empty := newFixtureIn(t, "UTC", false)
	esvc, ec := empty.countingService(0)
	if n := reads(t, ec, func() error { return esvc.WarmTotals(t.Context()) }); n != 0 {
		t.Fatalf("before setup: %d reads", n)
	}
}

// The last 24 hours aren't cached: their range moves every second, so an entry would never be read again and would
// push out ones that are, such as the warmed all-time totals (ADR-0013).
func TestCacheSkipsTheLast24Hours(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", ""))
	svc, c := f.countingService(1)
	allTimeTotals := func() error { _, err := svc.Totals(admin(t), allTime); return err }
	reads(t, c, allTimeTotals)
	for range 2 {
		f.now = f.now.Add(time.Second)
		if _, err := svc.Totals(admin(t), stats.Query{Timeframe: "last-24-hours"}); err != nil {
			t.Fatal(err)
		}
	}
	if n := reads(t, c, allTimeTotals); n != 0 {
		t.Fatalf("all-time totals after two last-24-hours reads: %d reads, want a hit", n)
	}
}
