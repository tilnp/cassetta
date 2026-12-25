package art

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
)

// files keeps covers as the archive sent them in one directory (ADR-0022), which may be deleted at any time: it is opened
// again for every use, and every name in it is resolved inside it (os.Root). A file's modification time is when it was
// last served. Names are made from an MBID that mbid.Valid accepts and a size, never from a request.
type files struct {
	dir string
	now func() time.Time

	afterWrite func(name string) error // tests: called before a written file gets its name
}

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
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return cacheError("make the directory", err)
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return cacheError("open the directory", err)
	}
	defer func() { _ = root.Close() }()
	temp := tempPrefix + rand.Text()
	if err := c.write(root, temp, data); err != nil {
		_ = root.Remove(temp)
		return cacheError("write", err)
	}
	if err := root.Rename(temp, coverName(mbid, size)); err != nil {
		_ = root.Remove(temp)
		return cacheError("rename", err)
	}
	return nil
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
