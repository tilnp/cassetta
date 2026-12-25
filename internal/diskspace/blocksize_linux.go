package diskspace

import "syscall"

// blockSize is the unit of Bavail: f_frsize, not the transfer size f_bsize. An old kernel leaves it 0.
func blockSize(st *syscall.Statfs_t) uint64 {
	if st.Frsize > 0 {
		return uint64(st.Frsize) //nolint:unconvert,nolintlint // its type depends on the architecture
	}
	return uint64(max(0, st.Bsize)) //nolint:gosec,unconvert,nolintlint // the same
}
