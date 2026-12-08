package lbexport

import (
	"archive/zip"
	"cmp"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"
)

// The entries read (ADR-0018); every other entry is ignored, never opened. The month files are found by walking
// listens/, not by assuming a name pattern (ADR-0006).
const (
	userEntry     = "user.json"
	listensPrefix = "listens/"
	listensSuffix = ".jsonl"
)

// selectEntries validates every entry's name and picks the entries that are read: user.json and the listen files,
// in archive order. A name no ListenBrainz export has (see validName) or a name given twice refuses the archive, as
// does an entry that is read but encrypted or compressed with a method other than store or deflate.
func (a *Archive) selectEntries() error {
	seen := make(map[string]bool, len(a.zr.File))
	for _, f := range a.zr.File {
		if !validName(f.Name) {
			return fmt.Errorf("%w: an unsafe entry name", ErrArchive)
		}
		if seen[f.Name] {
			return fmt.Errorf("%w: an entry name given twice", ErrArchive)
		}
		seen[f.Name] = true
		isUser := f.Name == userEntry
		isListens := strings.HasPrefix(f.Name, listensPrefix) && strings.HasSuffix(f.Name, listensSuffix)
		if !isUser && !isListens {
			continue
		}
		if f.Flags&0x1 != 0 {
			return fmt.Errorf("%w: an encrypted entry", ErrArchive)
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return fmt.Errorf("%w: an entry compressed with an unsupported method", ErrArchive)
		}
		if isUser {
			a.user = f
		} else {
			a.listens = append(a.listens, f)
		}
	}
	return nil
}

// validName reports whether name is a relative slash-separated path without empty, "." or ".." elements (a
// directory's name ends in one "/"), in UTF-8, without a backslash, a colon (no drive letters) or a control
// character. Names are never used as paths, nothing is extracted, but no export has any other name.
func validName(name string) bool {
	path := strings.TrimSuffix(name, "/")
	if path == "" || path == "." || !utf8.ValidString(name) || !fs.ValidPath(path) {
		return false
	}
	for _, r := range name {
		if r == '\\' || r == ':' || r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// checkData refuses entries read whose data overlap or run past the start of the central directory: an export's
// entries follow one another, and entries that share their data (an overlapping-entry bomb) would have it inflated
// again for each. It reads each such entry's local header once, for where its data starts.
func (a *Archive) checkData(directoryOffset uint64) error {
	type span struct{ start, end uint64 }
	spans := make([]span, 0, len(a.listens)+1)
	add := func(f *zip.File) error {
		start, err := f.DataOffset()
		if err != nil || start < 0 {
			return fmt.Errorf("%w: an entry's local header can't be read", ErrArchive)
		}
		size := f.CompressedSize64
		if size > directoryOffset || uint64(start) > directoryOffset-size {
			return fmt.Errorf("%w: an entry's data runs into the central directory", ErrArchive)
		}
		spans = append(spans, span{uint64(start), uint64(start) + size})
		return nil
	}
	if a.user != nil {
		if err := add(a.user); err != nil {
			return err
		}
	}
	for _, f := range a.listens {
		if err := add(f); err != nil {
			return err
		}
	}
	slices.SortFunc(spans, func(x, y span) int { return cmp.Compare(x.start, y.start) })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return fmt.Errorf("%w: entries that share their data", ErrArchive)
		}
	}
	return nil
}
