package rewind

import "unsafe" // Sizeof only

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
