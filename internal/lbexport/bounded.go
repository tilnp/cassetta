package lbexport

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
)

// ErrTooLarge means more uncompressed bytes than a limit allows, counted while reading (ADR-0018).
var ErrTooLarge = errors.New("lbexport: over an uncompressed size limit")

// pass is one read through the archive: the total limit counts every byte read in it.
type pass struct {
	limits Limits
	total  int64 // uncompressed bytes read so far
}

func (a *Archive) newPass() *pass { return &pass{limits: a.limits} }

// open opens an entry for reading: its uncompressed bytes count against the entry's limit and the pass's total.
func (p *pass) open(f *zip.File) (io.ReadCloser, error) {
	return p.openLimited(f, p.limits.MaxEntryBytes)
}

// openLimited is open with another per-entry limit.
func (p *pass) openLimited(f *zip.File, entryMax int64) (io.ReadCloser, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: an entry can't be opened", ErrArchive) // a bad local header, an unknown method
	}
	return &bounded{rc: rc, p: p, left: entryMax}, nil
}

// bounded counts the uncompressed bytes of one entry as they are read, whatever its headers claim, and fails with
// ErrTooLarge past the entry's or the pass's limit. It reads at most one byte past a limit.
type bounded struct {
	rc   io.ReadCloser
	p    *pass
	left int64 // bytes the entry may still yield
}

func (b *bounded) Read(buf []byte) (int, error) {
	allowed := min(b.left, b.p.limits.MaxTotalBytes-b.p.total)
	if int64(len(buf)) > allowed+1 {
		buf = buf[:allowed+1] // one byte more than allowed tells "over the limit" from "exactly at it"
	}
	n, err := b.rc.Read(buf)
	b.left -= int64(n)
	b.p.total += int64(n)
	if b.left < 0 || b.p.total > b.p.limits.MaxTotalBytes {
		return 0, ErrTooLarge
	}
	switch {
	case err == nil, errors.Is(err, io.EOF):
		return n, err
	default: // a checksum, a size that differs from the header's, corrupt or truncated data: never quoted
		return n, fmt.Errorf("%w: an entry's data is corrupt or truncated", ErrArchive)
	}
}

func (b *bounded) Close() error { return b.rc.Close() }
