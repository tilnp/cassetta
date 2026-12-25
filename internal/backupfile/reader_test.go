package backupfile_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/safezip"
)

// records collects what a backup holds.
type records struct {
	Accounts []backupfile.Account
	Settings []backupfile.Setting
	SyncRuns []backupfile.SyncRun
	Listens  []backupfile.Listen
}

func (r *records) handler() backupfile.Handler {
	return backupfile.Handler{
		Account: func(a backupfile.Account) error { r.Accounts = append(r.Accounts, a); return nil },
		Setting: func(s backupfile.Setting) error {
			s.Value = s.Value.Clone()
			r.Settings = append(r.Settings, s)
			return nil
		},
		SyncRun: func(s backupfile.SyncRun) error { r.SyncRuns = append(r.SyncRuns, s); return nil },
		Listen:  func(l backupfile.Listen) error { r.Listens = append(r.Listens, l); return nil },
	}
}

func open(b []byte, l backupfile.Limits) (*backupfile.Archive, error) {
	return backupfile.Open(bytes.NewReader(b), int64(len(b)), l)
}

// readAll opens and reads a whole backup.
func readAll(t *testing.T, b []byte, l backupfile.Limits) error {
	t.Helper()
	a, err := open(b, l)
	if err != nil {
		return err
	}
	return a.Read(t.Context(), (&records{}).handler())
}

// sample is a backup with one record of each kind and n listens.
func sample(t testing.TB, n int, l backupfile.Limits) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := writeSample(backupfile.NewWriter(&buf, l, "1.2.3", madeAt), n); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// full is a listen with every member set.
var full = backupfile.Listen{
	Account: 1, Origin: "export", ListenedAt: 7, RecordingMSID: "m", InsertedAt: 8, ArtistName: "A", TrackName: "T", ReleaseName: "R",
	ReleaseArtistName: "RA", ArtistNames: []string{"A", ""}, ReleaseGroupMBID: "rg", DurationMS: 9,
	Mapping: backupfile.Mapping{
		RecordingMBID: "r", ReleaseMBID: "re", CAAReleaseMBID: "c", ArtistMBIDs: []string{"x"},
		Artists: []backupfile.MappedArtist{{Name: "A", MBID: "x", JoinPhrase: " & "}, {Name: "B"}},
	},
}

// TestReaderReadsWhatTheWriterWrote, at exactly its limits and over several listens files.
func TestReaderReadsWhatTheWriterWrote(t *testing.T) {
	var buf bytes.Buffer
	l := limits(func(l *backupfile.Limits) { l.MaxEntryBytes = 400 })
	w := backupfile.NewWriter(&buf, l, "1.2.3", madeAt)
	want := records{Accounts: []backupfile.Account{{ID: 1, Username: "rob", Current: true}, {ID: 2, Username: "eve"}}}
	for _, a := range want.Accounts {
		if err := w.Account(a); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 20 {
		li := listenAt(int64(i))
		if i == 5 {
			li = full
		}
		want.Listens = append(want.Listens, li)
		if err := w.Listen(li); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := open(buf.Bytes(), l)
	if err != nil {
		t.Fatal(err)
	}
	if m := a.Manifest(); m.App != "1.2.3" || m.CreatedAt != madeAt.Unix() || len(m.Files) < 6 {
		t.Errorf("manifest %+v", m)
	}
	for range 2 { // a second read is a read of its own
		var got records
		if err := a.Read(t.Context(), got.handler()); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("read\n%+v\nwant\n%+v", got, want)
		}
	}
	if got, err := a.Accounts(t.Context()); err != nil || !reflect.DeepEqual(got, want.Accounts) {
		t.Errorf("Accounts = %+v, %v", got, err)
	}
}

// file is a file of a backup built by hand.
type file struct{ name, data string }

// build writes files and, unless manifest is nil, a manifest that describes them truthfully, changed by manifest.
func build(t testing.TB, files []file, manifest func(m *backupfile.Manifest)) []byte {
	t.Helper()
	m := backupfile.Manifest{Format: backupfile.Format, Version: backupfile.Version, App: "dev"}
	for _, f := range files {
		sum := sha256.Sum256([]byte(f.data))
		m.Files = append(m.Files, backupfile.File{
			Name: f.name, Records: int64(strings.Count(f.data, "\n")), Bytes: int64(len(f.data)), SHA256: hex.EncodeToString(sum[:]),
		})
	}
	if manifest != nil {
		manifest(&m)
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files[:len(files):len(files)], file{"manifest.json", string(data)})
	}
	return zipOf(t, files)
}

func zipOf(t testing.TB, files []file) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		e, err := w.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Write([]byte(f.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const (
	accountLine = `{"id":1,"username":"rob","createdAt":0,"current":true}` + "\n"
	listenLine  = `{"account":1,"origin":"api","listenedAt":1,"recordingMsid":"m","artistName":"A","trackName":"T"}` + "\n"
)

// valid are the files of a small backup, with listens as the lines of its one listens file.
func valid(listens string) []file {
	return []file{{"accounts.ndjson", accountLine}, {"settings.ndjson", ""}, {"sync_runs.ndjson", ""}, {"listens/000001.ndjson", listens}}
}

func unchanged(*backupfile.Manifest) {}

// TestReader: anything but a complete backup of this format is refused with an error that says which kind of problem it is and
// quotes nothing of the file.
func TestReader(t *testing.T) {
	if err := readAll(t, build(t, valid(listenLine), unchanged), backupfile.DefaultLimits()); err != nil {
		t.Fatalf("the backup the cases change: %v", err)
	}
	whole := sample(t, 50, backupfile.DefaultLimits())
	with := func(files []file, extra ...file) []file { return append(files, extra...) }
	for name, tc := range map[string]struct {
		zip  []byte
		want error
	}{
		"no zip":             {[]byte("not a zip, but long enough to be one"), safezip.ErrNotZip},
		"truncated":          {whole[:len(whole)-30], safezip.ErrArchive},
		"cut in the listens": {whole[:len(whole)/2], safezip.ErrArchive},
		"no manifest":        {build(t, valid(listenLine), nil), backupfile.ErrNotBackup},
		"another zip":        {zipOf(t, []file{{"user.json", `{"username":"rob"}`}}), backupfile.ErrNotBackup},
		"another format":     {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Format = "secret" }), backupfile.ErrNotBackup},
		"a manifest of junk": {zipOf(t, []file{{"manifest.json", "secret"}}), backupfile.ErrNotBackup},
		"version 0":          {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Version = 0 }), backupfile.ErrInvalid},
		"an unknown file":    {build(t, with(valid(listenLine), file{"secret.ndjson", ""}), unchanged), backupfile.ErrInvalid},
		"a file not listed":  {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Files = m.Files[:3] }), backupfile.ErrInvalid},
		"a missing file": {build(t, valid(listenLine)[:3], func(m *backupfile.Manifest) {
			m.Files = append(m.Files, backupfile.File{Name: "listens/000001.ndjson"})
		}), backupfile.ErrInvalid},
		"no settings file":         {build(t, append(valid(listenLine)[:1:1], valid(listenLine)[2:]...), unchanged), backupfile.ErrInvalid},
		"a gap in the listens":     {build(t, with(valid(listenLine), file{"listens/000003.ndjson", ""}), unchanged), backupfile.ErrInvalid},
		"a file listed twice":      {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Files = append(m.Files, m.Files[3]) }), backupfile.ErrInvalid},
		"another checksum":         {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Files[3].SHA256 = strings.Repeat("0", 64) }), backupfile.ErrInvalid},
		"another count":            {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Files[3].Records = 2 }), backupfile.ErrInvalid},
		"another size":             {build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Files[3].Bytes++ }), backupfile.ErrInvalid},
		"a blank line":             {build(t, valid(listenLine+"\n"), func(m *backupfile.Manifest) { m.Files[3].Records = 1 }), backupfile.ErrInvalid},
		"no last line break":       {build(t, valid(strings.TrimSpace(listenLine)), func(m *backupfile.Manifest) { m.Files[3].Records = 1 }), backupfile.ErrInvalid},
		"no JSON":                  {build(t, valid("secret\n"), unchanged), backupfile.ErrInvalid},
		"no object":                {build(t, valid("null\n"), unchanged), backupfile.ErrInvalid},
		"an unknown member":        {build(t, valid(`{"secret":1}`+"\n"), unchanged), backupfile.ErrInvalid},
		"a member given twice":     {build(t, valid(`{"account":1,"account":1}`+"\n"), unchanged), backupfile.ErrInvalid},
		"a member of another type": {build(t, valid(`{"account":"secret"}`+"\n"), unchanged), backupfile.ErrInvalid},
		"a fraction":               {build(t, valid(`{"listenedAt":1.5}`+"\n"), unchanged), backupfile.ErrInvalid},
		"invalid UTF-8":            {build(t, valid(`{"artistName":"`+"\xff"+`"}`+"\n"), unchanged), backupfile.ErrInvalid},
		"a nested zip":             {build(t, valid("PK\x03\x04 secret\n"), unchanged), safezip.ErrArchive},
	} {
		t.Run(name, func(t *testing.T) {
			err := readAll(t, tc.zip, backupfile.DefaultLimits())
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("the error quotes the file: %v", err)
			}
		})
	}
}

// TestReaderLimits: a file made elsewhere is held to the limits while it is unpacked, whatever its manifest says.
func TestReaderLimits(t *testing.T) {
	bomb := build(t, valid(strings.Repeat(listenLine, 5000)), unchanged)
	long := build(t, valid(`{"artistName":"`+strings.Repeat("a", 2000)+`"}`+"\n"), unchanged)
	twoAccounts := build(t, append([]file{{"accounts.ndjson", accountLine + accountLine}}, valid(listenLine)[1:]...), unchanged)
	for name, tc := range map[string]struct {
		zip  []byte
		edit func(l *backupfile.Limits)
		want error
	}{
		"one file":     {bomb, func(l *backupfile.Limits) { l.MaxEntryBytes = 100_000 }, backupfile.ErrTooLarge},
		"all unpacked": {bomb, func(l *backupfile.Limits) { l.MaxTotalBytes = 100_000 }, backupfile.ErrTooLarge},
		"one line":     {long, func(l *backupfile.Limits) { l.MaxLineBytes = 1000 }, backupfile.ErrLineTooLong},
		"the manifest": {bomb, func(l *backupfile.Limits) { l.MaxManifestBytes = 100 }, backupfile.ErrTooLarge},
		"the accounts": {twoAccounts, func(l *backupfile.Limits) { l.MaxAccounts = 1 }, backupfile.ErrTooLarge},
		"the entries":  {bomb, func(l *backupfile.Limits) { l.MaxEntries = 4 }, safezip.ErrArchive},
	} {
		t.Run(name, func(t *testing.T) {
			if err := readAll(t, tc.zip, limits(tc.edit)); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// TestReaderStops at the handler's error, and passes it on as it is.
func TestReaderStops(t *testing.T) {
	a, err := open(sample(t, 5, backupfile.DefaultLimits()), backupfile.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	own, n := errors.New("the handler's"), 0
	h := (&records{}).handler()
	h.Listen = func(backupfile.Listen) error { n++; return own }
	if err := a.Read(t.Context(), h); err != own || n != 1 { //nolint:errorlint // as it is
		t.Errorf("Read = %v after %d listens, want the handler's error after 1", err, n)
	}
}

// brokenDisk fails reads past an offset, as a disk can.
type brokenDisk struct {
	*bytes.Reader
	from int64
}

func (d brokenDisk) ReadAt(p []byte, off int64) (int, error) {
	if off+int64(len(p)) > d.from && off < d.from+1000 {
		return 0, errDisk
	}
	return d.Reader.ReadAt(p, off)
}

var errDisk = errors.New("input/output error")

// TestReaderDiskError: a read error of the upload isn't blamed on the backup.
func TestReaderDiskError(t *testing.T) {
	b := sample(t, 20_000, backupfile.DefaultLimits())
	a, err := backupfile.Open(brokenDisk{bytes.NewReader(b), int64(len(b) / 2)}, int64(len(b)), backupfile.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Read(t.Context(), (&records{}).handler()); !errors.Is(err, errDisk) || errors.Is(err, backupfile.ErrInvalid) || errors.Is(err, safezip.ErrArchive) {
		t.Errorf("Read = %v, want the disk's error only", err)
	}
}

// TestNewerFormatRefused: a backup of a later format version is told apart from a damaged one, whatever else it holds, so the
// admin learns that a newer Cassetta is what it needs (ADR-0019).
func TestNewerFormatRefused(t *testing.T) {
	for name, zip := range map[string][]byte{
		"only the version": build(t, valid(listenLine), func(m *backupfile.Manifest) { m.Version = backupfile.Version + 1 }),
		"another manifest": zipOf(t, []file{{"manifest.json", `{"format":"cassetta-backup","version":7,"files":{"a":1},"new":null}`}}),
		"other files": build(t, append(valid(listenLine), file{"merges.ndjson", "{}\n"}), func(m *backupfile.Manifest) {
			m.Version = 2
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := open(zip, backupfile.DefaultLimits()); !errors.Is(err, backupfile.ErrNewer) || errors.Is(err, backupfile.ErrInvalid) {
				t.Errorf("err = %v, want ErrNewer", err)
			}
		})
	}
	for _, version := range []string{`"2"`, `2.5`, `99999999999999999999`, `null`, `-1`, `[]`} {
		b := zipOf(t, []file{{"manifest.json", `{"format":"cassetta-backup","version":` + version + `}`}})
		if _, err := open(b, backupfile.DefaultLimits()); err == nil || errors.Is(err, backupfile.ErrNewer) {
			t.Errorf("version %s: %v, want another refusal", version, err)
		}
	}
}
