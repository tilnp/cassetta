package backup_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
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
		if got, err := fresh.Setting(t.Context(), "keyboard_shortcuts"); err != nil || string(got) != `true` {
			t.Errorf("keyboard_shortcuts = %s, %v; want them on", got, err)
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
	for key, want := range map[string]string{"rewind_cards": `[]`, "guest_rewind": chosenRewind, "keyboard_shortcuts": `true`} {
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

// A backup made before there were themes restores with none chosen and none of the admin's own, and everything else as it was (ADR-0019, ADR-0035).
func TestRestoreVersion3(t *testing.T) {
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), version3(t, `["year"]`, chosenRewind), fresh); err != nil {
		t.Fatal(err)
	}
	if err := backup.Derive(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"themes": noThemes, "keyboard_shortcuts": `true`, "rewind_cards": `["duo"]`, "guest_rewind": chosenRewind} {
		if got, err := fresh.Setting(t.Context(), key); err != nil || string(got) != want {
			t.Errorf("%s = %s, %v; want %s", key, got, err, want)
		}
	}
	if v, err := check.Run(t.Context(), fresh); err != nil || len(v) != 0 {
		t.Errorf("invariants %v, %v", v, err)
	}
}

const (
	noThemes  = `{"active":"","own":[]}`
	ownThemes = `{"active":"00112233aabbccdd","own":[{"id":"00112233aabbccdd","name":"Sunset","colors":{"background":"#101010","surface":"#202020",` +
		`"border":"#303030","text":"#f0f0f0","mutedText":"#b0b0b0","accent":"#ff9050"}}]}`
)

// A backup keeps the admin's themes and the chosen one. A built-in theme that only a later version knows, chosen before going back to this one, doesn't stop
// the backup: none is chosen then. Neither does a database from before there were themes.
func TestThemesRoundTrip(t *testing.T) {
	for name, c := range map[string]struct{ stored, want string }{
		"an own one":             {ownThemes, ownThemes},
		"a built-in one":         {`{"active":"moss","own":[]}`, `{"active":"moss","own":[]}`},
		"one of a later version": {`{"active":"plaid","own":[]}`, noThemes},
		"from before":            {"", noThemes},
	} {
		store, db := testStore(t)
		sqlExec(t, db, fillCatalog)
		if c.stored != "" {
			sqlExec(t, db, `INSERT INTO settings (key, value) VALUES ('themes', '`+c.stored+`')`)
		}
		fresh := freshStore(t)
		if err := backup.Fill(t.Context(), opened(t, written(t, store)), fresh); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got, err := fresh.Setting(t.Context(), "themes"); err != nil || string(got) != c.want {
			t.Errorf("%s: themes = %s, %v; want %s", name, got, err, c.want)
		}
	}
}

// Themes in a backup are held to the rules of the settings API: a file that somebody changed can't bring CSS or an unreadable page.
func TestRestoreRefusesBadThemes(t *testing.T) {
	for name, value := range map[string]string{
		"CSS in a color": strings.Replace(ownThemes, "#ff9050", "url(https://example.com)", 1),
		"unreadable":     strings.Replace(ownThemes, "#f0f0f0", "#111111", 1),
		"another member": strings.Replace(ownThemes, `"own"`, `"css":"x","own"`, 1),
	} {
		file := older(t, backupfile.Version, "0.7.0", `["year"]`, `{"key":"themes","value":`+value+`}`+"\n")
		if err := backup.Fill(t.Context(), file, freshStore(t)); !errors.Is(err, backupfile.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

// A backup keeps whether the admin's keyboard shortcuts are on (ADR-0036). A database from before there were any, and a backup of version 4 made before they
// joined it, have them on.
func TestShortcutsRoundTrip(t *testing.T) {
	for stored, want := range map[string]string{`true`: `true`, `false`: `false`, "": `true`} {
		store, db := testStore(t)
		sqlExec(t, db, fillCatalog)
		if stored != "" {
			sqlExec(t, db, `INSERT INTO settings (key, value) VALUES ('keyboard_shortcuts', '`+stored+`')`)
		}
		file := written(t, store)
		if stored != "" && !strings.Contains(settingsIn(t, file), `{"key":"keyboard_shortcuts","value":`+stored+`}`) {
			t.Errorf("%q isn't in the backup", stored)
		}
		fresh := freshStore(t)
		if err := backup.Fill(t.Context(), opened(t, file), fresh); err != nil {
			t.Errorf("%q: %v", stored, err)
			continue
		}
		if got, err := fresh.Setting(t.Context(), "keyboard_shortcuts"); err != nil || string(got) != want {
			t.Errorf("%q: keyboard_shortcuts = %s, %v; want %s", stored, got, err, want)
		}
	}
	fresh := freshStore(t)
	early := older(t, 4, "dev", `["year"]`, `{"key":"themes","value":`+ownThemes+`}`+"\n")
	if err := backup.Fill(t.Context(), early, fresh); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"themes": ownThemes, "keyboard_shortcuts": `true`} {
		if got, err := fresh.Setting(t.Context(), key); err != nil || string(got) != want {
			t.Errorf("version 4 without the setting: %s = %s, %v; want %s", key, got, err, want)
		}
	}
}

// settingsIn is the settings file of a backup.
func settingsIn(t *testing.T, file []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := fs.ReadFile(z, "settings.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRestoreRefusesDamagedShortcuts(t *testing.T) {
	for _, value := range []string{`null`, `"on"`, `1`, `{"enabled":true}`} {
		file := older(t, backupfile.Version, "0.7.0", `["year"]`, `{"key":"keyboard_shortcuts","value":`+value+`}`+"\n")
		if err := backup.Fill(t.Context(), file, freshStore(t)); !errors.Is(err, backupfile.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", value, err)
		}
	}
}

// The format of a backup of 0.7: 0.6 and older refuse it (ADR-0019).
func TestFormatVersion(t *testing.T) {
	if backupfile.Version != 4 {
		t.Errorf("format version %d: a new one needs a test of restoring version 4, and an amendment of ADR-0019", backupfile.Version)
	}
}
