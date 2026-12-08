// Package lbexport reads an uploaded ListenBrainz export safely (ADR-0018): a zip holding user.json and
// listens/**/*.jsonl, read in place, entry by entry, as bounded streams. Nothing is extracted, nested archives are
// never opened, and every limit is counted while reading, not trusted from a header.
//
// The archive is untrusted: errors are fixed texts that never quote a name or a byte of it (ADR-0020).
package lbexport

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
)

// Limits bound what reading an export may cost. The defaults stay far above a real export (ADR-0018 amendment:
// 47 entries, 75.5 MB uncompressed, lines up to 2,754 bytes).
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

// Errors. Wrapped errors add a fixed reason for the log, never input.
var (
	// ErrNotZip: the data doesn't start with a zip local file header (the magic bytes PK\x03\x04).
	ErrNotZip = errors.New("lbexport: not a zip archive")
	// ErrArchive: a zip this reader refuses: malformed, truncated, unsafe or unsupported.
	ErrArchive = errors.New("lbexport: an invalid or unsupported zip archive")
)

// magic is the signature of a zip local file header, which every non-empty archive starts with.
var magic = []byte("PK\x03\x04")

// HasMagic reports whether b starts with the zip magic bytes.
func HasMagic(b []byte) bool { return bytes.HasPrefix(b, magic) }

// Archive is an opened export.
type Archive struct {
	src     *source
	zr      *zip.Reader
	limits  Limits
	user    *zip.File   // user.json; nil when the archive has none
	listens []*zip.File // listens/**/*.jsonl, in archive order
}

// Open checks the archive's structure and entry names and returns it for reading. Before archive/zip parses
// anything, the central directory is scanned (see scanDirectory), so the entry and directory limits hold for any
// input. No entry's data is read. A read error of r is returned as such, never as ErrArchive (see source).
func Open(r io.ReaderAt, size int64, limits Limits) (*Archive, error) {
	src := &source{r: r, size: size}
	a, err := open(src, size, limits)
	if err != nil {
		return nil, src.blame(err)
	}
	return a, nil
}

func open(r *source, size int64, limits Limits) (*Archive, error) {
	head := make([]byte, len(magic))
	if size < int64(len(magic)) {
		return nil, ErrNotZip
	}
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, fmt.Errorf("%w: read the header", ErrArchive)
	}
	if !HasMagic(head) {
		return nil, ErrNotZip
	}
	directoryOffset, err := scanDirectory(r, size, limits)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: archive/zip refused it", ErrArchive) // its text may quote a name
	}
	a := &Archive{src: r, zr: zr, limits: limits}
	if err := a.selectEntries(); err != nil {
		return nil, err
	}
	if err := a.checkData(directoryOffset); err != nil {
		return nil, err
	}
	return a, nil
}

// Entries is the number of entries in the archive.
func (a *Archive) Entries() int { return len(a.zr.File) }
