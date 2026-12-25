package backupfile_test

import (
	"bytes"
	"testing"

	"github.com/tilnp/cassetta/internal/backupfile"
)

// fuzzLimits keep each fuzz input cheap; the properties checked hold for any limits.
var fuzzLimits = backupfile.Limits{
	MaxZipBytes: 1 << 20, MaxEntries: 8, MaxDirectoryBytes: 4 << 10, MaxEntryBytes: 32 << 10, MaxTotalBytes: 64 << 10,
	MaxLineBytes: 1 << 10, MaxManifestBytes: 4 << 10, MaxAccounts: 2,
	MaxShortLineBytes: 1 << 10, MaxListElements: 100,
}

// FuzzReadBackup feeds any bytes to the reader (ADR-0019, ADR-0023): never a panic, never more than the limits, and what it
// accepts as a whole can be written again and holds the same.
func FuzzReadBackup(f *testing.F) {
	whole := sample(f, 3, fuzzLimits)
	f.Add(whole)
	f.Add(whole[:len(whole)/2])
	f.Add(build(f, valid(listenLine+listenLine), unchanged))
	f.Add(build(f, valid(listenLine), func(m *backupfile.Manifest) { m.Version = 9 }))
	f.Add(build(f, valid("null\n"), unchanged))
	f.Fuzz(checkRead)
}

// FuzzReadRecords puts any lines into a backup that is otherwise well-formed, so they get past the checksums.
func FuzzReadRecords(f *testing.F) {
	f.Add([]byte(accountLine), []byte(listenLine))
	f.Add([]byte(accountLine+accountLine+accountLine), []byte("{}\r\n\n{}"))
	f.Add([]byte(`{"id":1e0,"username":null}`+"\n"), []byte(`{"mapping":{"artists":[{"name":"\ud800"}]},"artistNames":[]}`+"\n"))
	f.Fuzz(func(t *testing.T, accounts, listens []byte) {
		files := valid(string(listens))
		files[0].data = string(accounts)
		checkRead(t, build(t, files, unchanged))
	})
}

func checkRead(t *testing.T, b []byte) {
	a, err := open(b, fuzzLimits)
	if err != nil {
		return
	}
	if n := len(a.Manifest().Files); n >= fuzzLimits.MaxEntries {
		t.Fatalf("%d files accepted", n)
	}
	if acc, err := a.Accounts(t.Context()); err == nil && len(acc) > fuzzLimits.MaxAccounts {
		t.Fatalf("%d accounts accepted", len(acc))
	}
	var r records
	if a.Read(t.Context(), r.handler()) != nil {
		return
	}
	var total int64
	for _, file := range a.Manifest().Files {
		total += file.Bytes
	}
	if total > fuzzLimits.MaxTotalBytes {
		t.Fatalf("%d bytes accepted", total)
	}
	var again bytes.Buffer
	w := backupfile.NewWriter(&again, backupfile.DefaultLimits(), "dev", madeAt)
	var errs []error
	for _, v := range r.Accounts {
		errs = append(errs, w.Account(v))
	}
	for _, v := range r.Settings {
		errs = append(errs, w.Setting(v))
	}
	for _, v := range r.SyncRuns {
		errs = append(errs, w.SyncRun(v))
	}
	for _, v := range r.Listens {
		errs = append(errs, w.Listen(v))
	}
	for _, err := range append(errs, w.Close()) {
		if err != nil {
			t.Fatalf("what was read can't be written: %v", err)
		}
	}
	var second records
	b2, err := open(again.Bytes(), backupfile.DefaultLimits())
	if err != nil {
		t.Fatalf("what was written can't be opened: %v", err)
	}
	if err := b2.Read(t.Context(), second.handler()); err != nil {
		t.Fatalf("what was written can't be read: %v", err)
	}
	if len(second.Listens) != len(r.Listens) || len(second.Accounts) != len(r.Accounts) {
		t.Fatalf("%d listens and %d accounts, want %d and %d", len(second.Listens), len(second.Accounts), len(r.Listens), len(r.Accounts))
	}
}
