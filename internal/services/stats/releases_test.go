package stats_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// on files a listen under a release by its album artist (release_artist_name, ADR-0009).
func on(l listen.Raw, release, albumArtist string) listen.Raw {
	l.ReleaseName, l.ReleaseArtistName = release, albumArtist
	return l
}

// Listens without a release don't count; a compilation's tracks by several artists are one release (ADR-0009).
func TestTopReleases(t *testing.T) {
	f := newFixture(t)
	f.add(
		on(f.play("2025-01-01 10:00", "Alpha", "One", ""), "Mix", "Various Artists"),
		on(f.play("2025-01-01 11:00", "Beta", "Two", ""), "Mix", "Various Artists"),
		on(f.play("2025-01-01 12:00", "Gamma", "Three", ""), "Mix", "Various Artists"),
		f.play("2025-01-01 13:00", "Alpha", "Single", "Alpha Album"),
		f.play("2025-01-01 14:00", "Alpha", "Single", "Alpha Album"),
		f.play("2025-01-01 15:00", "Alpha", "Loose", ""),
		f.play("2025-01-01 16:00", "Alpha", "Loose", ""),
		f.play("2025-01-01 17:00", "Alpha", "Loose", ""),
		f.play("2025-01-01 18:00", "Alpha", "Loose", ""),
	)
	f.exec("UPDATE releases SET is_compilation = 1 WHERE title = 'Mix'")
	c, err := f.svc.TopReleases(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Various Artists/Mix 3", "2 Alpha/Alpha Album 2")
	if !c.Entries[0].Compilation || c.Entries[1].Compilation || c.Total != 2 {
		t.Fatalf("%+v", c)
	}
}

// A hidden release and the releases of a hidden album artist are left out; ties share a rank.
func TestTopReleasesLeavesHiddenOut(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-01-01 10:00", "Alpha", "A1", "Shown"),
		f.play("2025-01-01 11:00", "Gamma", "G1", "Also Shown"),
		f.play("2025-01-01 12:00", "Alpha", "A2", "Guilty"),
		f.play("2025-01-01 13:00", "Alpha", "A2", "Guilty"),
		on(f.play("2025-01-01 14:00", "Gamma", "G2", ""), "Theirs", "Beta"),
		on(f.play("2025-01-01 15:00", "Gamma", "G2", ""), "Theirs", "Beta"),
	)
	f.hide("releases", "Guilty")
	f.hide("artists", "Beta")
	c, err := f.svc.TopReleases(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Gamma/Also Shown 1", "1 Alpha/Shown 1")
	past := allTime
	past.Limit, past.Offset = 1, 10
	if c, err := f.svc.TopReleases(admin(t), past); err != nil || len(c.Entries) != 0 || c.Total != 2 {
		t.Fatalf("past the end: %+v, %v", c, err)
	}
}
