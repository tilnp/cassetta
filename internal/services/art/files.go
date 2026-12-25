package art

import (
	"crypto/rand"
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

	afterWrite func(name string) error // tests: called before a written file gets its name
}

// maxFiles caps the stored covers (ADR-0022).
const maxFiles = 512 << 20

// tempPrefix starts the names of files still being written.
const tempPrefix = "tmp-"

func coverName(mbid string, size caaclient.Size) string {
	return mbid + "-" + strconv.Itoa(int(size)) + ".jpg"
}

// get returns a stored cover and notes that it was served. A file that isn't a picture within the limits (damaged, or put
// there by something else) counts as not stored and is removed.
func (c *files) get(mbid string, size caaclient.Size) ([]byte, bool) {
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()
	name := coverName(mbid, size)
	data, err := read(root, name)
	if err != nil {
		return nil, false
	}
	if caaclient.CheckJPEG(data) != nil {
		_ = root.Remove(name)
		return nil, false
	}
	now := c.now()
	_ = root.Chtimes(name, now, now) // it may have been evicted meanwhile; the cover is in memory
	return data, true
}

// read reads a regular file, at most one byte more than a cover may have: then CheckJPEG or the caller refuses it.
func read(root *os.Root, name string) ([]byte, error) {
	if fi, err := root.Lstat(name); err != nil || !fi.Mode().IsRegular() { // opening a pipe would wait
		return nil, errors.Join(err, fs.ErrInvalid)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, caaclient.MaxBytes+1))
	if err == nil && len(data) > caaclient.MaxBytes {
		_ = root.Remove(name)
		return nil, fs.ErrInvalid
	}
	return data, err
}

// put stores a cover that CheckJPEG accepted. It is written under another name first, so a crash leaves no half cover. The
// error names no file.
func (c *files) put(mbid string, size caaclient.Size, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return cacheError("make the directory", err)
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return cacheError("open the directory", err)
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

// sweep counts the covers again and, over the cap, removes the ones served longest ago, down to 1/16 under it. One from the
// future (the clock was set back) counts as the oldest: nobody knows when it was served. The caller holds mu.
func (c *files) sweep(root *os.Root) {
	type cover struct {
		name   string
		size   int64
		served time.Time
	}
	var covers []cover
	c.used = 0
	now := c.now()
	_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case path == ".":
			return err
		case d.IsDir():
			return fs.SkipDir // not ours
		case strings.HasPrefix(path, tempPrefix):
			_ = root.Remove(path)
			return nil
		case !strings.HasSuffix(path, ".jpg"):
			return nil
		}
		if fi, err := d.Info(); err == nil {
			f := cover{name: path, size: fi.Size(), served: fi.ModTime()}
			if f.served.After(now) {
				f.served = time.Time{}
			}
			covers, c.used = append(covers, f), c.used+f.size
		}
		return nil
	})
	if c.max <= 0 || c.used <= c.max {
		return
	}
	slices.SortFunc(covers, func(a, b cover) int { return a.served.Compare(b.served) })
	for _, f := range covers {
		if c.used <= c.max-c.max/16 {
			return
		}
		if root.Remove(f.name) == nil {
			c.used -= f.size
		}
	}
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
