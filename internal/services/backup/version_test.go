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
	return older(t, 1, "0.3.0", guestKinds, "")
}

// version2 is a backup as Cassetta 0.4 wrote it (format version 2), with what guests may see of Rewind.
func version2(t *testing.T, guestRewind string) *backupfile.Archive {
	t.Helper()
	return older(t, 2, "0.4.0", `["year"]`, `{"key":"guest_rewind","value":`+guestRewind+`}`+"\n")
}

// version3 is a backup as Cassetta 0.5 wrote it (format version 3): guests may also use the calendar periods of the statistics API, which 0.5 had
// a setting for.
func version3(t *testing.T, guestKinds, guestRewind string) *backupfile.Archive {
	t.Helper()
	return older(t, 3, "0.5.0", guestKinds, `{"key":"guest_rewind","value":`+guestRewind+`}`+"\n"+`{"key":"rewind_cards","value":["duo"]}`+"\n")
}

func older(t *testing.T, version int, app, guestKinds, guestRewind string) *backupfile.Archive {
	t.Helper()
	files := []struct{ name, data string }{
		{"accounts.ndjson", `{"id":1,"username":"rob","createdAt":11,"current":true}` + "\n"},
		{"settings.ndjson", `{"key":"cover_art","value":true}` + "\n" + `{"key":"guest_heatmap","value":true}` + "\n" + guestRewind + `{"key":"guest_show_more","value":false}` + "\n" +
			`{"key":"guest_timeframes","value":` + guestKinds + `}` + "\n" + `{"key":"sync_schedule","value":{"enabled":true,"intervalHours":6}}` + "\n" +
			`{"key":"timezone","value":"Europe/Ljubljana"}` + "\n"},
		{"sync_runs.ndjson", ""},
		{"listens/000001.ndjson", `{"account":1,"origin":"export","listenedAt":1700000000,"recordingMsid":"c5a3b0a6-9f2e-4a55-8d3e-2f6f0f1c7a11","artistName":"Alpha","trackName":"One"}` + "\n"},
	}
	manifest := backupfile.Manifest{Format: "cassetta-backup", Version: version, App: app, CreatedAt: testNow.Unix()}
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
		if got, err := fresh.Setting(t.Context(), "rewind_cards"); err != nil || string(got) != `[]` {
			t.Errorf("rewind_cards = %s, %v; want every card on", got, err)
		}
		if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
			t.Errorf("invariants %v, %v", v, err)
		}
	}
}

// chosenRewind isn't what any timeframe kinds would give.
const chosenRewind = `{"year":{"enabled":false,"unlimited":false,"lookback":9},"month":{"enabled":true,"unlimited":true,"lookback":3},` +
	`"week":{"enabled":true,"unlimited":false,"lookback":0},"allTime":true,"singleDays":true,"listeningHabits":false}`

// A backup made before the cards of Rewind could be switched off restores with every card on, and what guests may see as it was (ADR-0019).
func TestRestoreVersion2(t *testing.T) {
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), version2(t, chosenRewind), fresh); err != nil {
		t.Fatal(err)
	}
	if err := backup.Derive(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"rewind_cards": `[]`, "guest_rewind": chosenRewind} {
		if got, err := fresh.Setting(t.Context(), key); err != nil || string(got) != want {
			t.Errorf("%s = %s, %v; want %s", key, got, err, want)
		}
	}
	if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
		t.Errorf("invariants %v, %v", v, err)
	}
}

// A backup keeps which cards are off. One that only a later version knows, stored before going back to this one, doesn't stop the
// backup: it is left out.
func TestRewindCardsRoundTrip(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog, `INSERT INTO settings (key, value) VALUES ('rewind_cards', '["session","aCardOfALater","duo"]')`)
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), opened(t, written(t, store)), fresh); err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Setting(t.Context(), "rewind_cards"); err != nil || string(got) != `["duo","session"]` {
		t.Errorf("rewind_cards = %s, %v", got, err)
	}
}

// A backup keeps what the admin chose for Rewind, whatever the timeframe kinds would give.
func TestRewindAccessRoundTrips(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog, `INSERT INTO settings (key, value) VALUES ('guest_timeframes', '["year"]'), ('guest_rewind', '`+chosenRewind+`')`)
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), opened(t, written(t, store)), fresh); err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Setting(t.Context(), "guest_rewind"); err != nil || string(got) != chosenRewind {
		t.Errorf("guest_rewind = %s, %v; want %s", got, err, chosenRewind)
	}
}

// rewindOf03 is what guests may open of Rewind where those of 0.3 had months and weeks, and no years.
const rewindOf03 = `{"year":{"enabled":false,"unlimited":false,"lookback":5},"month":{"enabled":true,"unlimited":false,"lookback":12},` +
	`"week":{"enabled":true,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`

// Whatever version a backup is from, guests may open the same of Rewind after its restore as before the calendar periods of the statistics API
// were taken from them (ADR-0034), written out here. The kinds are stored as they were: a restore only checks them.
func TestRewindForGuestsAfterARestore(t *testing.T) {
	const kinds = `["last-30-days","day","week","month"]`
	db03 := func() *backupfile.Archive { // a database of 0.3, backed up by this version before its first start
		store, db := testStore(t)
		sqlExec(t, db, fillCatalog, `INSERT INTO settings (key, value) VALUES ('guest_timeframes', '`+kinds+`')`)
		return opened(t, written(t, store))
	}
	for name, c := range map[string]struct {
		file *backupfile.Archive
		want string
	}{
		"format 1":          {version1(t, kinds), rewindOf03},
		"format 2":          {older(t, 2, "0.4.0", kinds, `{"key":"guest_rewind","value":`+chosenRewind+`}`+"\n"), chosenRewind},
		"format 3":          {version3(t, kinds, chosenRewind), chosenRewind},
		"a database of 0.3": {db03(), rewindOf03},
	} {
		fresh := freshStore(t)
		if err := backup.Fill(t.Context(), c.file, fresh); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for key, want := range map[string]string{"guest_rewind": c.want, "guest_timeframes": kinds} {
			if got, err := fresh.Setting(t.Context(), key); err != nil || string(got) != want {
				t.Errorf("%s: %s = %s, %v; want %s", name, key, got, err, want)
			}
		}
	}
}

// The format of a backup is the one of 0.5, so 0.5 can restore a backup of this version (ADR-0019).
func TestFormatVersion(t *testing.T) {
	if backupfile.Version != 3 {
		t.Errorf("format version %d: a new one needs a test of restoring version 3, and an amendment of ADR-0019", backupfile.Version)
	}
}
