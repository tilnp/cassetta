package lbexport

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
)

// Zip record signatures and sizes (APPNOTE.TXT).
const (
	endSignature       = 0x06054b50 // end of central directory record
	endLen             = 22         // without the archive comment
	directorySignature = 0x02014b50 // central directory file header
	directoryHeaderLen = 46         // without name, extra field and comment
)

// scanDirectory checks the layout archive/zip will read and counts the central directory's records, in constant
// memory, before archive/zip parses them: archive/zip allocates a record for every directory header it finds after
// the directory's offset, whatever count the end record declares, so a large upload could hold millions of them.
//
// Accepted is the layout a ListenBrainz export has (and any zip writer produces without options): the end record
// closes the file, without an archive comment; the central directory ends right where it starts; its records tile
// it exactly; and their number is the one the end record declares. Then archive/zip finds the same end record (it
// searches backwards from the last 22 bytes), computes a base offset of 0, and stops reading records at the end
// record, so it parses exactly the records counted here.
//
// A zip64 end record is refused: no archive within the limits (10,000 entries, a 1 GiB upload) needs one. So are
// multi-disk archives. It returns where the central directory starts.
func scanDirectory(r io.ReaderAt, size int64, limits Limits) (uint64, error) {
	if size < endLen {
		return 0, fmt.Errorf("%w: too short for an end record", ErrArchive)
	}
	end := make([]byte, endLen)
	if _, err := r.ReadAt(end, size-endLen); err != nil {
		return 0, fmt.Errorf("%w: read the end record", ErrArchive)
	}
	le := binary.LittleEndian
	var (
		disk            = le.Uint16(end[4:])
		directoryDisk   = le.Uint16(end[6:])
		recordsThisDisk = le.Uint16(end[8:])
		records         = le.Uint16(end[10:])
		directorySize   = le.Uint32(end[12:])
		directoryOffset = le.Uint32(end[16:])
		commentLen      = le.Uint16(end[20:])
	)
	switch {
	case le.Uint32(end) != endSignature || commentLen != 0:
		return 0, fmt.Errorf("%w: no end record without a comment at the end (truncated?)", ErrArchive)
	case disk != 0 || directoryDisk != 0 || recordsThisDisk != records:
		return 0, fmt.Errorf("%w: a multi-disk archive", ErrArchive)
	case records == 0xffff || directorySize == 0xffffffff || directoryOffset == 0xffffffff:
		return 0, fmt.Errorf("%w: a zip64 end record", ErrArchive)
	case int(records) > limits.MaxEntries:
		return 0, fmt.Errorf("%w: more entries than the limit", ErrArchive)
	case int64(directorySize) > limits.MaxDirectoryBytes:
		return 0, fmt.Errorf("%w: a central directory over the limit", ErrArchive)
	case int64(directoryOffset)+int64(directorySize) != size-endLen:
		return 0, fmt.Errorf("%w: the central directory doesn't end at the end record", ErrArchive)
	}
	n, err := countRecords(io.NewSectionReader(r, int64(directoryOffset), int64(directorySize)), limits.MaxEntries)
	if err != nil {
		return 0, err
	}
	if n != int(records) {
		return 0, fmt.Errorf("%w: the end record declares another number of entries", ErrArchive)
	}
	return uint64(directoryOffset), nil
}

// countRecords counts the central directory headers that tile dir exactly, refusing more than maxEntries.
func countRecords(dir io.Reader, maxEntries int) (int, error) {
	br := bufio.NewReader(dir)
	header := make([]byte, directoryHeaderLen)
	le := binary.LittleEndian
	n := 0
	for {
		if _, err := io.ReadFull(br, header); err == io.EOF {
			return n, nil // ended right after a record
		} else if err != nil {
			return 0, fmt.Errorf("%w: the central directory ends inside a record", ErrArchive)
		}
		if le.Uint32(header) != directorySignature {
			return 0, fmt.Errorf("%w: a malformed central directory record", ErrArchive)
		}
		if n++; n > maxEntries {
			return 0, fmt.Errorf("%w: more entries than the limit", ErrArchive)
		}
		variable := int64(le.Uint16(header[28:])) + int64(le.Uint16(header[30:])) + int64(le.Uint16(header[32:]))
		if skipped, err := br.Discard(int(variable)); err != nil || int64(skipped) != variable {
			return 0, fmt.Errorf("%w: the central directory ends inside a record", ErrArchive)
		}
	}
}
