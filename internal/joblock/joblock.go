// Package joblock is the global job lock (ADR-0017): import, sync, timezone rebuild, Apply, restore and `cassetta
// rebuild` are mutually exclusive across the server and the CLI. It is an exclusive, non-blocking flock on one file
// in the data directory, which the kernel releases when its process dies, so a crash never leaves a stale lock.
//
// A flock belongs to an open file description, so two goroutines of one process that each call TryAcquire exclude
// each other too. Linux and the BSDs (the image is Linux) have flock.
package joblock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// File is the lock file's name in the data directory.
const File = "cassetta.lock"

// Lock is the job lock of one data directory.
type Lock struct{ path string }

// New returns the job lock of dataDir.
func New(dataDir string) *Lock { return &Lock{path: filepath.Join(dataDir, File)} }

// TryAcquire takes the lock without waiting. It returns errs.ErrBusy when another job holds it. The returned
// function releases it; calling it again does nothing.
func (l *Lock) TryAcquire() (release func() error, err error) {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("joblock: open: %w", err)
	}
	if err := flock(f, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errs.ErrBusy
		}
		return nil, fmt.Errorf("joblock: lock: %w", err)
	}
	var once sync.Once
	return func() error {
		var err error
		once.Do(func() { err = f.Close() }) // closing the last descriptor releases the flock
		return err
	}, nil
}

// flock runs flock(2) on f without switching it to blocking mode (as f.Fd() would).
func flock(f *os.File, how int) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var lockErr error
	if err := raw.Control(func(fd uintptr) {
		for {
			lockErr = syscall.Flock(int(fd), how)
			if !errors.Is(lockErr, syscall.EINTR) {
				return
			}
		}
	}); err != nil {
		return err
	}
	return lockErr
}
