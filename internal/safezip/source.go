package safezip

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
)

// source is the upload as the archive reads it. A read error other than the end of the data is no fault of the
// archive's but of the storage under it (a disk error): source keeps the first one, and an error that would blame
// the archive after it (ErrNotZip, ErrArchive, or the caller's own) is that read error instead, so an import fails as the
// server's (500, internal), never as the file's (400, invalid_archive). archive/zip and compress/flate may drop
// the read error's identity on the way; the kept one doesn't depend on them.
type source struct {
	r    io.ReaderAt
	size int64
	mu   sync.Mutex
	err  error
}

// ReadAt reads from r. An offset outside the upload comes from the archive (a crafted header): it ends there, as at
// the end of the data, before the system's read can fail with an error of its own for it (a negative offset, or one
// whose read would overflow), which would be kept as the disk's.
func (s *source) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= s.size {
		return 0, io.EOF
	}
	n, err := s.r.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) {
		s.mu.Lock()
		if s.err == nil {
			s.err = err
		}
		s.mu.Unlock()
	}
	return n, err
}

// Blame returns err, or the read error behind it if err blames the archive after a read of the upload failed. Errors that
// blame it are ErrArchive, ErrNotZip and the caller's own.
func (a *Archive) Blame(err error, own ...error) error { return a.src.blame(err, own...) }

func (s *source) blame(err error, own ...error) error {
	blames := func(target error) bool { return errors.Is(err, target) }
	if !blames(ErrArchive) && !blames(ErrNotZip) && !slices.ContainsFunc(own, blames) {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		return err
	}
	return fmt.Errorf("safezip: read the upload: %w", s.err)
}
