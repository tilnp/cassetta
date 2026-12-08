package lbexport

import (
	"archive/zip"
	"fmt"
	"io/fs"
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
