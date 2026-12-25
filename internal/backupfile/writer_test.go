package backupfile_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
)

var madeAt = time.Unix(1_700_000_000, 0)

// limits are the default limits changed by edit.
func limits(edit func(*backupfile.Limits)) backupfile.Limits {
	l := backupfile.DefaultLimits()
	if edit != nil {
		edit(&l)
	}
	return l
}

func listenAt(ts int64) backupfile.Listen {
	return backupfile.Listen{Account: 1, Origin: "api", ListenedAt: ts, RecordingMSID: "msid", ArtistName: "Ärtist", TrackName: "A <b>&\u2028"}
}

// writeSample writes one record of each kind and n listens.
func writeSample(w *backupfile.Writer, n int) error {
	if err := w.Account(backupfile.Account{ID: 1, Username: "rob", CreatedAt: 5, Current: true}); err != nil {
		return err
	}
	if err := w.Setting(backupfile.Setting{Key: "timezone", Value: jsontext.Value(`"Europe/Ljubljana"`)}); err != nil {
		return err
	}
	if err := w.SyncRun(backupfile.SyncRun{
		Account: 1, Mode: "full", Status: "ok", StartedAt: 10, FinishedAt: 20, Fetched: 3,
		Rejected: map[string]int64{"malformed": 1, "blank_track_name": 2}, Reconciled: &backupfile.Reconciled{LBCount: 3, LocalCount: 3},
	}); err != nil {
		return err
	}
	for i := range n {
		if err := w.Listen(listenAt(int64(i))); err != nil {
			return err
		}
	}
	return w.Close()
}

// unzip returns the files of a zip and their names in order.
func unzip(t *testing.T, b []byte) ([]string, map[string]string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
		names = append(names, f.Name)
		files[f.Name] = string(data)
	}
	return names, files
}

// TestWriter: every kind of record in its file, one JSON object per line; the manifest comes last and describes the others
// (ADR-0019).
func TestWriter(t *testing.T) {
	var buf bytes.Buffer
	if err := writeSample(backupfile.NewWriter(&buf, backupfile.DefaultLimits(), "1.2.3", madeAt), 2); err != nil {
		t.Fatal(err)
	}
	names, files := unzip(t, buf.Bytes())
	if want := []string{"accounts.ndjson", "settings.ndjson", "sync_runs.ndjson", "listens/000001.ndjson", "manifest.json"}; !slices.Equal(names, want) {
		t.Fatalf("files %v, want %v", names, want)
	}
	for name, want := range map[string]string{
		"accounts.ndjson": `{"id":1,"username":"rob","createdAt":5,"current":true}` + "\n",
		"settings.ndjson": `{"key":"timezone","value":"Europe/Ljubljana"}` + "\n",
		"sync_runs.ndjson": `{"account":1,"mode":"full","status":"ok","startedAt":10,"finishedAt":20,"fetched":3,"inserted":0,"updated":0,` +
			`"vanished":0,"rejected":{"blank_track_name":2,"malformed":1},"reconciled":{"lbCount":3,"localCount":3}}` + "\n",
		"listens/000001.ndjson": `{"account":1,"origin":"api","listenedAt":0,"recordingMsid":"msid","artistName":"Ärtist","trackName":"A <b>&` + "\u2028" + `"}` + "\n" +
			`{"account":1,"origin":"api","listenedAt":1,"recordingMsid":"msid","artistName":"Ärtist","trackName":"A <b>&` + "\u2028" + `"}` + "\n",
	} {
		if files[name] != want {
			t.Errorf("%s:\n%swant\n%s", name, files[name], want)
		}
	}
	var m backupfile.Manifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &m); err != nil {
		t.Fatal(err)
	}
	if m.Format != "cassetta-backup" || m.Version != 2 || m.App != "1.2.3" || m.CreatedAt != madeAt.Unix() || len(m.Files) != 4 {
		t.Errorf("manifest %+v", m)
	}
	for i, f := range m.Files {
		data := files[names[i]]
		sum := sha256.Sum256([]byte(data))
		if f.Name != names[i] || f.Bytes != int64(len(data)) || f.Records != int64(strings.Count(data, "\n")) || f.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("manifest entry %+v doesn't describe %s", f, names[i])
		}
	}
}

// TestWriterEmpty: a kind without records still has its file, listens have none.
func TestWriterEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := backupfile.NewWriter(&buf, backupfile.DefaultLimits(), "dev", madeAt).Close(); err != nil {
		t.Fatal(err)
	}
	names, _ := unzip(t, buf.Bytes())
	if want := []string{"accounts.ndjson", "settings.ndjson", "sync_runs.ndjson", "manifest.json"}; !slices.Equal(names, want) {
		t.Errorf("files %v, want %v", names, want)
	}
}

// TestWriterSplitsListens: a listens file is never over the limit of a file; the next one takes what doesn't fit.
func TestWriterSplitsListens(t *testing.T) {
	var one bytes.Buffer
	if err := writeSample(backupfile.NewWriter(&one, backupfile.DefaultLimits(), "dev", madeAt), 1); err != nil {
		t.Fatal(err)
	}
	_, files := unzip(t, one.Bytes())
	line := int64(len(files["listens/000001.ndjson"]))

	var buf bytes.Buffer
	l := limits(func(l *backupfile.Limits) { l.MaxEntryBytes = 2 * line })
	if err := writeSample(backupfile.NewWriter(&buf, l, "dev", madeAt), 5); err != nil {
		t.Fatal(err)
	}
	names, files := unzip(t, buf.Bytes())
	var lines []int
	for _, n := range names {
		if strings.HasPrefix(n, "listens/") {
			lines = append(lines, strings.Count(files[n], "\n"))
		}
	}
	if !slices.Equal(lines, []int{2, 2, 1}) {
		t.Errorf("listens per file %v, want 2, 2 and 1", lines)
	}
}

// TestWriterRefusesOverLimit: at each limit the backup is written, over it the writer fails and there is no manifest.
func TestWriterRefusesOverLimit(t *testing.T) {
	var sample bytes.Buffer
	if err := writeSample(backupfile.NewWriter(&sample, backupfile.DefaultLimits(), "dev", madeAt), 3); err != nil {
		t.Fatal(err)
	}
	names, files := unzip(t, sample.Bytes())
	total, line := 0, 0
	for _, data := range files {
		total += len(data)
	}
	for _, l := range strings.Split(files["sync_runs.ndjson"], "\n") {
		line = max(line, len(l)) // the longest one
	}
	for name, tc := range map[string]struct {
		at  int64
		set func(l *backupfile.Limits, n int64)
	}{
		"the zip":      {int64(sample.Len()), func(l *backupfile.Limits, n int64) { l.MaxZipBytes = n }},
		"the files":    {int64(len(names)), func(l *backupfile.Limits, n int64) { l.MaxEntries = int(n) }},
		"all unpacked": {int64(total), func(l *backupfile.Limits, n int64) { l.MaxTotalBytes = n }},
		"one line":     {int64(line), func(l *backupfile.Limits, n int64) { l.MaxLineBytes = int(n) }},
		"one file":     {int64(line) + 1, func(l *backupfile.Limits, n int64) { l.MaxEntryBytes = n }},
		"the manifest": {int64(len(files["manifest.json"])), func(l *backupfile.Limits, n int64) { l.MaxManifestBytes = n }},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := writeSample(backupfile.NewWriter(&buf, limits(func(l *backupfile.Limits) { tc.set(l, tc.at) }), "dev", madeAt), 3); err != nil {
				t.Errorf("at the limit: %v", err)
			}
			buf.Reset()
			if err := writeSample(backupfile.NewWriter(&buf, limits(func(l *backupfile.Limits) { tc.set(l, tc.at-1) }), "dev", madeAt), 3); !errors.Is(err, backupfile.ErrTooLarge) {
				t.Errorf("over the limit: %v, want ErrTooLarge", err)
			}
			if _, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err == nil {
				t.Error("what was written is a complete zip")
			}
		})
	}
}

// TestWriterRefusesWhatNoReaderTakes: the limits on one record's size in memory.
func TestWriterRefusesWhatNoReaderTakes(t *testing.T) {
	l := limits(func(l *backupfile.Limits) { l.MaxListElements, l.MaxShortLineBytes = 3, 100 })
	big := listenAt(1)
	big.ArtistNames, big.Mapping.ArtistMBIDs = []string{"a", "b"}, []string{"c"}
	big.Mapping.Artists = []backupfile.MappedArtist{{Name: "d"}}
	if err := backupfile.NewWriter(io.Discard, l, "dev", madeAt).Listen(big); !errors.Is(err, backupfile.ErrTooLarge) {
		t.Errorf("4 list elements: %v, want ErrTooLarge", err)
	}
	big.ArtistNames = big.ArtistNames[:1]
	if err := backupfile.NewWriter(io.Discard, l, "dev", madeAt).Listen(big); err != nil {
		t.Errorf("3 list elements: %v", err)
	}
	if err := backupfile.NewWriter(io.Discard, l, "dev", madeAt).Account(backupfile.Account{Username: strings.Repeat("a", 100)}); !errors.Is(err, backupfile.ErrTooLarge) {
		t.Errorf("a long account: %v, want ErrTooLarge", err)
	}
}

// TestWriterRefusesTooManyAccounts: a restore keeps the accounts in memory, so their number is limited too.
func TestWriterRefusesTooManyAccounts(t *testing.T) {
	w := backupfile.NewWriter(io.Discard, limits(func(l *backupfile.Limits) { l.MaxAccounts = 1 }), "dev", madeAt)
	if err := w.Account(backupfile.Account{ID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Account(backupfile.Account{ID: 2}); !errors.Is(err, backupfile.ErrTooLarge) {
		t.Errorf("a second account: %v, want ErrTooLarge", err)
	}
}

// failingWriter fails after n bytes.
type failingWriter struct{ n int }

var errPipe = errors.New("broken pipe")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.n -= len(p); w.n < 0 {
		return 0, errPipe
	}
	return len(p), nil
}

// TestWriterFails: an error of the output stays recognizable, and the writer doesn't go on after it.
func TestWriterFails(t *testing.T) {
	w := backupfile.NewWriter(&failingWriter{n: 100}, backupfile.DefaultLimits(), "dev", madeAt)
	if err := writeSample(w, 50_000); !errors.Is(err, errPipe) {
		t.Errorf("err = %v, want the output's", err)
	}
	if err := w.Close(); !errors.Is(err, errPipe) {
		t.Errorf("Close after it = %v, want the same error", err)
	}
}

// TestWriterOrder: a record of an earlier file can't be added later.
func TestWriterOrder(t *testing.T) {
	w := backupfile.NewWriter(io.Discard, backupfile.DefaultLimits(), "dev", madeAt)
	if err := w.Listen(listenAt(1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Account(backupfile.Account{ID: 1}); err == nil {
		t.Error("an account after a listen was accepted")
	}
}
