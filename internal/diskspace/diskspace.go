// Package diskspace tells how much room the disk has.
package diskspace

import (
	"io/fs"
	"math"
	"syscall"
)

// Free is how many bytes this process can still write to the file system of dir. It leaves out what the file system keeps for
// root.
func Free(dir string) (int64, error) {
	var st syscall.Statfs_t
	for {
		err := syscall.Statfs(dir, &st)
		if err == syscall.EINTR { //nolint:errorlint // a system call's own error
			continue
		}
		if err != nil {
			return 0, &fs.PathError{Op: "statfs", Path: dir, Err: err}
		}
		break
	}
	return available(&st), nil
}

// available is the room st tells of.
func available(st *syscall.Statfs_t) int64 {
	size := blockSize(st)
	if size == 0 || st.Bavail > math.MaxInt64/size {
		return math.MaxInt64
	}
	return int64(st.Bavail * size) //nolint:gosec // checked above
}
