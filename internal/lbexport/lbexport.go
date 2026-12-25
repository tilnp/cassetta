// Package lbexport reads an uploaded ListenBrainz export safely (ADR-0018): a zip holding user.json and
// listens/**/*.jsonl, read in place, entry by entry, as bounded streams. Nothing is extracted, nested archives are
// never opened, and every limit is counted while reading, not trusted from a header.
//
// The archive is untrusted: errors are fixed texts that never quote a name or a byte of it (ADR-0020).
package lbexport

import (
	"archive/zip"
	"io"
	"strings"

	"github.com/tilnp/cassetta/internal/safezip"
)

// Limits bound what reading an export may cost. The defaults stay far above a real export (ADR-0018 amendment:
// 47 entries, 57.3 MB uncompressed, lines up to 2,754 bytes).
type Limits struct {
	MaxEntries        int   // archive entries of any kind
	MaxDirectoryBytes int64 // the central directory: archive/zip keeps each record's name, extra and comment
	MaxEntryBytes     int64 // uncompressed bytes read from one entry
	MaxTotalBytes     int64 // uncompressed bytes read from all entries together
	MaxLineBytes      int   // one JSONL line, without its line break
	MaxUserJSONBytes  int64 // user.json
}

// DefaultLimits are the limits of ADR-0018 (open question 8).
func DefaultLimits() Limits {
	return Limits{
		MaxEntries: 10_000, MaxDirectoryBytes: 10 << 20, MaxEntryBytes: 1 << 30, MaxTotalBytes: 4 << 30,
		MaxLineBytes: 1 << 20, MaxUserJSONBytes: 64 << 10,
	}
}

// Errors of the archive's reader (safezip). Wrapped errors add a fixed reason for the log, never input.
var (
	ErrNotZip      = safezip.ErrNotZip
	ErrArchive     = safezip.ErrArchive
	ErrNested      = safezip.ErrNested
	ErrTooLarge    = safezip.ErrTooLarge
	ErrLineTooLong = safezip.ErrLineTooLong
)

// HasMagic reports whether b starts with the zip magic bytes.
func HasMagic(b []byte) bool { return safezip.HasMagic(b) }

// The entries read (ADR-0018); every other entry is ignored, never opened. The month files are found by walking
// listens/, not by assuming a name pattern (ADR-0006).
const (
	userEntry     = "user.json"
	listensPrefix = "listens/"
	listensSuffix = ".jsonl"
)

func isListens(name string) bool {
	return strings.HasPrefix(name, listensPrefix) && strings.HasSuffix(name, listensSuffix)
}

// Archive is an opened export.
type Archive struct {
	zip         *safezip.Archive
	maxUserJSON int64
	user        *zip.File   // user.json; nil when the archive has none
	listens     []*zip.File // listens/**/*.jsonl, in archive order
}

// Open checks the archive's structure and entry names (safezip.Open) and returns it for reading. No entry's data is read. A
// read error of r is returned as such, never as ErrArchive.
func Open(r io.ReaderAt, size int64, limits Limits) (*Archive, error) {
	z, err := safezip.Open(r, size, safezip.Limits{
		MaxEntries: limits.MaxEntries, MaxDirectoryBytes: limits.MaxDirectoryBytes, MaxEntryBytes: limits.MaxEntryBytes,
		MaxTotalBytes: limits.MaxTotalBytes, MaxLineBytes: limits.MaxLineBytes,
	}, func(name string) bool { return name == userEntry || isListens(name) })
	if err != nil {
		return nil, err
	}
	a := &Archive{zip: z, maxUserJSON: limits.MaxUserJSONBytes}
	for _, f := range z.Files() {
		if f.Name == userEntry {
			a.user = f
		} else {
			a.listens = append(a.listens, f)
		}
	}
	return a, nil
}

// Entries is the number of entries in the archive.
func (a *Archive) Entries() int { return a.zip.Entries() }
