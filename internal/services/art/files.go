package art

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
)

// files keeps covers as the archive sent them in one directory (ADR-0022), which may be deleted at any time: it is opened
// again for every use, and every name in it is resolved inside it (os.Root). A file's modification time is when it was
// last served. Names are made from an MBID that mbid.Valid accepts and a size, never from a request.
type files struct {
	dir string
	max int64 // bytes of covers; 0: no limit
	now func() time.Time

	mu   sync.Mutex // held while a file is written or removed, so a temporary one found under it is a leftover
	used int64      // bytes of covers, as last counted plus what was stored since; too high after a deletion by hand

	slotOnce sync.Once
	slot     chan struct{} // held while a stored cover is checked: one at a time
	seenMu   sync.Mutex
	seen     map[string]checked // by name: what was checked since the start

	check        func([]byte) error      // tests: instead of caaclient.CheckJPEG
	afterWrite   func(name string) error // tests: called before a written file gets its name
	beforeRemove func(name string)       // tests: called before a cover is evicted
}

// maxFiles caps the stored covers (ADR-0022).
const maxFiles = 512 << 20

// missingFor is how long a release the archive has no cover for isn't asked about again (ADR-0022).
const missingFor = 30 * 24 * time.Hour

// clockStep is how far in the future a cover's time may be and still count: it was served while the covers were being counted,
// or the clock was corrected.
const clockStep = time.Hour

const (
	tempPrefix    = "tmp-"  // starts the names of files still being written
	missingSuffix = ".none" // an empty file: the archive had no cover for the release when it was last changed
)

func coverName(mbid string, size caaclient.Size) string {
	return mbid + "-" + strconv.Itoa(int(size)) + ".jpg"
}

// checked is what came of checking a stored cover. It counts for exactly this content, so a file that changed is checked again;
// its time says nothing, serving it sets that.
type checked struct {
	sum     [sha256.Size]byte
	verdict verdict
}

// errNotStored means that a cover isn't stored, or not as a picture within the limits.
var errNotStored = errors.New("art: the cover isn't stored")

// get returns a stored cover and notes that it was served. It is checked the first time and trusted from then on, until the
// file changes or is removed. One that isn't a picture within the limits (damaged, or put there by something else) counts
// as not stored and is removed. The error is errNotStored, or ctx's when it ends while another cover is checked.
func (c *files) get(ctx context.Context, mbid string, size caaclient.Size) ([]byte, error) {
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return nil, errNotStored
	}
	defer func() { _ = root.Close() }()
	name := coverName(mbid, size)
	data, _, seen := c.look(root, name)
	if seen == unchecked { // read again when it is its turn: a request that waits holds no cover
		if data, seen, err = c.checkInTurn(ctx, root, name); err != nil {
			return nil, err
		}
	}
	if seen != trusted {
		return nil, errNotStored
	}
	now := c.now()
	_ = root.Chtimes(name, now, now) // it may have been evicted meanwhile; the cover is in memory
	return data, nil
}

// verdict is what is known of a stored cover's content.
type verdict int

const (
	unchecked verdict = iota
	trusted
	refused // or there is no file
)

// look reads a stored cover and says what came of checking this content before.
func (c *files) look(root *os.Root, name string) (data []byte, sum [sha256.Size]byte, v verdict) {
	data, err := read(root, name)
	if err != nil {
		c.forget(name)
		return nil, sum, refused
	}
	sum = sha256.Sum256(data)
	c.seenMu.Lock()
	defer c.seenMu.Unlock()
	if was, found := c.seen[name]; found && was.sum == sum {
		return data, sum, was.verdict
	}
	return data, sum, unchecked
}

// checkInTurn checks a stored cover once no other one is being checked, unless that was done meanwhile. The error is ctx's.
func (c *files) checkInTurn(ctx context.Context, root *os.Root, name string) ([]byte, verdict, error) {
	c.slotOnce.Do(func() { c.slot = make(chan struct{}, 1) })
	select {
	case c.slot <- struct{}{}: // free: ctx doesn't matter
	default:
		select {
		case c.slot <- struct{}{}:
		case <-ctx.Done():
			return nil, unchecked, ctx.Err()
		}
	}
	defer func() { <-c.slot }()
	data, sum, seen := c.look(root, name)
	if seen == unchecked {
		seen = c.inspect(root, name, data, sum)
	}
	return data, seen, nil
}

// inspect checks a stored cover's content, notes the result and removes a file that is no cover. The caller has the slot.
func (c *files) inspect(root *os.Root, name string, data []byte, sum [sha256.Size]byte) verdict {
	v := trusted
	if len(data) > caaclient.MaxBytes || c.checkJPEG(data) != nil {
		v = refused
		c.discard(root, name, sum)
	}
	c.seenMu.Lock()
	defer c.seenMu.Unlock()
	if c.seen == nil {
		c.seen = map[string]checked{}
	}
	c.seen[name] = checked{sum: sum, verdict: v}
	return v
}

// discard removes a file whose content was refused, unless it has another content by now: a cover may have been stored in its
// place.
func (c *files) discard(root *os.Root, name string, sum [sha256.Size]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if data, err := read(root, name); err == nil && sha256.Sum256(data) == sum {
		_ = root.Remove(name)
	}
}

// forget drops the trust in a cover that is gone. That a content was refused stays: some may still hold it.
func (c *files) forget(name string) {
	c.seenMu.Lock()
	defer c.seenMu.Unlock()
	if c.seen[name].verdict == trusted {
		delete(c.seen, name)
	}
}

func (c *files) checkJPEG(data []byte) error {
	if c.check != nil {
		return c.check(data)
	}
	return caaclient.CheckJPEG(data)
}

// read reads a regular file, at most one byte more than a cover may have: then inspect refuses it.
func read(root *os.Root, name string) ([]byte, error) {
	if fi, err := root.Lstat(name); err != nil || !fi.Mode().IsRegular() { // opening a pipe would wait
		return nil, errors.Join(err, fs.ErrInvalid)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, caaclient.MaxBytes+1))
}

// put stores a cover that CheckJPEG accepted. It is written under another name first, so a crash leaves no half cover. The
// error names no file.
func (c *files) put(mbid string, size caaclient.Size, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	root, err := c.open()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	temp, name, replaced := tempPrefix+rand.Text(), coverName(mbid, size), int64(0)
	if fi, err := root.Lstat(name); err == nil && fi.Mode().IsRegular() {
		replaced = fi.Size()
	}
	if err := c.write(root, temp, data); err != nil {
		_ = root.Remove(temp)
		return cacheError("write", err)
	}
	if err := root.Rename(temp, name); err != nil {
		_ = root.Remove(temp)
		return cacheError("rename", err)
	}
	if c.used += int64(len(data)) - replaced; c.max > 0 && c.used > c.max {
		c.sweep(root)
	}
	return nil
}

// cleanUp counts the stored covers and removes what a crash left half written. serve calls it before the first request.
func (c *files) cleanUp() {
	c.mu.Lock()
	defer c.mu.Unlock()
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return // nothing stored yet
	}
	defer func() { _ = root.Close() }()
	c.sweep(root)
}

// sweep counts the covers again and removes leftover temporary files and notes out of date. Over the cap, it removes the
// covers served longest ago, down to 1/16 under it. One from the future by more than clockStep (the clock was set back) counts
// as the oldest: nobody knows when it was served. Covers are served meanwhile: one served since it was listed stays. The
// caller holds mu.
func (c *files) sweep(root *os.Root) {
	type cover struct {
		name          string
		size          int64
		served, order time.Time
	}
	var covers []cover
	c.used = 0
	future := c.now().Add(clockStep)
	entries, _ := fs.ReadDir(root.FS(), ".") // what could be read
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil || e.IsDir() { // gone meanwhile, or not ours
			continue
		}
		switch name := e.Name(); {
		case strings.HasPrefix(name, tempPrefix), strings.HasSuffix(name, missingSuffix) && !c.current(fi):
			_ = root.Remove(name)
		case strings.HasSuffix(name, ".jpg"):
			f := cover{name: name, size: fi.Size(), served: fi.ModTime(), order: fi.ModTime()}
			if f.served.After(future) {
				f.order = time.Time{}
			}
			covers, c.used = append(covers, f), c.used+f.size
		}
	}
	if c.max <= 0 || c.used <= c.max {
		return
	}
	slices.SortFunc(covers, func(a, b cover) int { return a.order.Compare(b.order) })
	for _, f := range covers {
		if c.used <= c.max-c.max/16 {
			return
		}
		if c.beforeRemove != nil {
			c.beforeRemove(f.name)
		}
		if fi, err := root.Lstat(f.name); err == nil && !fi.ModTime().Equal(f.served) {
			continue
		}
		if root.Remove(f.name) == nil {
			c.forget(f.name)
			c.used -= f.size
		}
	}
}

// missing says whether the archive had no cover for the release in the last 30 days.
func (c *files) missing(mbid string) bool {
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	fi, err := root.Lstat(mbid + missingSuffix)
	return err == nil && fi.Mode().IsRegular() && c.current(fi)
}

// current says whether a note of a missing cover still counts: not after 30 days, nor from the future (the clock was set
// back).
func (c *files) current(note fs.FileInfo) bool {
	age := c.now().Sub(note.ModTime())
	return age >= 0 && age < missingFor
}

// setMissing notes that the archive has no cover for the release now. The error names no file.
func (c *files) setMissing(mbid string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	root, err := c.open()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := mbid + missingSuffix
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return cacheError("write", err)
	}
	now := c.now()
	if err := errors.Join(f.Close(), root.Chtimes(name, now, now)); err != nil {
		return cacheError("write", err)
	}
	return nil
}

// open opens the directory for a write and makes it if it isn't there.
func (c *files) open() (*os.Root, error) {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, cacheError("make the directory", err)
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return nil, cacheError("open the directory", err)
	}
	return root, nil
}

func (c *files) write(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	now := c.now()
	if err := root.Chtimes(name, now, now); err != nil {
		return err
	}
	if c.afterWrite != nil {
		return c.afterWrite(name)
	}
	return nil
}

// cacheError keeps the reason (no space, no permission) and drops the path, which has the release in it.
func cacheError(what string, err error) error {
	var no syscall.Errno
	if errors.As(err, &no) {
		return fmt.Errorf("art: cover files: %s: %w", what, no)
	}
	return fmt.Errorf("art: cover files: %s failed", what)
}
