package stats_test

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// manyArtists is a scan's worth of listens: n artists, each heard a few times with its own album and track.
func manyArtists(n int64) (rewind.Catalog, []rewind.Play) {
	cat := rewind.Catalog{Credits: map[int64][]int64{}}
	var plays []rewind.Play
	for i := range 3 * n {
		id := i%n + 1
		cat.Credits[id] = []int64{id}
		plays = append(plays, rewind.Play{At: i * 5000, Track: id, Release: id, Credit: id})
	}
	return cat, plays
}

// The cache is bounded by what its entries say they take (ADR-0013), so Rewind's parts must not say much less than they do, nor
// much more.
func TestCacheSizeOfRewind(t *testing.T) {
	cat, plays := manyArtists(40_000)
	live := func() int64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc) //nolint:gosec // far below 2^63
	}
	for name, build := range map[string]func() stats.Sized{
		"history": func() stats.Sized {
			s := rewind.NewHistoryScan(cat)
			for _, p := range plays {
				s.Add(p)
			}
			return s.Result()
		},
		"facts": func() stats.Sized {
			s := rewind.NewPeriodScan(cat, timeframe.AllTime)
			for _, p := range plays {
				s.Add(p)
			}
			f, err := s.Result(t.Context(), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			return f
		},
	} {
		before := live()
		v := build()
		took, says := live()-before, int64(v.Size())
		if says < 100_000 || says < took*9/10 || says > took*11/10 {
			t.Errorf("%s: says %d bytes, takes %d", name, says, took)
		}
		runtime.KeepAlive(v)
	}
	runtime.KeepAlive(plays)
}

type sized int

func (s sized) Size() int { return int(s) }

// A result of another service is kept until the data changes, under its own key; one that the cache can't hold is read again.
func TestCachedResults(t *testing.T) {
	f := newFixture(t)
	var n atomic.Int64
	get := func(k stats.Key, size int) {
		t.Helper()
		v, err := stats.Cached(t.Context(), f.svc.Results(), k, func(context.Context) (sized, error) { n.Add(1); return sized(size), nil })
		if err != nil || int(v) != size {
			t.Fatalf("%v, %v", v, err)
		}
	}
	reads := func(want int64, what string) {
		t.Helper()
		if got := n.Swap(0); got != want {
			t.Errorf("%s: %d reads, want %d", what, got, want)
		}
	}
	k := stats.Key{Op: "x", Account: 1, Start: 2, End: 3}
	get(k, 100)
	get(k, 100)
	reads(1, "the same twice")
	for _, other := range []stats.Key{{"y", 1, 2, 3}, {"x", 2, 2, 3}, {"x", 1, 1, 3}, {"x", 1, 2, 4}} {
		get(other, 200)
	}
	reads(4, "four others")
	get(k, 100)
	reads(0, "the first again")
	f.add(f.play("2025-01-01 10:00", "Alpha", "Song", "LP"))
	get(k, 100)
	reads(1, "after a write")
	big := stats.Key{Op: "big"}
	get(big, stats.DefaultCacheBytes)
	get(big, stats.DefaultCacheBytes)
	reads(2, "larger than the cache")
	get(k, 100)
	reads(0, "and it pushed nothing out")
}

// A read that failed isn't kept: the next request reads again. (share_test.go: what requests at the same time share.)
func TestCachedResultsKeepNoError(t *testing.T) {
	f := newFixture(t)
	failed := errors.New("failed")
	for i, want := range []error{failed, nil} {
		v, err := stats.Cached(t.Context(), f.svc.Results(), stats.Key{Op: "x"}, func(context.Context) (sized, error) { return 5, want })
		if !errors.Is(err, want) || (v == 5) != (want == nil) {
			t.Errorf("read %d: %v, %v", i, v, err)
		}
	}
}

// Once the server is told to stop, an answer is refused, and after Close no read begins.
func TestAnswerOfResults(t *testing.T) {
	f := newFixture(t)
	stopping, stop := context.WithCancel(t.Context())
	svc := stats.NewService(f.store, nil, stats.Options{Stopping: stopping})
	got, err := stats.Answer(t.Context(), svc.Results(), func(context.Context) (int, error) { return 7, nil })
	if got != 7 || err != nil {
		t.Fatalf("%d, %v", got, err)
	}
	if got, err = stats.Answer(t.Context(), svc.Results(), func(ctx context.Context) (int, error) {
		stop()
		<-ctx.Done()
		return 7, errors.New("SQLite's own")
	}); got != 0 || !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("at a shutdown: %d, %v", got, err)
	}
	svc.Close()
	if _, err := stats.Cached(t.Context(), svc.Results(), stats.Key{Op: "x"}, func(context.Context) (sized, error) {
		t.Error("a read after Close")
		return 0, nil
	}); !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("after Close: %v", err)
	}
}
