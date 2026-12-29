package art

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
)

// coverFixture has the album R by A with the track T, all with cover A, and an archive that has a picture of everything.
type coverFixture struct {
	*fixture
	archive *stubArchive
	ids     map[persistence.Kind]int64
}

func newCoverFixture(t *testing.T) *coverFixture {
	t.Helper()
	f := &coverFixture{fixture: newFixture(t), archive: &stubArchive{}}
	f.svc = NewService(f.store, Options{
		Logger: slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Dir:    filepath.Join(t.TempDir(), "art"), Archive: f.archive,
	})
	t.Cleanup(f.svc.Close)
	f.ensureKey()
	f.ingest(heard(100, "A", "T", "R", mbidA))
	f.recompute()
	f.ids = map[persistence.Kind]int64{}
	for kind, table := range map[persistence.Kind]string{
		persistence.KindRelease: "releases", persistence.KindTrack: "tracks", persistence.KindArtist: "artists",
	} {
		var id int64
		if err := f.db.Read.QueryRowContext(t.Context(), "SELECT id FROM "+table).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f.ids[kind] = id
	}
	return f
}

// wrong is no address Cassetta gave out.
var wrong = Signed{Cover: "x", Sig: "x"}

// address is what Cassetta signs for an entity with a cover.
func (f *coverFixture) address(kind persistence.Kind, mbid string) Signed {
	f.t.Helper()
	return f.svcSign(kind, f.ids[kind], mbid)
}

func (f *coverFixture) cover(ctx context.Context, kind persistence.Kind, a Signed) ([]byte, error) {
	return f.svc.Cover(ctx, kind, f.ids[kind], caaclient.Small, a)
}

func asAdmin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

var allKinds = []persistence.Kind{persistence.KindRelease, persistence.KindTrack, persistence.KindArtist}

// A guest and the admin get the cover of what they may both see, fetched once.
func TestCover(t *testing.T) {
	f := newCoverFixture(t)
	for _, kind := range allKinds {
		for name, ctx := range map[string]context.Context{"guest": t.Context(), "admin": asAdmin(t)} {
			if got, err := f.cover(ctx, kind, f.address(kind, mbidA)); err != nil || !bytes.Equal(got, stubPicture) {
				t.Errorf("%s, %s: %d bytes, %v", kind, name, len(got), err)
			}
		}
	}
	if got := f.archive.requests(); got != 1 {
		t.Errorf("%d requests, want 1: they are the same cover", got)
	}
}

// Only the address that was given out works: for this kind, entity and cover. The archive isn't asked for another one.
func TestCoverNeedsItsSignature(t *testing.T) {
	f := newCoverFixture(t)
	release := persistence.KindRelease
	right, other := f.address(release, mbidA), f.address(release, mbidB)
	for name, a := range map[string]Signed{
		"none": {}, "garbage": wrong, "of another kind": f.address(persistence.KindTrack, mbidA), "of another cover": other,
		"missing": {Cover: right.Cover}, "without its cover": {Sig: right.Sig}, "with another cover's": {Cover: right.Cover, Sig: other.Sig},
		"with another cover": {Cover: other.Cover, Sig: right.Sig}, "swapped": {Cover: right.Sig, Sig: right.Cover},
	} {
		if _, err := f.cover(asAdmin(t), release, a); !errors.Is(err, errs.ErrNotFound) {
			t.Errorf("a signature %s: %v, want ErrNotFound", name, err)
		}
	}
	if _, err := f.svc.Cover(t.Context(), release, f.ids[release]+1, caaclient.Small, f.address(release, mbidA)); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("another entity: %v, want ErrNotFound", err)
	}
	if got := f.archive.requests(); got != 0 {
		t.Errorf("%d requests, want none", got)
	}
}

// recordingStore records what is read for an answer.
type recordingStore struct {
	Store
	calls []string
}

func (s *recordingStore) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	s.calls = append(s.calls, "setting "+key)
	return s.Store.Setting(ctx, key)
}

func (s *recordingStore) CoverOf(ctx context.Context, kind persistence.Kind, id int64) (persistence.EntityCover, error) {
	s.calls = append(s.calls, "cover")
	return s.Store.CoverOf(ctx, kind, id)
}

// Only an address Cassetta gave out leads to the entity: until the signature is verified, nothing is read but the setting and
// the key.
func TestTheSignatureComesFirst(t *testing.T) {
	f := newCoverFixture(t)
	f.ingest(heard(200, "B", "U", "S", "")) // an album without a cover
	f.recompute()
	var without int64
	if err := f.db.Read.QueryRowContext(t.Context(), `SELECT id FROM releases WHERE title = 'S'`).Scan(&without); err != nil {
		t.Fatal(err)
	}
	store := &recordingStore{Store: f.store}
	f.svc = NewService(store, Options{Dir: filepath.Join(t.TempDir(), "art"), Archive: f.archive})
	t.Cleanup(f.svc.Close)
	release := persistence.KindRelease
	right := f.address(release, mbidA)
	steps := func(ctx context.Context, id int64, a Signed) (string, error) {
		store.calls = nil
		_, err := f.svc.Cover(ctx, release, id, caaclient.Small, a)
		return strings.Join(store.calls, ", "), err
	}
	const first = "setting cover_art, setting art_key"
	for name, id := range map[string]int64{"with a cover": f.ids[release], "without one": without, "of nothing": 999} {
		for _, a := range []Signed{{}, wrong, {Cover: right.Cover, Sig: "x"}, {Cover: "x", Sig: right.Sig}, f.address(persistence.KindTrack, mbidA)} {
			for _, ctx := range []context.Context{t.Context(), asAdmin(t)} {
				if got, err := steps(ctx, id, a); got != first || !errors.Is(err, errs.ErrNotFound) {
					t.Errorf("an id %s: read %q, %v; want %q and ErrNotFound", name, got, err, first)
				}
			}
		}
	}
	if got, err := steps(t.Context(), f.ids[release], right); err != nil || !strings.HasPrefix(got, first+", cover") {
		t.Errorf("the right address: read %q, %v", got, err)
	}
}

// An entity hidden since a guest got its address is the same error as a wrong signature, also with the cover stored. The
// admin still gets the cover of the entity itself.
func TestCoverOfSomethingHidden(t *testing.T) {
	for name, tc := range map[string]struct {
		hide  string
		admin map[persistence.Kind]bool // still gets one: a hidden album stands in for nobody (ADR-0012)
	}{
		"the album hidden":    {`UPDATE releases SET visibility = 1`, map[persistence.Kind]bool{persistence.KindRelease: true}},
		"the album excluded":  {`UPDATE releases SET visibility = 2`, map[persistence.Kind]bool{persistence.KindRelease: true}},
		"the artist hidden":   {`UPDATE artists SET visibility = 1`, map[persistence.Kind]bool{persistence.KindRelease: true}},
		"the artist excluded": {`UPDATE artists SET visibility = 2`, map[persistence.Kind]bool{persistence.KindRelease: true}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCoverFixture(t)
			for _, kind := range allKinds {
				if _, err := f.cover(t.Context(), kind, f.address(kind, mbidA)); err != nil {
					t.Fatal(err)
				}
			}
			f.exec(tc.hide)
			for _, kind := range allKinds {
				_, hidden := f.cover(t.Context(), kind, f.address(kind, mbidA))
				_, bad := f.cover(t.Context(), kind, wrong)
				if !errors.Is(hidden, errs.ErrNotFound) || hidden.Error() != bad.Error() {
					t.Errorf("%s, a guest: %v; with a wrong signature %v: want the same ErrNotFound", kind, hidden, bad)
				}
				if _, err := f.cover(asAdmin(t), kind, f.address(kind, mbidA)); (err == nil) != tc.admin[kind] {
					t.Errorf("%s, the admin: %v, want a cover: %v", kind, err, tc.admin[kind])
				}
			}
		})
	}
}

// rewindOpen is the setting guest_rewind with only the kinds a year, a week and all time on or off.
func (f *coverFixture) rewindOpen(year, week, allTime bool) {
	f.t.Helper()
	raw, err := json.Marshal(rewind.Access{Year: rewind.KindAccess{Enabled: year}, Week: rewind.KindAccess{Enabled: week}, AllTime: allTime, SingleDays: true})
	if err != nil {
		f.t.Fatal(err)
	}
	f.exec(`UPDATE settings SET value = '` + string(raw) + `' WHERE key = 'guest_rewind'`)
}

// A guest who may open nothing but Rewind sees its covers (ADR-0034); without any kind of it they see none.
func TestGuestCoverWithRewindOnly(t *testing.T) {
	f := newCoverFixture(t)
	sig := f.address(persistence.KindRelease, mbidA)
	f.exec(`UPDATE settings SET value = '[]' WHERE key = 'guest_timeframes'`)
	for _, c := range []struct{ year, week, allTime bool }{{true, false, false}, {false, true, false}, {false, false, true}} {
		f.rewindOpen(c.year, c.week, c.allTime)
		if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
			t.Errorf("with %+v: %v", c, err)
		}
	}
	f.rewindOpen(false, false, false)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("with nothing open: %v, want ErrNotFound", err)
	}
	f.exec(`UPDATE settings SET value = '{}' WHERE key = 'guest_rewind'`)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err == nil || errors.Is(err, errs.ErrNotFound) {
		t.Errorf("with a damaged setting: %v, want an internal error", err)
	}
}

// While neither a timeframe nor Rewind is open to guests they see no statistics, so no cover either, whatever address they
// kept. The admin does.
func TestCoverWhileGuestsSeeNothing(t *testing.T) {
	f := newCoverFixture(t)
	f.rewindOpen(false, false, false)
	sig := f.address(persistence.KindRelease, mbidA)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
		t.Fatal(err)
	}
	for _, kinds := range []string{`[]`, `null`, `["decade"]`, `["day","week","month","year"]`} {
		f.exec(`UPDATE settings SET value = '` + kinds + `' WHERE key = 'guest_timeframes'`)
		_, closed := f.cover(t.Context(), persistence.KindRelease, sig)
		_, bad := f.cover(t.Context(), persistence.KindRelease, wrong)
		if !errors.Is(closed, errs.ErrNotFound) || closed.Error() != bad.Error() {
			t.Errorf("%s: %v; with a wrong signature %v: want the same ErrNotFound", kinds, closed, bad)
		}
		if _, err := f.cover(asAdmin(t), persistence.KindRelease, sig); err != nil {
			t.Errorf("%s: the admin: %v", kinds, err)
		}
	}
	f.exec(`UPDATE settings SET value = '["all-time"]' WHERE key = 'guest_timeframes'`)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
		t.Errorf("one timeframe is open: %v", err)
	}
	f.exec(`DELETE FROM settings WHERE key = 'guest_timeframes'`)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err == nil || errors.Is(err, errs.ErrNotFound) {
		t.Errorf("without the setting: %v, want an internal error", err)
	}
}

// Only the track is hidden: a guest gets the album's cover and not the track's.
func TestCoverOfAHiddenTrack(t *testing.T) {
	f := newCoverFixture(t)
	f.exec(`UPDATE tracks SET visibility = 1`)
	if _, err := f.cover(t.Context(), persistence.KindTrack, f.address(persistence.KindTrack, mbidA)); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("a guest, the track: %v, want ErrNotFound", err)
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, f.address(persistence.KindRelease, mbidA)); err != nil {
		t.Errorf("a guest, the album: %v", err)
	}
	if _, err := f.cover(asAdmin(t), persistence.KindTrack, f.address(persistence.KindTrack, mbidA)); err != nil {
		t.Errorf("the admin, the track: %v", err)
	}
}

// A changed cover has another address; the old one is gone.
func TestAChangedCoverHasAnotherAddress(t *testing.T) {
	f := newCoverFixture(t)
	old := f.address(persistence.KindRelease, mbidA)
	if _, err := f.cover(t.Context(), persistence.KindRelease, old); err != nil {
		t.Fatal(err)
	}
	f.ingest(heard(100, "A", "T", "R", mbidB)) // the listen was mapped anew
	f.recompute()
	if _, err := f.cover(t.Context(), persistence.KindRelease, old); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("the old address: %v, want ErrNotFound", err)
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, f.address(persistence.KindRelease, mbidB)); err != nil {
		t.Errorf("the new address: %v", err)
	}
}

// SQLite may give a deleted entity's number to a new one: the old address doesn't show the new one's cover.
func TestAReusedNumberHasAnotherAddress(t *testing.T) {
	f := newCoverFixture(t)
	old := f.address(persistence.KindRelease, mbidA)
	f.exec(`DELETE FROM listens`, `DELETE FROM releases`)
	f.ingest(heard(200, "B", "U", "S", mbidB))
	f.recompute()
	var id int64
	if err := f.db.Read.QueryRowContext(t.Context(), `SELECT id FROM releases WHERE title = 'S'`).Scan(&id); err != nil || id != f.ids[persistence.KindRelease] {
		t.Fatalf("the new album has the number %d, %v; the test needs the old one's, %d", id, err, f.ids[persistence.KindRelease])
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, old); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("the old address: %v, want ErrNotFound", err)
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, f.address(persistence.KindRelease, mbidB)); err != nil {
		t.Errorf("the new album's address: %v", err)
	}
}

// Switched off, nothing is sent to the archive and nobody gets a cover, a stored one neither.
func TestCoversSwitchedOff(t *testing.T) {
	f := newCoverFixture(t)
	sig := f.address(persistence.KindRelease, mbidA)
	if err := f.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cover(asAdmin(t), persistence.KindRelease, sig); !errors.Is(err, errs.ErrNotFound) || f.archive.requests() != 0 {
		t.Errorf("switched off: %v after %d requests, want ErrNotFound after none", err, f.archive.requests())
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`true`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
		t.Errorf("switched on again: %v", err)
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cover(asAdmin(t), persistence.KindRelease, sig); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("a stored cover, switched off: %v, want ErrNotFound", err)
	}
}

// A setting or a key that can't be read is an internal error, never a 404 that hides it, and nothing is sent.
func TestCoverWithoutItsSettings(t *testing.T) {
	for _, stmt := range []string{
		`DELETE FROM settings WHERE key = 'cover_art'`, `UPDATE settings SET value = 'null' WHERE key = 'cover_art'`,
		`UPDATE settings SET value = '"yes"' WHERE key = 'cover_art'`, `DELETE FROM settings WHERE key = 'art_key'`,
	} {
		f := newCoverFixture(t)
		sig := f.address(persistence.KindRelease, mbidA)
		f.exec(stmt)
		if _, err := f.cover(asAdmin(t), persistence.KindRelease, sig); err == nil || errors.Is(err, errs.ErrNotFound) || f.archive.requests() != 0 {
			t.Errorf("%s: %v after %d requests, want an internal error after none", stmt, err, f.archive.requests())
		}
	}
}

// Whatever keeps the archive from giving a cover, the caller sees that there is none now.
func TestCoverWhileTheArchiveIsDown(t *testing.T) {
	f := newCoverFixture(t)
	f.archive.answer = func(string, caaclient.Size) ([]byte, error) { return nil, errDown }
	if _, err := f.cover(t.Context(), persistence.KindRelease, f.address(persistence.KindRelease, mbidA)); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("%v, want ErrNotFound", err)
	}
	if strings.Contains(f.log.String(), mbidA) {
		t.Error("the release is in the log")
	}
}

// An MBID in the database that isn't one is no cover: it would be part of a file's name and of the archive's address.
func TestCoverWithABadMBID(t *testing.T) {
	f := newCoverFixture(t)
	bad := "../../../../../../../../../../../etc/p"
	f.exec(`UPDATE release_covers SET mbid = '` + bad + `'`)
	if _, err := f.cover(asAdmin(t), persistence.KindRelease, f.address(persistence.KindRelease, bad)); !errors.Is(err, errs.ErrNotFound) || f.archive.requests() != 0 {
		t.Errorf("%v after %d requests, want ErrNotFound after none", err, f.archive.requests())
	}
}

// Serving a stored cover counts as its last use.
func TestCoverSetsTheFilesTime(t *testing.T) {
	f := newCoverFixture(t)
	sig := f.address(persistence.KindRelease, mbidA)
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.svc.files.dir, coverName(mbidA, caaclient.Small))
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cover(t.Context(), persistence.KindRelease, sig); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || time.Since(fi.ModTime()) > time.Hour {
		t.Errorf("the file's time: %v, %v; want now", fi.ModTime(), err)
	}
}

// Switching covers off counts for the fetches that still wait for their turn too: from then on nothing is sent.
func TestSwitchingOffEndsTheQueue(t *testing.T) {
	f := newCoverFixture(t)
	var ls []listen.Raw
	for i := range 6 {
		ls = append(ls, heard(int64(1000+i), "A", "T", fmt.Sprintf("R%d", i), mbidN(i)))
	}
	f.ingest(ls...)
	f.recompute()
	s, err := f.svc.signer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 6 {
		var id int64
		if err := f.db.Read.QueryRowContext(t.Context(), `SELECT release_id FROM release_covers WHERE mbid = ?`, mbidN(i)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			_, _ = f.svc.Cover(t.Context(), persistence.KindRelease, id, caaclient.Small, s.address(persistence.KindRelease, id, mbidN(i)))
		})
	}
	for queued := 0; queued < 5; time.Sleep(time.Millisecond) { // the first may be done already
		f.svc.fetcher.mu.Lock()
		queued = len(f.svc.fetcher.calls)
		f.svc.fetcher.mu.Unlock()
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	sent := f.archive.requests()
	wg.Wait()
	if got := f.archive.requests(); got != sent {
		t.Errorf("%d requests after covers were switched off, %d before", got, sent)
	}
}
