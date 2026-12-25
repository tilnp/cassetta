//go:build !linux

package diskspace

import "syscall"

// blockSize is the unit of Bavail.
func blockSize(st *syscall.Statfs_t) uint64 { return uint64(st.Bsize) }
