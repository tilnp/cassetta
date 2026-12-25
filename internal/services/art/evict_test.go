package art

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

func mbidN(n int) string { return fmt.Sprintf("cccccccc-0000-4000-8000-%012d", n) }

// capped is a cache for exactly n covers like picture, whose clock moves a minute with every use.
func capped(t *testing.T, n int, picture []byte) (*files, string) {
	c, dir := newFiles(t)
	c.max = int64(n * len(picture))
	clock := testNow
	c.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	return c, dir
}

// stored lists which of the first n covers are stored, without serving them.
func stored(t *testing.T, dir string, n int) []int {
	t.Helper()
	var out []int
	for i := range n {
		if _, err := os.Stat(filepath.Join(dir, coverName(mbidN(i), caaclient.Small))); err == nil {
			out = append(out, i)
		}
	}
	return out
}

// Over the cap, the covers served longest ago go first, down to 1/16 under it, so that not every new cover reads the
// directory.
func TestTheLeastRecentlyServedGoesFirst(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	if got := stored(t, dir, 17); len(got) != 16 {
		t.Fatalf("at the cap: %d covers, want all 16", len(got))
	}
	c.get(mbidN(0), caaclient.Small) // served again: no longer the oldest
	c.mustPut(t, mbidN(16), caaclient.Small, picture)
	if got, want := stored(t, dir, 17), []int{0, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}; !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v: 1 and 2 were served longest ago", got, want)
	}
	c.mustPut(t, mbidN(1), caaclient.Small, picture) // fits again
	if got := stored(t, dir, 17); len(got) != 16 {
		t.Errorf("%d covers, want 16", len(got))
	}
}

// A cover stored again counts once.
func TestAReplacedCoverCountsOnce(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 2, picture)
	c.mustPut(t, mbidN(0), caaclient.Small, picture)
	for range 5 {
		c.mustPut(t, mbidN(1), caaclient.Small, picture)
	}
	if got := stored(t, dir, 2); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("stored %v, want both", got)
	}
}

// At startup the size is counted again, what a crash left half written goes, and other files stay.
func TestCleanUpAtStartup(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	for _, name := range []string{"tmp-LEFTOVER", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), picture, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	again := &files{dir: dir, max: c.max, now: c.now} // the next start
	again.cleanUp()
	got := names(t, dir)
	if slices.Contains(got, "tmp-LEFTOVER") || !slices.Contains(got, "notes.txt") || len(got) != 17 {
		t.Errorf("files %q, want the 16 covers and notes.txt", got)
	}
	again.mustPut(t, mbidN(16), caaclient.Small, picture)
	if got := stored(t, dir, 17); len(got) != 15 || got[0] != 2 {
		t.Errorf("stored %v, want 15 from 2 on: the covers of the last run count", got)
	}
	smaller := &files{dir: dir, max: int64(4 * len(picture)), now: c.now} // a later version with a lower cap
	smaller.cleanUp()
	if got := stored(t, dir, 17); len(got) != 3 {
		t.Errorf("stored %v, want 3", got)
	}
}

func TestCleanUpWithoutADirectory(t *testing.T) {
	c, dir := newFiles(t)
	c.cleanUp()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the directory: %v; nothing was stored yet", err)
	}
}

// After the clock was set back, files from the future don't push out every new cover.
func TestAFileFromTheFutureGoesFirst(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	clock := testNow.Add(-24 * time.Hour)
	c.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	c.mustPut(t, mbidN(16), caaclient.Small, picture)
	if got := stored(t, dir, 17); len(got) != 15 || !slices.Contains(got, 16) {
		t.Errorf("stored %v, want 15 with the new one, 16", got)
	}
}

// A cover served while the sweep runs is the newest, not one from the future.
func TestACoverServedDuringASweepStays(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	later := c.now()
	c.now = func() time.Time { // the sweep looks at the clock once; the oldest is served right then
		served := later.Add(time.Second)
		if err := os.Chtimes(filepath.Join(dir, coverName(mbidN(0), caaclient.Small)), served, served); err != nil {
			t.Error(err)
		}
		return later
	}
	c.max = int64(8 * len(picture))
	c.cleanUp()
	if got, want := stored(t, dir, 16), []int{0, 10, 11, 12, 13, 14, 15}; !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
}

// One served after it was listed stays too.
func TestACoverServedBeforeItsTurnToGoStays(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	c.beforeRemove = func(name string) {
		if name == coverName(mbidN(1), caaclient.Small) {
			c.get(mbidN(1), caaclient.Small)
		}
	}
	c.max = int64(8 * len(picture))
	c.cleanUp()
	if got, want := stored(t, dir, 16), []int{1, 10, 11, 12, 13, 14, 15}; !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
}

// A clock corrected by a little doesn't make the covers served last the first to go.
func TestAClockSetBackALittle(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	c, dir := capped(t, 16, picture)
	for i := range 16 {
		c.mustPut(t, mbidN(i), caaclient.Small, picture)
	}
	back := c.now().Add(-5 * time.Minute) // the last four are from the future now
	c.now = func() time.Time { return back }
	c.mustPut(t, mbidN(16), caaclient.Small, picture)
	if got, want := stored(t, dir, 17), []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}; !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
}

// The service keeps at most 512 MiB (ADR-0022).
func TestTheServicesCap(t *testing.T) {
	if got := newFixture(t).svc.files.max; got != 512<<20 {
		t.Errorf("a cap of %d bytes, want 512 MiB", got)
	}
}
