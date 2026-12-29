package backup_test

import (
	"archive/zip"
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/check"
)

// file makes a backup of the records, in their order.
func file(t testing.TB, records ...any) *backupfile.Archive {
	t.Helper()
	b := fileBytes(t, records...)
	a, err := backupfile.Open(bytes.NewReader(b), int64(len(b)), backupfile.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func fileBytes(t testing.TB, records ...any) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := backupfile.NewWriter(&buf, backupfile.DefaultLimits(), "test", testNow)
	for _, r := range records {
		var err error
		switch r := r.(type) {
		case backupfile.Account:
			err = w.Account(r)
		case backupfile.Setting:
			err = w.Setting(r)
		case backupfile.SyncRun:
			err = w.SyncRun(r)
		case backupfile.Listen:
			err = w.Listen(r)
		default:
			t.Fatalf("a %T", r)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func set(key, value string) backupfile.Setting {
	return backupfile.Setting{Key: key, Value: jsontext.Value(value)}
}

var (
	rob  = backupfile.Account{ID: 7, Username: "rob", CreatedAt: 11, Current: true}
	zone = set("timezone", `"Asia/Tokyo"`)
)

// freshStore is an empty database a restore fills.
func freshStore(t testing.TB) persistence.FreshDatabase {
	t.Helper()
	live, _ := testStore(t)
	fresh, err := live.FreshDatabase(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fresh.Discard() })
	return fresh
}

// TestRestoreSettings: the accounts and settings are stored by the rules of the API that otherwise writes them (ADR-0019).
func TestRestoreSettings(t *testing.T) {
	fresh := freshStore(t)
	err := backup.Fill(t.Context(), file(t, backupfile.Account{ID: 2, Username: "alice"}, rob, zone,
		set("guest_timeframes", `["all-time","month"]`), set("guest_heatmap", `false`), set("sync_schedule", `{"enabled":false,"intervalHours":12}`)), fresh)
	if err != nil {
		t.Fatal(err)
	}
	a, err := fresh.CurrentAccount(t.Context())
	if err != nil || a.LBUsername != "rob" || !a.CreatedAt.Equal(time.Unix(11, 0)) {
		t.Errorf("current account %+v, %v", a, err)
	}
	for key, want := range map[string]string{
		"timezone": `"Asia/Tokyo"`, "guest_timeframes": `["month","all-time"]`, "guest_heatmap": `false`,
		"sync_schedule": `{"enabled":false,"intervalHours":12}`, "cover_art": `true`, // the default
	} {
		if v, err := fresh.Setting(t.Context(), key); err != nil || string(v) != want {
			t.Errorf("%s = %s, %v; want %s", key, v, err, want)
		}
	}
	if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
		t.Errorf("invariants %v, %v", v, err)
	}
}

func TestRestoreRefusesAccountsAndSettings(t *testing.T) {
	for name, records := range map[string][]any{
		"no account":            {zone},
		"no current account":    {backupfile.Account{ID: 1, Username: "rob"}, zone},
		"two current accounts":  {rob, backupfile.Account{ID: 8, Username: "alice", Current: true}, zone},
		"an id twice":           {rob, backupfile.Account{ID: 7, Username: "alice"}, zone},
		"a user twice":          {rob, backupfile.Account{ID: 8, Username: "ROB"}, zone},
		"an invalid username":   {backupfile.Account{ID: 7, Username: " rob", Current: true}, zone},
		"no username":           {backupfile.Account{ID: 7, Current: true}, zone},
		"a time before 1970":    {backupfile.Account{ID: 7, Username: "rob", CreatedAt: -1, Current: true}, zone},
		"a time after 9999":     {backupfile.Account{ID: 7, Username: "rob", CreatedAt: 1 << 40, Current: true}, zone},
		"no timezone":           {rob},
		"an unknown zone":       {rob, set("timezone", `"Mars/Olympus_Mons"`)},
		"a setting twice":       {rob, zone, zone},
		"an unknown setting":    {rob, zone, set("unheard_of", `1`)},
		"a password's hash":     {rob, zone, set("admin_password_hash", `"$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"`)},
		"a fingerprint":         {rob, zone, set("admin_credential", `"x"`)},
		"a setting left out":    {rob, zone, set("art_key", `"AAAA"`)},
		"an unknown kind":       {rob, zone, set("guest_timeframes", `["fortnight"]`)},
		"an unoffered interval": {rob, zone, set("sync_schedule", `{"enabled":true,"intervalHours":5}`)},
	} {
		if err := backup.Fill(t.Context(), file(t, records...), freshStore(t)); !errors.Is(err, backupfile.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

// zipOf is a zip of the files.
func zipOf(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
