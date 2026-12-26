package rewind

import (
	"fmt"
	"unsafe" // Sizeof only

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// MaxBytes is about how much memory a computation may take: the catalog, the history and both scans of a period together. A
// million listens need a fifth of it; an import that was made for it could need any amount (ADR-0033).
const MaxBytes = 64 << 20

// ErrTooLarge ends a computation that would take more than that.
var ErrTooLarge = fmt.Errorf("rewind: too many artists, albums and tracks to compute: %w", errs.ErrUnavailable)

// About how much memory an entry of these maps takes, with what it points to.
const (
	bytesPerShare = 64
	bytesPerTally = 112
	bytesPerRun   = 64
	bytesPerPair  = 40
	// For the best duo: a credit and an artist in its lists, and an artist of a credit, which is in two.
	bytesPerListed = 48
	bytesPerMember = 8
)

// Size is about how much memory the scan takes so far, in bytes.
func (s *HistoryScan) Size() int {
	return s.h.Size() + bytesPerTally*(len(s.artists)+len(s.releases)+len(s.tracks))
}

// Size is about how much memory the scan takes so far, in bytes, with what its result will need.
func (s *PeriodScan) Size() int {
	shares := len(s.artists) + len(s.releases) + len(s.tracks) + len(s.credits) + len(s.perAlbum) +
		len(s.bucketArtists) + len(s.bucketTracks) + len(s.weekTracks)
	return bytesOf(s.f.Days) + bytesOf(s.f.Buckets) + 8*s.inBuckets + bytesPerShare*shares + bytesPerRun*len(s.runs) + bytesPerPair*len(s.onAlbum) +
		bytesPerListed*(len(s.credits)+len(s.artists)) + bytesPerMember*s.members
}

// Size is about how much memory the history's lists take, in bytes: the result cache is bounded by it (ADR-0013).
func (h *History) Size() int {
	return int(unsafe.Sizeof(*h)) + bytesOf(h.Days) + bytesOf(h.Artists) + bytesOf(h.NewDays) + bytesOf(h.Gaps) + bytesOf(h.PlayMarks) + bytesOf(h.MinuteMarks) +
		bytesOf(h.ArtistMarks) + bytesOf(h.ReleaseMarks) + bytesOf(h.TrackMarks)
}

// Size is about how much memory the facts take, in bytes.
func (f *Facts) Size() int {
	n := int(unsafe.Sizeof(*f)) + bytesOf(f.Days) + bytesOf(f.Buckets) + bytesOf(f.DeepDives) + bytesOf(f.NewArtists)
	for _, b := range f.Buckets {
		n += bytesOf(b.Artists)
	}
	return n
}

func bytesOf[T any](s []T) int {
	var one T
	return cap(s) * int(unsafe.Sizeof(one))
}
