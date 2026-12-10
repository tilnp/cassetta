package stats_test

import "testing"

// A song's single and album versions, and its remaster, are one track (ADR-0009, ADR-0010).
func TestTopTracksOneSongAcrossReleases(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-01-01 10:00", "Alpha", "Song", "Song (Single)"),
		f.play("2025-01-02 10:00", "Alpha", "Song", "The Album"),
		f.play("2025-01-03 10:00", "Alpha", "Song (Remastered 2011)", "The Album (Deluxe Edition)"),
		f.play("2025-01-04 10:00", "Alpha", "Other", "The Album"),
		f.play("2025-01-05 10:00", "Beta", "Song", ""), // another artist's song of that name
	)
	c, err := f.svc.TopTracks(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Alpha/Song 3", "2 Alpha/Other 1", "2 Beta/Song 1")
	if c.Total != 3 || c.Entries[0].ArtistID == 0 || c.Entries[0].DurationMS != 3*180_000 {
		t.Fatalf("%+v", c)
	}
}

// A hidden track and the tracks of a hidden artist are left out; ties share a rank; excluded listens count nowhere.
func TestTopTracksLeavesHiddenOut(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-01-01 10:00", "Alpha", "Kept", ""),
		f.play("2025-01-01 11:00", "Alpha", "Kept", ""),
		f.play("2025-01-01 12:00", "Alpha", "Guilty", ""),
		f.play("2025-01-01 13:00", "Alpha", "Guilty", ""),
		f.play("2025-01-01 14:00", "Alpha", "Guilty", ""),
		f.play("2025-01-01 15:00", "Beta", "Hidden By Artist", ""),
		f.play("2025-01-01 16:00", "Gamma", "Also", ""),
		f.play("2025-01-01 17:00", "Gamma", "Also", ""),
		f.play("2025-01-01 18:00", "Gamma", "Noise", ""),
	)
	f.hide("tracks", "Guilty")
	f.hide("artists", "Beta")
	f.exclude("Noise")
	c, err := f.svc.TopTracks(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Gamma/Also 2", "1 Alpha/Kept 2")
	// The hidden track's plays still count for its artist.
	a, err := f.svc.TopArtists(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, a, "1 Alpha 5", "2 Gamma 2")
	// A page past the end keeps the chart's length, which leaves out the same entries.
	past := allTime
	past.Limit, past.Offset = 1, 10
	if c, err := f.svc.TopTracks(admin(t), past); err != nil || len(c.Entries) != 0 || c.Total != 2 {
		t.Fatalf("past the end: %+v, %v", c, err)
	}
}
