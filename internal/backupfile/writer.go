package backupfile

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"hash"
	"io"
	"time"
)

// Writer writes a backup as a stream: the accounts, then the settings, the sync runs and the listens. After an error it writes
// nothing more, and what it wrote is no complete zip.
type Writer struct {
	out    *limitedWriter
	zip    *zip.Writer
	limits Limits
	at     time.Time

	manifest Manifest
	total    int64 // unpacked bytes so far
	section  int   // of the current file, in the order of the constants
	listens  int   // listens files so far

	entry io.Writer // the current file; nil before the first
	sum   hash.Hash
	err   error
}

// The sections of a backup, in order.
const (
	sectionAccounts = iota
	sectionSettings
	sectionSyncRuns
	sectionListens
)

// fixedFiles are the files of the sections that have one each, even when it is empty.
var fixedFiles = []string{accountsFile, settingsFile, syncRunsFile}

// NewWriter begins a backup made at now by app, a version of Cassetta.
func NewWriter(w io.Writer, limits Limits, app string, now time.Time) *Writer {
	out := &limitedWriter{w: w, left: limits.MaxZipBytes}
	return &Writer{
		out: out, zip: zip.NewWriter(out), limits: limits, at: now, section: -1,
		manifest: Manifest{Format: Format, Version: Version, App: app, CreatedAt: now.Unix()},
	}
}

// Account writes an account.
func (w *Writer) Account(a Account) error { return w.record(sectionAccounts, a) }

// Setting writes a setting.
func (w *Writer) Setting(s Setting) error { return w.record(sectionSettings, s) }

// SyncRun writes a finished sync run.
func (w *Writer) SyncRun(r SyncRun) error { return w.record(sectionSyncRuns, r) }

// Listen writes a listen.
func (w *Writer) Listen(l Listen) error { return w.record(sectionListens, l) }

// Close completes the backup with its manifest. It doesn't close the output.
func (w *Writer) Close() error { return w.do(w.close) }

// do runs a step unless one failed before, and keeps its error.
func (w *Writer) do(step func() error) error {
	if w.err == nil {
		if w.err = step(); w.err != nil {
			w.err = fmt.Errorf("backupfile: write: %w", w.err)
		}
	}
	return w.err
}

func (w *Writer) record(section int, v any) error {
	return w.do(func() error {
		if err := w.enter(section); err != nil {
			return err
		}
		if section == sectionAccounts && w.file().Records >= int64(w.limits.MaxAccounts) {
			return fmt.Errorf("%w: the number of accounts", ErrTooLarge)
		}
		line, err := jsonv2.Marshal(v, jsonv2.Deterministic(true))
		if err != nil {
			return errors.New("a value isn't valid JSON or UTF-8") // its text may quote the value
		}
		if len(line) > w.limits.MaxLineBytes {
			return fmt.Errorf("%w: one line", ErrTooLarge)
		}
		if err := w.limits.checkRecord(section, line); err != nil {
			return err
		}
		line = append(line, '\n')
		if section == sectionListens && (w.listens == 0 || w.file().Bytes+int64(len(line)) > w.limits.MaxEntryBytes) {
			w.listens++
			if err := w.create(fmt.Sprintf(listensFormat, w.listens)); err != nil {
				return err
			}
		}
		return w.write(line)
	})
}

// enter begins the files up to the section's, so each fixed one exists.
func (w *Writer) enter(section int) error {
	if section < w.section {
		return errors.New("a record of an earlier file")
	}
	for w.section < section {
		w.section++
		if w.section < len(fixedFiles) {
			if err := w.create(fixedFiles[w.section]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Writer) file() *File { return &w.manifest.Files[len(w.manifest.Files)-1] }

// create begins the next file, which the manifest will list.
func (w *Writer) create(name string) error {
	w.finishFile()
	if err := w.createEntry(name); err != nil {
		return err
	}
	w.manifest.Files = append(w.manifest.Files, File{Name: name})
	w.sum = sha256.New()
	return nil
}

func (w *Writer) createEntry(name string) error {
	if len(w.manifest.Files) >= w.limits.MaxEntries {
		return fmt.Errorf("%w: the number of files", ErrTooLarge)
	}
	entry, err := w.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: w.at})
	w.entry = entry
	return err
}

// finishFile completes the current file's description.
func (w *Writer) finishFile() {
	if w.entry != nil {
		w.file().SHA256 = hex.EncodeToString(w.sum.Sum(nil))
	}
}

// write adds a line to the current file.
func (w *Writer) write(line []byte) error {
	f := w.file()
	if f.Bytes+int64(len(line)) > w.limits.MaxEntryBytes {
		return fmt.Errorf("%w: one file", ErrTooLarge)
	}
	if err := w.writeEntry(line); err != nil {
		return err
	}
	f.Records++
	f.Bytes += int64(len(line))
	_, _ = w.sum.Write(line) // never fails
	return nil
}

func (w *Writer) writeEntry(b []byte) error {
	if w.total += int64(len(b)); w.total > w.limits.MaxTotalBytes {
		return fmt.Errorf("%w: all files together", ErrTooLarge)
	}
	_, err := w.entry.Write(b)
	return err
}

func (w *Writer) close() error {
	if err := w.enter(sectionListens); err != nil {
		return err
	}
	w.finishFile()
	data, err := jsonv2.Marshal(w.manifest)
	if err != nil {
		return err
	}
	if int64(len(data)) > w.limits.MaxManifestBytes {
		return fmt.Errorf("%w: the manifest", ErrTooLarge)
	}
	if err := w.createEntry(manifestFile); err != nil {
		return err
	}
	if err := w.writeEntry(data); err != nil {
		return err
	}
	return w.zip.Close()
}

// limitedWriter fails with ErrTooLarge instead of writing more than left bytes.
type limitedWriter struct {
	w    io.Writer
	left int64
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > l.left {
		return 0, fmt.Errorf("%w: the zip", ErrTooLarge)
	}
	n, err := l.w.Write(p)
	l.left -= int64(n)
	return n, err
}
