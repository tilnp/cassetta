package backupfile

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"github.com/tilnp/cassetta/internal/safezip"
)

// Errors of reading a backup, besides those of its zip (safezip.ErrNotZip, ErrArchive) and ErrTooLarge. Wrapped errors add a
// fixed reason for the log, never input.
var (
	// ErrNotBackup: a zip without a backup's manifest.
	ErrNotBackup = errors.New("backupfile: not a Cassetta backup")
	// ErrInvalid: a backup that is incomplete, damaged, or not as its format says.
	ErrInvalid = errors.New("backupfile: an invalid backup")
	// ErrNewer: a backup in a format version this binary doesn't know yet.
	ErrNewer = errors.New("backupfile: a newer format version")
	// ErrLineTooLong: a line over the limit.
	ErrLineTooLong = safezip.ErrLineTooLong
)

// Archive is an opened backup.
type Archive struct {
	zip      *safezip.Archive
	limits   Limits
	manifest Manifest
	files    []*zip.File // of the manifest's files, in its order
}

// Open checks the zip's structure and reads the manifest: its files must be exactly the archive's, in the order the writer
// writes them. Their content is checked by Read. A read error of r is returned as such, never as the backup's.
func Open(r io.ReaderAt, size int64, limits Limits) (*Archive, error) {
	z, err := safezip.Open(r, size, safezip.Limits{
		MaxEntries: limits.MaxEntries, MaxDirectoryBytes: limits.MaxDirectoryBytes, MaxEntryBytes: limits.MaxEntryBytes,
		MaxTotalBytes: limits.MaxTotalBytes, MaxLineBytes: limits.MaxLineBytes,
	}, func(string) bool { return true })
	if err != nil {
		return nil, err
	}
	a := &Archive{zip: z, limits: limits}
	if err := a.open(); err != nil {
		return nil, a.blame(err)
	}
	return a, nil
}

func (a *Archive) blame(err error) error { return a.zip.Blame(err, ErrNotBackup, ErrInvalid, ErrNewer) }

func (a *Archive) open() error {
	byName := make(map[string]*zip.File, len(a.zip.Files()))
	for _, f := range a.zip.Files() {
		byName[f.Name] = f
	}
	f := byName[manifestFile]
	if f == nil {
		return fmt.Errorf("%w: no manifest", ErrNotBackup)
	}
	data, err := a.readManifest(f)
	if err != nil {
		return err
	}
	var head struct { // what every version's manifest has
		Format  string         `json:"format"`
		Version jsontext.Value `json:"version"`
	}
	if jsontext.Value(data).Kind() != '{' || jsonv2.Unmarshal(data, &head) != nil || head.Format != Format {
		return fmt.Errorf("%w: another manifest", ErrNotBackup)
	}
	var version int64
	if jsonv2.Unmarshal(head.Version, &version) != nil || version < 1 {
		return fmt.Errorf("%w: no version", ErrInvalid)
	}
	if version > Version {
		return fmt.Errorf("%w: %d, this one knows %d", ErrNewer, version, Version)
	}
	if err := decode(data, &a.manifest); err != nil {
		return fmt.Errorf("%w: the manifest", err)
	}
	return a.match(byName)
}

func (a *Archive) readManifest(f *zip.File) ([]byte, error) {
	rc, err := a.zip.NewPass().OpenLimited(f, a.limits.MaxManifestBytes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// match pairs the manifest's files with the archive's.
func (a *Archive) match(byName map[string]*zip.File) error {
	if len(a.manifest.Files) < len(fixedFiles) || len(a.manifest.Files) != len(byName)-1 {
		return fmt.Errorf("%w: missing or extra files", ErrInvalid)
	}
	var total int64
	for i, m := range a.manifest.Files {
		// Before anybody adds the sizes up. The records are at most as many as the bytes.
		if m.Bytes > a.limits.MaxEntryBytes || total > a.limits.MaxTotalBytes-m.Bytes {
			return fmt.Errorf("%w: the sizes it gives", ErrTooLarge)
		}
		total += max(0, m.Bytes)
		f := byName[m.Name]
		if m.Name != fileName(i) || f == nil {
			return fmt.Errorf("%w: missing or unknown files", ErrInvalid)
		}
		if f.UncompressedSize64 != uint64(m.Bytes) { //nolint:gosec // a negative one is another size too
			return fmt.Errorf("%w: a file's size", ErrInvalid)
		}
		if m.Records < 0 || m.Records > m.Bytes {
			return fmt.Errorf("%w: a file's number of records", ErrInvalid)
		}
		a.files = append(a.files, f)
	}
	return nil
}

// fileName is the name of a backup's i-th file.
func fileName(i int) string {
	if i < len(fixedFiles) {
		return fixedFiles[i]
	}
	return fmt.Sprintf(listensFormat, i-len(fixedFiles)+1)
}

// Manifest describes the backup. Its counts and sizes are what the backup claims until Read has checked them.
func (a *Archive) Manifest() Manifest { return a.manifest }

// Handler gets a backup's records, in the order they were written. What a record's bytes refer to (a setting's value) is
// valid only during the call. An error stops the read.
type Handler struct {
	Account func(Account) error
	Setting func(Setting) error
	SyncRun func(SyncRun) error
	Listen  func(Listen) error
}

// Read passes every record to h in one pass within the limits, then compares each file with the manifest. So the records are
// known to be complete only when it returns nil. It stops at h's error, which it returns as it is, or at ctx's.
func (a *Archive) Read(ctx context.Context, h Handler) error {
	accounts := 0
	lines := []func([]byte) error{each(func(ac Account) error {
		if accounts++; accounts > a.limits.MaxAccounts {
			return fmt.Errorf("%w: the number of accounts", ErrTooLarge)
		}
		return h.Account(ac)
	}), each(h.Setting), each(h.SyncRun), each(h.Listen)}
	p := a.zip.NewPass()
	for i := range a.files {
		if err := a.readFile(ctx, p, i, lines[min(i, sectionListens)]); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// Accounts reads only the accounts.
func (a *Archive) Accounts(ctx context.Context) ([]Account, error) {
	var out []Account
	err := a.readFile(ctx, a.zip.NewPass(), sectionAccounts, each(func(ac Account) error {
		if len(out) == a.limits.MaxAccounts {
			return fmt.Errorf("%w: the number of accounts", ErrTooLarge)
		}
		out = append(out, ac)
		return nil
	}))
	return out, err
}

// readFile reads the i-th file line by line and compares it with the manifest. The checksum is that of the lines, each with its
// line break; with the size, which archive/zip holds the data to, that is the file's.
func (a *Archive) readFile(ctx context.Context, p *safezip.Pass, i int, fn func(line []byte) error) error {
	var (
		want       = a.manifest.Files[i]
		sum        = sha256.New()
		got        File
		handlerErr error
	)
	err := p.EachLine(ctx, a.files[i], func(line []byte) error {
		got.Records++
		got.Bytes += int64(len(line)) + 1
		_, _ = sum.Write(line) // never fails
		_, _ = sum.Write([]byte{'\n'})
		if handlerErr = a.limits.checkRecord(i, line); handlerErr == nil {
			handlerErr = fn(line)
		}
		return handlerErr
	})
	if handlerErr != nil {
		return handlerErr
	}
	if err != nil {
		return a.blame(err)
	}
	got.Name, got.SHA256 = want.Name, hex.EncodeToString(sum.Sum(nil))
	if got != want {
		return fmt.Errorf("%w: a file differs from the manifest", ErrInvalid)
	}
	return nil
}

// each decodes a line for fn.
func each[T any](fn func(T) error) func([]byte) error {
	return func(line []byte) error {
		var v T
		if err := decode(line, &v); err != nil {
			return err
		}
		return fn(v)
	}
}

// decode reads exactly one JSON object, strictly: UTF-8, no member given twice, none that v doesn't have.
func decode(data []byte, v any) error {
	if jsontext.Value(bytes.TrimLeft(data, " \t\r\n")).Kind() != '{' {
		return fmt.Errorf("%w: not a JSON object", ErrInvalid)
	}
	if err := jsonv2.Unmarshal(data, v, jsonv2.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%w: a malformed record", ErrInvalid) // its text quotes the input
	}
	return nil
}
