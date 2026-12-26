package rewind_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

// covers gives a cover to the first n albums called "Album N".
func (f *fixture) covers(n int) {
	f.t.Helper()
	f.change("DELETE FROM release_covers")
	for i := range n {
		f.change(fmt.Sprintf("INSERT INTO release_covers (release_id, mbid) SELECT id, '%08d-0000-4000-8000-000000000000' FROM releases WHERE title LIKE 'Album %02d%%'", i, i))
	}
}

func TestCoverWall(t *testing.T) {
	f := newFixture(t)
	for i := range 21 { // Album 00 the most played
		title := fmt.Sprintf("Album %02d", i)
		if i == 1 {
			title += " (feat. Hush)"
		}
		f.add(f.times(30-i, f.play(fmt.Sprintf("2025-03-%02d 10:00", i+1), fmt.Sprint("Artist ", i), "Song", title))...)
	}
	f.add(f.times(40, f.play("2025-03-30 10:00", "Zed", "Song", "No cover"))...)
	f.guests(everything)
	showMore := func(on bool) {
		if err := f.store.SetSetting(t.Context(), persistence.SettingGuestShowMore, json.RawMessage(fmt.Sprint(on))); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ covers, admin, guest, more int }{
		{8, 0, 0, 0}, {9, 9, 9, 9}, {12, 12, 9, 12}, {21, 18, 9, 18},
	} {
		f.covers(tc.covers)
		showMore(false)
		admins, guests := f.open(admin(t), "2025-03").CoverWall, f.open(t.Context(), "2025-03").CoverWall
		showMore(true)
		more := f.open(t.Context(), "2025-03").CoverWall
		if len(admins) != tc.admin || len(guests) != tc.guest || len(more) != tc.more {
			t.Errorf("%d covers: %d, a guest %d, with show more %d; want %+v", tc.covers, len(admins), len(guests), len(more), tc)
		}
		if tc.covers >= 9 && (admins[0].Name != "Album 00" || admins[1].Name != "Album 01 (feat. Hush)" || guests[1].Name != "Album 01") {
			t.Errorf("%d covers: %q; a guest %q", tc.covers, names(admins[:2]), names(guests[:2]))
		}
	}
	f.hide("releases", "Album 00")
	if got := f.open(admin(t), "2025-03").CoverWall[0].Name; got != "Album 01 (feat. Hush)" {
		t.Errorf("with the first one hidden: %s", got)
	}
}

// Covers are looked for far down: many albums don't have one.
func TestCoverWallBelowManyAlbumsWithoutACover(t *testing.T) {
	f := newFixture(t)
	for i := range 60 {
		f.add(f.times(2, f.play("2025-03-01 10:00", "Alpha", "Song", fmt.Sprintf("Bare %02d", i)))...)
	}
	for i := range 9 {
		f.add(f.play("2025-03-02 10:00", "Alpha", "Song", fmt.Sprintf("Album %02d", i)))
	}
	f.covers(9)
	got := f.open(admin(t), "2025-03")
	if len(got.CoverWall) != 9 || len(got.TopReleases) != 5 || got.TopReleases[0].Name != "Bare 00" {
		t.Errorf("%d covers; the top albums: %q", len(got.CoverWall), names(got.TopReleases))
	}
}
