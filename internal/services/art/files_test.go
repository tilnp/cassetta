package art

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

func newFiles(t *testing.T) (*files, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cache", "art")
	return &files{dir: dir, now: func() time.Time { return testNow }}, dir
}

func (c *files) mustPut(t *testing.T, mbid string, size caaclient.Size, data []byte) {
	t.Helper()
	if err := c.put(mbid, size, data); err != nil {
		t.Fatal(err)
	}
}

// has is get without a limit to the wait.
func (c *files) has(mbid string, size caaclient.Size) ([]byte, bool) {
	data, err := c.get(context.Background(), mbid, size)
	return data, err == nil
}

// names lists the directory.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestFilesRoundTrip(t *testing.T) {
	c, dir := newFiles(t)
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Fatal("a cover from a cache that doesn't exist")
	}
	small, large := caafake.Picture(mbidA, 250), caafake.Picture(mbidA, 500)
	c.mustPut(t, mbidA, caaclient.Small, small)
	if _, ok := c.has(mbidA, caaclient.Large); ok {
		t.Error("the small cover was found as the large one")
	}
	c.mustPut(t, mbidA, caaclient.Large, large)
	for size, want := range map[caaclient.Size][]byte{caaclient.Small: small, caaclient.Large: large} {
		if got, ok := c.has(mbidA, size); !ok || !bytes.Equal(got, want) {
			t.Errorf("size %d: %d bytes, %v; want the %d stored", size, len(got), ok, len(want))
		}
	}
	if _, ok := c.has(mbidB, caaclient.Small); ok {
		t.Error("another release's cover was found")
	}
	other := caafake.Picture(mbidB, 250)
	c.mustPut(t, mbidA, caaclient.Small, other) // replaces it
	if got, _ := c.has(mbidA, caaclient.Small); !bytes.Equal(got, other) {
		t.Error("a second put didn't replace the cover")
	}
	if got := names(t, dir); !slices.Equal(got, []string{mbidA + "-250.jpg", mbidA + "-500.jpg"}) {
		t.Errorf("files %q", got)
	}
}

// Only the owner may read what the archive sent.
func TestFilesAreTheOwnersOnly(t *testing.T) {
	c, dir := newFiles(t)
	c.mustPut(t, mbidA, caaclient.Small, caafake.Picture(mbidA, 250))
	for path, want := range map[string]fs.FileMode{dir: 0o700 | fs.ModeDir, filepath.Join(dir, mbidA+"-250.jpg"): 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode() != want {
			t.Errorf("%s: %v, %v; want %v", filepath.Base(path), fi.Mode(), err, want)
		}
	}
}

// Serving a cover sets its file's time: the cache never relies on the access time, which many systems leave stale.
func TestServingSetsTheFilesTime(t *testing.T) {
	c, dir := newFiles(t)
	c.mustPut(t, mbidA, caaclient.Small, caafake.Picture(mbidA, 250))
	path := filepath.Join(dir, mbidA+"-250.jpg")
	mtime := func() time.Time {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.ModTime()
	}
	if got := mtime(); !got.Equal(testNow) {
		t.Errorf("stored at %v, want the cache's clock, %v", got, testNow)
	}
	old := testNow.Add(-72 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return testNow.Add(time.Hour) }
	if _, ok := c.has(mbidA, caaclient.Small); !ok {
		t.Fatal("the cover is gone")
	}
	if got, want := mtime(), testNow.Add(time.Hour); !got.Equal(want) {
		t.Errorf("served at %v, the file says %v", want, got)
	}
}

// A file that isn't a picture within the limits counts as not cached and is removed: whatever wrote it, it is never sent.
func TestDamagedFilesAreNotCovers(t *testing.T) {
	picture := caafake.Picture(mbidA, 250)
	for name, content := range map[string][]byte{
		"empty":     {},
		"cut off":   picture[:len(picture)/2],
		"HTML":      []byte("<!doctype html><script>alert(1)</script>"),
		"SVG":       []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"too large": append(slices.Clone(picture), make([]byte, caaclient.MaxBytes)...),
	} {
		t.Run(name, func(t *testing.T) {
			c, dir := newFiles(t)
			c.mustPut(t, mbidA, caaclient.Small, picture)
			path := filepath.Join(dir, mbidA+"-250.jpg")
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if got, ok := c.has(mbidA, caaclient.Small); ok {
				t.Fatalf("served %d bytes", len(got))
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the damaged file is still there: %v", err)
			}
		})
	}
}

// Something else with a cover's name is no cover: a directory, a link out of the cache.
func TestOnlyRegularFilesAreCovers(t *testing.T) {
	c, dir := newFiles(t)
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, caafake.Picture(mbidB, 250), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, mbidA+"-250.jpg"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, mbidB+"-250.jpg")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{mbidA, mbidB} {
		if _, ok := c.has(id, caaclient.Small); ok {
			t.Errorf("%s was served", id)
		}
	}
	c.mustPut(t, mbidB, caaclient.Small, caafake.Picture(mbidB, 250)) // replaces the link, not what it points at
	if _, ok := c.has(mbidB, caaclient.Small); !ok {
		t.Error("the cover stored over the link is gone")
	}
}

// The directory may be deleted at any time, also while the server runs.
func TestTheDirectoryMayBeDeleted(t *testing.T) {
	c, dir := newFiles(t)
	c.mustPut(t, mbidA, caaclient.Small, caafake.Picture(mbidA, 250))
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Error("a deleted cover was served")
	}
	c.mustPut(t, mbidA, caaclient.Small, caafake.Picture(mbidA, 250))
	if _, ok := c.has(mbidA, caaclient.Small); !ok {
		t.Error("a cover stored after the directory was deleted is gone")
	}
}

// A write that fails leaves nothing under the cover's name, and no path in the error (ADR-0020).
func TestAFailedWriteLeavesNoHalfFile(t *testing.T) {
	c, dir := newFiles(t)
	picture := caafake.Picture(mbidA, 250)
	c.afterWrite = func(name string) error { // as a crash between the write and the rename
		if got := names(t, dir); len(got) != 1 || got[0] != name || strings.HasSuffix(name, ".jpg") {
			t.Errorf("while writing: files %q, writing %q; want one with another name than a cover's", got, name)
		}
		return fs.ErrInvalid
	}
	err := c.put(mbidA, caaclient.Small, picture)
	if err == nil || strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), mbidA) {
		t.Errorf("error %v, want one that names no file", err)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("files left: %q", got)
	}
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Error("a cover that wasn't stored was served")
	}
}

// A directory that can't be made is an error of the write only.
func TestFilesWithoutADirectory(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := &files{dir: filepath.Join(blocked, "art"), now: time.Now}
	if err := c.put(mbidA, caaclient.Small, caafake.Picture(mbidA, 250)); err == nil || strings.Contains(err.Error(), blocked) {
		t.Errorf("put: %v, want an error that names no path", err)
	}
	if _, ok := c.has(mbidA, caaclient.Small); ok {
		t.Error("a cover without a directory")
	}
}
