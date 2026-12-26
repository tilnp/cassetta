//go:build bench

package bench

import (
	"runtime"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
	rewindservice "github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// Rewind's budgets at 1M listens (ADR-0033), p95.
const (
	historyBudget     = 2500 * time.Millisecond
	rewindWarmBudget  = 50 * time.Millisecond
	rewindBudget      = time.Second             // a week, a month or a year, with the history warm
	rewindAllTimeCold = 2500 * time.Millisecond // all time, with the history warm
)

// benchRewind times the scans that Rewind is computed from.
func benchRewind(t *testing.T, store *sqlite.Store, account int64, enforce bool) {
	t.Helper()
	read := func() (h *rewind.History, err error) {
		err = store.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
			cat, err := tx.Catalog(t.Context(), rewind.MaxBytes)
			if err != nil {
				return err
			}
			scan := rewind.NewHistoryScan(cat)
			if err := tx.EachPlay(t.Context(), persistence.StatsRange{AccountID: account, Start: 0, End: 1 << 40}, func(p rewind.Play) error {
				scan.Add(p)
				return nil
			}); err != nil {
				return err
			}
			h = scan.Result()
			return nil
		})
		return h, err
	}
	report(t, "rewind: history", measure(t, func() error { _, err := read(); return err }), historyBudget, enforce)
	before := liveHeap()
	h, err := read()
	if err != nil {
		t.Fatal(err)
	}
	kept := liveHeap() - before
	t.Logf("rewind: a history of %d listens keeps %.1f MiB: %d artists, %d days with something new, %d gaps, %d + %d + %d milestones",
		h.Plays, float64(kept)/(1<<20), len(h.Artists), len(h.NewDays), len(h.Gaps), len(h.ArtistMarks), len(h.ReleaseMarks), len(h.TrackMarks))
	if enforce && kept > stats.DefaultCacheBytes {
		t.Errorf("rewind: the history keeps %d bytes, more than the cache's %d", kept, stats.DefaultCacheBytes)
	}

	scan := func(r persistence.StatsRange, kind timeframe.Kind) (f *rewind.Facts, err error) {
		err = store.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
			cat, err := tx.Catalog(t.Context(), rewind.MaxBytes)
			if err != nil {
				return err
			}
			scan := rewind.NewPeriodScan(cat, kind)
			if err := tx.EachPlay(t.Context(), r, func(p rewind.Play) error { scan.Add(p); return nil }); err != nil {
				return err
			}
			f, err = scan.Result(t.Context(), h.Artists, nil)
			return err
		})
		return f, err
	}
	everything := persistence.StatsRange{AccountID: account, Start: 0, End: 1 << 40}
	report(t, "rewind: scan of all time", measure(t, func() error { _, err := scan(everything, timeframe.AllTime); return err }), rewindAllTimeCold, enforce)
	all, err := scan(everything, timeframe.AllTime)
	if err != nil {
		t.Fatal(err)
	}
	busiest := all.Buckets[0]
	plays := func(b rewind.Bucket) (n int64) {
		y := rewind.Of(timeframe.Year, b.First)
		for _, d := range all.Days {
			if y.Contains(d.Day) {
				n += d.Plays
			}
		}
		return n
	}
	for _, b := range all.Buckets {
		if plays(b) > plays(busiest) {
			busiest = b
		}
	}
	for _, kind := range []timeframe.Kind{timeframe.Year, timeframe.Month, timeframe.Week} { // the first ones of the busiest year
		p := rewind.Of(kind, busiest.First+7)
		r := persistence.StatsRange{AccountID: account, Start: p.First * timeframe.SecondsPerDay, End: (p.Last + 1) * timeframe.SecondsPerDay}
		report(t, "rewind: scan of "+p.String(), measure(t, func() error { _, err := scan(r, kind); return err }), rewindBudget, enforce)
	}
	runtime.KeepAlive(h)
	benchAnswers(t, store, busiest.First, all.Days[len(all.Days)-1].Day, enforce)
}

// benchAnswers times whole answers of the service, top lists included, with the history warm: cold ones, each of a period or a day
// that wasn't asked for yet, and warm ones. year is a day of the busiest year, last the last day with a listen.
func benchAnswers(t *testing.T, store *sqlite.Store, year, last int64, enforce bool) {
	t.Helper()
	ctx := access.WithRole(t.Context(), access.Admin)
	today := last
	now := func() time.Time { return timeframe.DayTime(today).Add(12 * time.Hour) }
	p := period.NewService(store, period.Options{Now: now})
	st := stats.NewService(store, p, stats.Options{Now: now})
	defer st.Close()
	svc := rewindservice.NewService(store, p, st.Results())
	start := time.Now()
	if err := svc.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("rewind: warming the history and the newest periods takes %s ms", ms(time.Since(start)))
	open := func(p rewind.Period) time.Duration {
		start := time.Now()
		r, err := svc.Period(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		if r.Main.Plays == 0 { // a real export has empty weeks
			return 0
		}
		return took
	}
	of := rewind.Of(timeframe.Year, year)
	for _, kind := range []timeframe.Kind{timeframe.AllTime, timeframe.Year, timeframe.Month, timeframe.Week} {
		var cold []time.Duration
		switch kind {
		case timeframe.AllTime: // its answer is of a day
			for range 10 {
				today++
				cold = append(cold, open(rewind.Of(kind, today)))
			}
		case timeframe.Year: // the busiest: its preview, which is of a day too, and then the whole year
			for today = of.AvailableFrom(); today <= of.Last+1; today++ {
				cold = append(cold, open(of))
			}
			today = max(last, of.Last+1) // so that every period of it is over
		default:
			for q := rewind.Of(kind, year+7); q.Last <= of.Last; q, _ = q.Next() {
				if took := open(q); took > 0 {
					cold = append(cold, took)
				}
			}
		}
		if len(cold) == 0 {
			t.Fatalf("no %s has a listen: it measures nothing", kind)
		}
		budget := rewindBudget
		if kind == timeframe.AllTime {
			budget = rewindAllTimeCold
		}
		report(t, "rewind: a cold answer, "+string(kind), percentiles(cold), budget, enforce)
	}
	for _, q := range []rewind.Period{rewind.Of(timeframe.AllTime, today), of} {
		report(t, "rewind: a warm answer, "+q.String(), measure(t, func() error { open(q); return nil }), rewindWarmBudget, enforce)
	}
}

// liveHeap is what is reachable now.
func liveHeap() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // far below 2^63
}
