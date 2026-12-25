package art

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

// A release the archive has no cover for is remembered for 30 days, across restarts, for both sizes.
func TestAMissingCoverIsRememberedFor30Days(t *testing.T) {
	c, dir := newFiles(t)
	if c.missing(mbidA) {
		t.Fatal("remembered before it was asked for")
	}
	if err := c.setMissing(mbidA); err != nil {
		t.Fatal(err)
	}
	clock := testNow
	restarted := &files{dir: dir, max: maxFiles, now: func() time.Time { return clock }}
	restarted.cleanUp()
	for _, tc := range []struct {
		after time.Duration
		want  bool
	}{
		{0, true},
		{24 * time.Hour, true},
		{30*24*time.Hour - time.Second, true},
		{30 * 24 * time.Hour, false},
		{-time.Hour, false}, // the clock was set back: nobody knows how old it is
	} {
		clock = testNow.Add(tc.after)
		if got := restarted.missing(mbidA); got != tc.want {
			t.Errorf("after %v: missing = %v, want %v", tc.after, got, tc.want)
		}
	}
	if c.missing(mbidB) {
		t.Error("another release is missing too")
	}
}

// Asked again after 30 days and still missing: it counts from then on.
func TestAMissingCoverIsRememberedAgain(t *testing.T) {
	c, _ := newFiles(t)
	if err := c.setMissing(mbidA); err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return testNow.Add(31 * 24 * time.Hour) }
	if err := c.setMissing(mbidA); err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return testNow.Add(60 * 24 * time.Hour) }
	if !c.missing(mbidA) {
		t.Error("29 days after it was asked for again: forgotten")
	}
}

// The notes take no space from the covers and go when they are out of date.
func TestOldNotesAreRemoved(t *testing.T) {
	c, dir := newFiles(t)
	if err := c.setMissing(mbidA); err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return testNow.Add(20 * 24 * time.Hour) }
	if err := c.setMissing(mbidB); err != nil {
		t.Fatal(err)
	}
	c.mustPut(t, mbidB, caaclient.Small, caafake.Picture(mbidB, 250))
	c.now = func() time.Time { return testNow.Add(31 * 24 * time.Hour) }
	c.cleanUp()
	if got, want := names(t, dir), []string{mbidB + "-250.jpg", mbidB + ".none"}; !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

func TestAFailedNoteNamesNoFile(t *testing.T) {
	c, dir := newFiles(t)
	if err := os.MkdirAll(filepath.Join(dir, mbidA+".none"), 0o700); err != nil { // no file can have this name now
		t.Fatal(err)
	}
	if err := c.setMissing(mbidA); err == nil || strings.Contains(err.Error(), mbidA) || strings.Contains(err.Error(), dir) {
		t.Errorf("%v, want an error that names no file", err)
	}
	if c.missing(mbidA) {
		t.Error("a directory counts as a note")
	}
}
