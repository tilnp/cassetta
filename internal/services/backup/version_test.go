package backup_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/check"
)

// version1 is a backup as Cassetta 0.3 wrote it (format version 1), for guests who may use the timeframe kinds.
func version1(t *testing.T, guestKinds string) *backupfile.Archive {
	t.Helper()
	files := []struct{ name, data string }{
		{"accounts.ndjson", `{"id":1,"username":"rob","createdAt":11,"current":true}` + "\n"},
		{"settings.ndjson", `{"key":"cover_art","value":true}` + "\n" + `{"key":"guest_heatmap","value":true}` + "\n" + `{"key":"guest_show_more","value":false}` + "\n" +
			`{"key":"guest_timeframes","value":` + guestKinds + `}` + "\n" + `{"key":"sync_schedule","value":{"enabled":true,"intervalHours":6}}` + "\n" +
			`{"key":"timezone","value":"Europe/Ljubljana"}` + "\n"},
		{"sync_runs.ndjson", ""},
		{"listens/000001.ndjson", `{"account":1,"origin":"export","listenedAt":1700000000,"recordingMsid":"c5a3b0a6-9f2e-4a55-8d3e-2f6f0f1c7a11","artistName":"Alpha","trackName":"One"}` + "\n"},
	}
	manifest := backupfile.Manifest{Format: "cassetta-backup", Version: 1, App: "0.3.0", CreatedAt: testNow.Unix()}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	write := func(name, data string) {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		sum := sha256.Sum256([]byte(f.data))
		manifest.Files = append(manifest.Files, backupfile.File{
			Name: f.name, Records: int64(strings.Count(f.data, "\n")), Bytes: int64(len(f.data)), SHA256: hex.EncodeToString(sum[:]),
		})
		write(f.name, f.data)
	}
	m, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write("manifest.json", string(m))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return opened(t, buf.Bytes())
}

// A backup made before Rewind restores, and guests get the Rewind that follows from the kinds they had (ADR-0019, ADR-0034), as
// an upgrade gives them.
func TestRestoreVersion1(t *testing.T) {
	for kinds, want := range map[string]rewind.Access{
		`["last-30-days","month","year"]`: rewind.AccessFromKinds([]timeframe.Kind{timeframe.Month, timeframe.Year}),
		`["week","all-time"]`:             rewind.AccessFromKinds([]timeframe.Kind{timeframe.Week}),
		`[]`:                              rewind.AccessFromKinds(nil),
	} {
		fresh := freshStore(t)
		if err := backup.Fill(t.Context(), version1(t, kinds), fresh); err != nil {
			t.Fatal(err)
		}
		if err := backup.Derive(t.Context(), fresh); err != nil {
			t.Fatal(err)
		}
		raw, err := fresh.Setting(t.Context(), "guest_rewind")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := rewind.ParseAccess(raw); err != nil || got != want {
			t.Errorf("%s: guests get %s, %v; want %+v", kinds, raw, err, want)
		}
		if got, err := fresh.Setting(t.Context(), "guest_timeframes"); err != nil || string(got) != kinds {
			t.Errorf("guest_timeframes = %s, %v; want %s", got, err, kinds)
		}
		if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
			t.Errorf("invariants %v, %v", v, err)
		}
	}
}

// A backup keeps what the admin chose for Rewind, whatever the timeframe kinds would give.
func TestRewindAccessRoundTrips(t *testing.T) {
	const chosen = `{"year":{"enabled":false,"unlimited":false,"lookback":9},"month":{"enabled":true,"unlimited":true,"lookback":3},` +
		`"week":{"enabled":true,"unlimited":false,"lookback":0},"allTime":true,"singleDays":true,"listeningHabits":false}`
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog, `INSERT INTO settings (key, value) VALUES ('guest_timeframes', '["year"]'), ('guest_rewind', '`+chosen+`')`)
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), opened(t, written(t, store)), fresh); err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Setting(t.Context(), "guest_rewind"); err != nil || string(got) != chosen {
		t.Errorf("guest_rewind = %s, %v; want %s", got, err, chosen)
	}
}
