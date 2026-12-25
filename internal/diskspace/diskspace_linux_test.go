package diskspace

import (
	"math"
	"syscall"
	"testing"
)

// Linux counts the blocks in units of f_frsize; f_bsize is the size it prefers to transfer, which a FUSE or virtiofs mount can make
// much larger.
func TestAvailableCountsFragments(t *testing.T) {
	for name, tt := range map[string]struct {
		st   syscall.Statfs_t
		want int64
	}{
		"both the same":          {syscall.Statfs_t{Bsize: 4096, Frsize: 4096, Bavail: 10}, 40_960},
		"a larger transfer size": {syscall.Statfs_t{Bsize: 1 << 20, Frsize: 4096, Bavail: 10}, 40_960},
		"no fragment size":       {syscall.Statfs_t{Bsize: 4096, Bavail: 10}, 40_960},
		"more than fits":         {syscall.Statfs_t{Bsize: 4096, Frsize: 4096, Bavail: math.MaxUint64}, math.MaxInt64},
	} {
		if got := available(&tt.st); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}
