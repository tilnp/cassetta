// Package safezip reads an uploaded zip safely (ADR-0018): in place, entry by entry, as bounded streams. Nothing is extracted,
// nested archives are never opened, and every limit is counted while reading, not trusted from a header.
//
// The archive is untrusted: errors are fixed texts that never quote a name or a byte of it (ADR-0020).
package safezip

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
)

// Limits bound what reading an archive may cost.
type Limits struct {
	MaxEntries        int   // archive entries of any kind
	MaxDirectoryBytes int64 // the central directory: archive/zip keeps each record's name, extra and comment
	MaxEntryBytes     int64 // uncompressed bytes read from one entry
	MaxTotalBytes     int64 // uncompressed bytes read from all entries together
	MaxLineBytes      int   // one line, without its line break
}

// Errors. Wrapped errors add a fixed reason for the log, never input.
var (
	// ErrNotZip: the data doesn't start with a zip local file header (the magic bytes PK\x03\x04).
	ErrNotZip = errors.New("safezip: not a zip archive")
	// ErrArchive: a zip this reader refuses: malformed, truncated, unsafe or unsupported.
	ErrArchive = errors.New("safezip: an invalid or unsupported zip archive")
	// ErrNested: an entry read line by line that holds a zip archive. Nested archives are never opened. It is an ErrArchive too.
	ErrNested = fmt.Errorf("%w: a nested archive", ErrArchive)
)

// magic is the signature of a zip local file header, which every non-empty archive starts with.
var magic = []byte("PK\x03\x04")

// HasMagic reports whether b starts with the zip magic bytes.
func HasMagic(b []byte) bool { return bytes.HasPrefix(b, magic) }

// Archive is an opened archive.
type Archive struct {
	src    *source
	zr     *zip.Reader
	limits Limits
	files  []*zip.File // the entries picked, in archive order
}

// Open checks the archive's structure and entry names and returns it for reading the entries pick chooses by name; the others
// are never opened. Before archive/zip parses anything, the central directory is scanned (see scanDirectory), so the entry
// and directory limits hold for any input. No entry's data is read. A read error of r is returned as such, never as
// ErrArchive (see source).
func Open(r io.ReaderAt, size int64, limits Limits, pick func(name string) bool) (*Archive, error) {
	src := &source{r: r, size: size}
	a, err := open(src, size, limits, pick)
	if err != nil {
		return nil, src.blame(err)
	}
	return a, nil
}

func open(r *source, size int64, limits Limits, pick func(name string) bool) (*Archive, error) {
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
	if err := a.selectEntries(pick); err != nil {
		return nil, err
	}
	if err := a.checkData(directoryOffset); err != nil {
		return nil, err
	}
	return a, nil
}

// Entries is the number of entries in the archive, picked or not.
func (a *Archive) Entries() int { return len(a.zr.File) }

// Files are the entries picked, in archive order.
func (a *Archive) Files() []*zip.File { return a.files }
