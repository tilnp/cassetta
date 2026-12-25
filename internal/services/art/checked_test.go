package art

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// checks counts the checks of stored covers.
type checks struct {
	n atomic.Int64

	mu            sync.Mutex
	running, most int
}

func (k *checks) of(c *files) {
	c.check = func(data []byte) error {
		k.n.Add(1)
		k.add(1)
		defer k.add(-1)
		time.Sleep(2 * time.Millisecond) // time to overlap
		return caaclient.CheckJPEG(data)
	}
}

func (k *checks) add(d int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.running += d
	k.most = max(k.most, k.running)
}

// A stored cover is checked the first time it is served after a start, then trusted until the file changes or is removed. How often
// it is served doesn't matter, nor that serving sets the file's time.
func TestAStoredCoverIsCheckedOnce(t *testing.T) {
	c, dir := newFiles(t)
	clock := testNow
	c.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	var k checks
	k.of(c)
	picture, other := caafake.Picture(mbidA, 250), caafake.Picture(mbidB, 250)
	path := filepath.Join(dir, coverName(mbidA, caaclient.Small))
	serve := func(c *files, step string, want []byte, checked int64) {
		t.Helper()
		before := k.n.Load()
		for range 3 {
			if got, ok := c.has(mbidA, caaclient.Small); ok != (want != nil) || !bytes.Equal(got, want) {
				t.Fatalf("%s: %d bytes, %v; want %d", step, len(got), ok, len(want))
			}
		}
		if got := k.n.Load() - before; got != checked {
			t.Errorf("%s: %d checks, want %d", step, got, checked)
		}
	}
	c.mustPut(t, mbidA, caaclient.Small, picture)
	serve(c, "stored", picture, 1)

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(picture) // the same size and time, another content after the picture's end
	changed = append(changed[:len(changed)-1], changed[len(changed)-1]^1)
	if err := errors.Join(os.WriteFile(path, changed, 0o600), os.Chtimes(path, fi.ModTime(), fi.ModTime())); err != nil {
		t.Fatal(err)
	}
	before := k.n.Load()
	c.has(mbidA, caaclient.Small)
	if k.n.Load() == before {
		t.Error("a changed file of the same size and time wasn't checked")
	}

	c.mustPut(t, mbidA, caaclient.Small, other)
	serve(c, "replaced", other, 1)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	serve(c, "removed", nil, 0)
	c.mustPut(t, mbidA, caaclient.Small, other)
	serve(c, "stored again", other, 1)

	again := &files{dir: dir, now: c.now} // the next start
	k.of(again)
	serve(again, "after a restart", other, 1)
}

// However many covers are asked for at once, one is checked at a time, and each once.
func TestOneCheckAtATime(t *testing.T) {
	c, _ := newFiles(t)
	var k checks
	k.of(c)
	for i := range 4 {
		c.mustPut(t, mbidN(i), caaclient.Small, caafake.Picture(mbidN(i), 250))
	}
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			if _, ok := c.has(mbidN(i%4), caaclient.Small); !ok {
				t.Errorf("cover %d wasn't served", i%4)
			}
		})
	}
	wg.Wait()
	if k.n.Load() != 4 || k.most != 1 {
		t.Errorf("%d checks, %d at the same time; want 4, one at a time", k.n.Load(), k.most)
	}
}

// A damaged file that many ask for is checked once too, and what is stored in its place meanwhile stays.
func TestADamagedFileIsCheckedOnce(t *testing.T) {
	c, dir := newFiles(t)
	picture := caafake.Picture(mbidA, 250)
	c.mustPut(t, mbidA, caaclient.Small, picture)
	if err := os.WriteFile(filepath.Join(dir, coverName(mbidA, caaclient.Small)), picture[:len(picture)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	var n atomic.Int64
	waiting := make(chan struct{})
	c.check = func(data []byte) error {
		if n.Add(1) == 1 {
			<-waiting
		}
		return caaclient.CheckJPEG(data)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { // those that come once the file is gone find nothing
			if _, ok := c.has(mbidA, caaclient.Small); ok {
				t.Error("a damaged file was served")
			}
		})
	}
	time.Sleep(20 * time.Millisecond) // let them read the damaged file
	close(waiting)
	wg.Wait()
	if got := n.Load(); got != 1 {
		t.Errorf("%d checks, want 1", got)
	}
	c.mustPut(t, mbidA, caaclient.Small, picture)
	if got, ok := c.has(mbidA, caaclient.Small); !ok || !bytes.Equal(got, picture) {
		t.Error("the cover stored in its place wasn't served")
	}
}

// A cover that was checked is served while another one's check still runs.
func TestATrustedCoverDoesntWait(t *testing.T) {
	c, _ := newFiles(t)
	for _, id := range []string{mbidA, mbidB} {
		c.mustPut(t, id, caaclient.Small, caafake.Picture(id, 250))
	}
	if _, ok := c.has(mbidA, caaclient.Small); !ok {
		t.Fatal("the first cover wasn't served")
	}
	started, end := make(chan struct{}), make(chan struct{})
	start := sync.OnceFunc(func() { close(started) })
	c.check = func([]byte) error { start(); <-end; return nil }
	var wg sync.WaitGroup
	wg.Go(func() { c.has(mbidB, caaclient.Small) })
	<-started
	served := make(chan bool, 1)
	go func() { _, ok := c.has(mbidA, caaclient.Small); served <- ok }()
	select {
	case ok := <-served:
		if !ok {
			t.Error("the trusted cover wasn't served")
		}
	case <-time.After(5 * time.Second):
		t.Error("the trusted cover waited for the other one's check")
	}
	close(end)
	wg.Wait()
}

// Only what was refused is removed: a cover stored under the same name while the check ran stays.
func TestOnlyTheRefusedFileIsRemoved(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := newFiles(t)
	c.mustPut(t, mbidA, caaclient.Small, picture)
	if err := os.WriteFile(filepath.Join(dir, coverName(mbidA, caaclient.Small)), picture[:len(picture)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	c.check = func(data []byte) error {
		if len(data) != len(picture) { // the first check: the cover is replaced meanwhile
			c.mustPut(t, mbidA, caaclient.Small, picture)
		}
		return caaclient.CheckJPEG(data)
	}
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Error("the refused file was served")
	}
	if got, ok := c.has(mbidA, caaclient.Small); !ok || !bytes.Equal(got, picture) {
		t.Error("the cover stored meanwhile is gone")
	}
}

// A file that is too large is refused for its size, before it is decoded (ADR-0020).
func TestATooLargeFileIsNotDecoded(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := newFiles(t)
	c.mustPut(t, mbidA, caaclient.Small, picture)
	path := filepath.Join(dir, coverName(mbidA, caaclient.Small))
	if err := os.WriteFile(path, append(bytes.Clone(picture), make([]byte, caaclient.MaxBytes)...), 0o600); err != nil {
		t.Fatal(err)
	}
	c.check = func([]byte) error { t.Error("it was decoded"); return nil }
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Error("it was served")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("it is still there: %v", err)
	}
}

// A request that waits for another cover's check goes when its client does, and is a 503 at a shutdown.
func TestTheWaitForACheckEnds(t *testing.T) {
	for name, tc := range map[string]struct {
		end  func(f *coverFixture, leave context.CancelFunc)
		want error
	}{
		"the client left": {func(_ *coverFixture, leave context.CancelFunc) { leave() }, context.Canceled},
		"a shutdown":      {func(f *coverFixture, _ context.CancelFunc) { f.svc.Close() }, errs.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCoverFixture(t)
			c := f.svc.files
			for _, id := range []string{mbidA, mbidB} {
				c.mustPut(t, id, caaclient.Small, stubPicture)
			}
			started, end := make(chan struct{}), make(chan struct{})
			start := sync.OnceFunc(func() { close(started) })
			c.check = func(data []byte) error { start(); <-end; return caaclient.CheckJPEG(data) }
			var wg sync.WaitGroup
			defer wg.Wait()
			defer close(end)
			wg.Go(func() { c.has(mbidB, caaclient.Small) })
			<-started
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			got := make(chan error, 1)
			a := f.address(persistence.KindRelease, mbidA)
			wg.Go(func() { _, err := f.cover(ctx, persistence.KindRelease, a); got <- err })
			select {
			case err := <-got:
				t.Fatalf("answered while the check ran: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			tc.end(f, leave)
			select {
			case err := <-got:
				if !errors.Is(err, tc.want) {
					t.Errorf("%v, want %v", err, tc.want)
				}
			case <-time.After(3 * time.Second):
				t.Error("still waiting")
			}
		})
	}
}

// It waits as long as for a fetch, then there is no cover now. A fetch that waits ends with the fetcher.
func TestTheWaitForACheckIsLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, _ := testFetcher(t, a)
		s := &Service{files: f.files, fetcher: f}
		for _, id := range []string{mbidA, mbidB} {
			f.files.mustPut(t, id, caaclient.Small, stubPicture)
		}
		end := make(chan struct{})
		f.files.check = func(data []byte) error { <-end; return caaclient.CheckJPEG(data) }
		var wg sync.WaitGroup
		wg.Go(func() { f.files.has(mbidB, caaclient.Small) })
		synctest.Wait()
		start := time.Now()
		if _, err := s.stored(t.Context(), mbidA, caaclient.Small); !errors.Is(err, errNoneNow) || time.Since(start) != waitLimit {
			t.Errorf("%v after %v, want errNoneNow after %v", err, time.Since(start), waitLimit)
		}
		wg.Go(func() {
			if _, err := f.get(t.Context(), mbidA, caaclient.Small); !errors.Is(err, errs.ErrUnavailable) {
				t.Errorf("a fetch at a shutdown: %v, want ErrUnavailable", err)
			}
		})
		synctest.Wait()
		f.close() // returns although the check still runs
		close(end)
		wg.Wait()
		if a.requests() != 0 {
			t.Errorf("%d requests for a stored cover", a.requests())
		}
		if _, err := s.stored(t.Context(), mbidA, caaclient.Small); err != nil {
			t.Errorf("after the shutdown began, with no other check: %v", err)
		}
	})
}
