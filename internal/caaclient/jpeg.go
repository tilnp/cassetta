package caaclient

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
)

// Limits of a cover's picture (ADR-0020).
const (
	MaxSide  = 1024 // pixels per side; the archive's thumbnails have at most 500
	maxScans = 100  // a progressive JPEG has about 10
)

// ErrNotJPEG means bytes aren't a complete JPEG within the limits.
var ErrNotJPEG = errors.New("caaclient: not a JPEG within the limits")

// CheckJPEG checks that b is a complete JPEG of at most MaxSide × MaxSide. The size and the number of scans are checked
// before the picture is decoded, so its memory and time are bounded whatever b claims. Bytes after the picture's end are
// allowed. The error never quotes b.
func CheckJPEG(b []byte) error {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("no JPEG header: %w", ErrNotJPEG)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return fmt.Errorf("%d × %d pixels: %w", cfg.Width, cfg.Height, ErrNotJPEG)
	}
	// Every scan starts with this marker. A picture's data never contains it (a 0xff there is followed by a zero), its
	// metadata can, so this counts too many rather than too few.
	if bytes.Count(b, []byte{0xff, 0xda}) > maxScans {
		return fmt.Errorf("too many scans: %w", ErrNotJPEG)
	}
	if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
		return fmt.Errorf("the picture is broken: %w", ErrNotJPEG)
	}
	return nil
}
