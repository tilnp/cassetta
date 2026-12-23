package stats_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// credits renders each chart entry's credit as "title: A, B", a hidden artist marked "A, B*".
func credits(c stats.Chart) []string {
	out := []string{}
	for _, e := range c.Entries {
		names := make([]string, len(e.Credit))
		for i, a := range e.Credit {
			names[i] = a.Name
			if a.Hidden {
				names[i] += "*"
			}
			if a.ID == 0 {
				names[i] += "?" // every credited artist has an id
			}
		}
		out = append(out, e.Name+": "+strings.Join(names, ", "))
	}
	return out
}

func wantCredits(t *testing.T, c stats.Chart, want ...string) {
	t.Helper()
	if got := credits(c); !slices.Equal(got, want) {
		t.Fatalf("credits = %q, want %q", got, want)
	}
}

// A track entry shows its credit with the most counted plays in the range (ADR-0012 amendment, question 30): a tie
// takes the credit heard first; excluded listens don't vote.
func TestTopTracksCredit(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-02-01 10:00", "Visible", "Song", ""),
		with(f.play("2025-03-01 10:00", "Visible", "Song", ""), "Visible", "Hidden"),
		with(f.play("2025-03-02 10:00", "Visible", "Song", ""), "Visible", "Hidden"),
		// A tie: "Visible" was heard first, so it wins over "Visible, Other".
		f.play("2025-03-03 10:00", "Visible", "Tied", ""),
		with(f.play("2025-03-04 10:00", "Visible", "Tied", ""), "Visible", "Other"),
		// A tie the other way round: "Gamma, Delta" was heard before "Gamma".
		with(f.play("2025-03-05 10:00", "Gamma", "Reversed", ""), "Gamma", "Delta"),
		f.play("2025-03-06 10:00", "Gamma", "Reversed", ""),
		// Excluded listens don't vote: two excluded plays as "Visible, Other" lose to one counted "Visible".
		f.play("2025-03-07 10:00", "Visible", "Voted", ""),
		with(f.play("2025-03-08 10:00", "Visible", "Voted", ""), "Visible", "Other"),
		with(f.play("2025-03-09 10:00", "Visible", "Voted", ""), "Visible", "Other"),
	)
	f.exec("UPDATE listens SET excluded = 1 WHERE track_name = 'Voted' AND artist_name = 'Visible & Other'")
	f.hide("artists", "Hidden")

	c, err := f.svc.TopTracks(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantCredits(t, c, "Song: Visible, Hidden*", "Reversed: Gamma, Delta", "Tied: Visible", "Voted: Visible")

	// The range decides: February's plays of Song are all "Visible".
	feb, err := f.svc.TopTracks(admin(t), q(timeframe.Month, "2025-02"))
	if err != nil {
		t.Fatal(err)
	}
	wantCredits(t, feb, "Song: Visible")

	// A page keeps each entry's credit.
	p := allTime
	p.Limit, p.Offset = 1, 1
	page, err := f.svc.TopTracks(admin(t), p)
	if err != nil {
		t.Fatal(err)
	}
	wantCredits(t, page, "Reversed: Gamma, Delta")
}

// A guest never sees a hidden artist in a credit, so a charted collaboration doesn't reveal a hidden co-artist; the
// admin sees every credited artist. The cached entry serves both and is never changed (ADR-0012 amendment).
func TestTopTracksCreditForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(
		with(f.play("2025-03-01 10:00", "Visible", "Song", ""), "Visible", "Hidden"),
		with(f.play("2025-03-02 10:00", "Hidden", "Own", ""), "Hidden"),
	)
	f.hide("artists", "Hidden")
	for i, role := range []string{"guest", "admin", "guest"} {
		ctx, want := t.Context(), []string{"Song: Visible"} // no role is a guest
		if role == "admin" {
			ctx, want = admin(t), []string{"Song: Visible, Hidden*"}
		}
		c, err := f.svc.TopTracks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if got := credits(c); !slices.Equal(got, want) {
			t.Fatalf("read %d (%s): credits = %q, want %q", i, role, got, want)
		}
	}
}

// The white space after a separator can be any, with invisible characters before it: the artists are two either way, so a
// guest sees the name of neither the hidden one nor the two together.
func TestTopTracksCreditSplitAtAnyWhiteSpace(t *testing.T) {
	for _, sep := range []string{",\u00a0", ",\u200b ", ",\t"} {
		f := newFixture(t)
		f.add(f.play("2025-03-01 10:00", "Visible"+sep+"Hidden", "Song", ""))
		f.hide("artists", "Hidden")
		c, err := f.svc.TopTracks(t.Context(), allTime)
		if err != nil {
			t.Fatal(err)
		}
		if got := credits(c); !slices.Equal(got, []string{"Song: Visible"}) {
			t.Errorf("separator %q: credits = %q, want only Visible", sep, got)
		}
	}
}

// A guest's track titles leave out their feat. parts (keys.WithoutFeats), so a title doesn't name a hidden artist
// either; the credit names the featured artists a guest may see. The admin sees the title as stored.
func TestTopTracksTitleForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-03-01 10:00", "Visible", "Song (feat. Hidden)", ""),
		f.play("2025-03-02 10:00", "Visible", "Duet (feat. Shown)", ""),
	)
	f.hide("artists", "Hidden")
	for i, role := range []string{"guest", "admin", "guest"} {
		ctx, want := t.Context(), []string{"Duet: Visible, Shown", "Song: Visible"}
		if role == "admin" {
			ctx, want = admin(t), []string{"Duet (feat. Shown): Visible, Shown", "Song (feat. Hidden): Visible, Hidden*"}
		}
		c, err := f.svc.TopTracks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if got := credits(c); !slices.Equal(got, want) {
			t.Fatalf("read %d (%s): credits = %q, want %q", i, role, got, want)
		}
	}
}

// A release title's feat. part is a credit string too: a guest's top releases leave it out, the admin's keep it.
func TestTopReleasesTitleForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-03-01 10:00", "Visible", "Song", "Song (feat. Hidden) - Single"))
	f.hide("artists", "Hidden")
	for i, role := range []string{"guest", "admin", "guest"} {
		ctx, want := t.Context(), "Song - Single"
		if role == "admin" {
			ctx, want = admin(t), "Song (feat. Hidden) - Single"
		}
		c, err := f.svc.TopReleases(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Entries) != 1 || c.Entries[0].Name != want {
			t.Fatalf("read %d (%s): %+v, want %q", i, role, c.Entries, want)
		}
	}
}

// A title that is only feat. parts would be empty for a guest: it shows as "Untitled track" ("Untitled release"),
// never as stored, which names the featured artist (question 31). The admin sees the title as stored.
func TestUntitledForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-03-01 10:00", "Visible", "(feat. Hidden)", "(feat. Hidden)"),
		f.play("2025-03-01 10:05", "Visible", "(feat. Hidden)", "(feat. Hidden)"),
		f.play("2025-03-02 10:00", "Visible", "Song", "Album"),
	)
	f.hide("artists", "Hidden")
	for i, role := range []string{"guest", "admin", "guest"} {
		ctx, wantTrack, wantRelease := t.Context(), "Untitled track", "Untitled release"
		if role == "admin" {
			ctx, wantTrack, wantRelease = admin(t), "(feat. Hidden)", "(feat. Hidden)"
		}
		tracks, err := f.svc.TopTracks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks.Entries) != 2 || tracks.Entries[0].Name != wantTrack || tracks.Entries[1].Name != "Song" {
			t.Fatalf("read %d (%s): tracks %+v, want %q first", i, role, tracks.Entries, wantTrack)
		}
		releases, err := f.svc.TopReleases(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(releases.Entries) != 2 || releases.Entries[0].Name != wantRelease || releases.Entries[1].Name != "Album" {
			t.Fatalf("read %d (%s): releases %+v, want %q first", i, role, releases.Entries, wantRelease)
		}
	}
}

// A title that starts with an unbracketed "feat." or "featuring" part shows a guest without it (question 32), so
// "feat. Hidden" is "Untitled track" ("Untitled release"); "Ft. Lauderdale" stays a title. The admin sees them as
// stored.
func TestLeadingFeatForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-03-01 10:00", "Visible", "feat. Hidden", "Featuring Hidden"),
		f.play("2025-03-01 10:05", "Visible", "feat. Hidden", "Featuring Hidden"),
		f.play("2025-03-02 10:00", "Visible", "Ft. Lauderdale", "Album"),
		f.play("2025-03-03 10:00", "Hidden", "Own", ""), // the artist exists, and is hidden
	)
	f.hide("artists", "Hidden")
	for i, role := range []string{"guest", "admin", "guest"} {
		ctx, wantTrack, wantRelease := t.Context(), "Untitled track", "Untitled release"
		if role == "admin" {
			ctx, wantTrack, wantRelease = admin(t), "feat. Hidden", "Featuring Hidden"
		}
		tracks, err := f.svc.TopTracks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks.Entries) != 2 || tracks.Entries[0].Name != wantTrack ||
			tracks.Entries[1].Name != "Ft. Lauderdale" {
			t.Fatalf("read %d (%s): tracks %+v, want %q first", i, role, tracks.Entries, wantTrack)
		}
		releases, err := f.svc.TopReleases(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(releases.Entries) != 2 || releases.Entries[0].Name != wantRelease {
			t.Fatalf("read %d (%s): releases %+v, want %q first", i, role, releases.Entries, wantRelease)
		}
	}
}

// A credit tie is decided without ids, which a rebuild doesn't keep (ADR-0028): the credit heard first in the
// timeframe wins, then the credit's identity in byte order (raw name first).
func TestTopTracksCreditTieWithoutIDs(t *testing.T) {
	f := newFixture(t)
	// Ingested in this order, so "Visible & Later" has the lower credit id but was heard after "Visible".
	f.add(with(f.play("2025-03-02 10:00", "Visible", "Heard", ""), "Visible", "Later"))
	f.add(f.play("2025-03-01 10:00", "Visible", "Heard", ""))
	// The same local second: "Gamma & Delta" was created first, but "Gamma" sorts before it.
	same := f.at("2025-03-03 10:00")
	f.add(with(f.playAt(same, "Gamma", "Same", ""), "Gamma", "Delta"))
	f.add(f.playAt(same, "Gamma", "Same", ""))
	c, err := f.svc.TopTracks(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantCredits(t, c, "Heard: Visible", "Same: Gamma")
}

// The feat. forms of the A5 review (iteration 1): with the featured artist hidden, a guest's top tracks and releases
// name it nowhere, in a title or a credit; the admin's credit it on every track (ADR-0010 and ADR-0012, amendments
// of 2026-12-20).
var hiddenFeatForms = []string{
	"One （feat. Hidden）",
	"Two ( feat. Hidden )",
	"Three (feat. Hidden",
	"Four (Remix feat. Hidden)",
	"Five (Mix (feat. Hidden))",
	"Six feat.Hidden",
	"Seven (feat. Other)feat. Hidden",
	"Eight feat. (Hidden)",
}

func TestFeatFormsNeverNameAHiddenArtistToGuests(t *testing.T) {
	f := newFixture(t)
	ls := []listen.Raw{f.play("2025-03-01 09:00", "Hidden", "Own", "")} // the artist's own track, filed under it
	for i, title := range hiddenFeatForms {
		ls = append(ls, f.play(fmt.Sprintf("2025-03-02 10:%02d", i), "Visible", title, title))
	}
	f.add(ls...)
	f.hide("artists", "Hidden")
	names := func(c stats.Chart) []string {
		var out []string
		for _, e := range c.Entries {
			out = append(out, e.Name, e.ArtistName)
			for _, a := range e.Credit {
				out = append(out, a.Name)
			}
		}
		return out
	}
	for _, role := range []string{"guest", "admin"} {
		ctx := t.Context()
		if role == "admin" {
			ctx = admin(t)
		}
		tracks, err := f.svc.TopTracks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		releases, err := f.svc.TopReleases(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks.Entries) != len(hiddenFeatForms) || len(releases.Entries) != len(hiddenFeatForms) {
			t.Fatalf("%s: %d tracks, %d releases, want %d each", role, len(tracks.Entries), len(releases.Entries),
				len(hiddenFeatForms))
		}
		if role == "guest" {
			for _, n := range append(names(tracks), names(releases)...) {
				if strings.Contains(n, "Hidden") {
					t.Errorf("a guest sees %q", n)
				}
			}
			continue
		}
		for _, e := range tracks.Entries {
			if !slices.ContainsFunc(e.Credit, func(a persistence.CreditedArtist) bool { return a.Name == "Hidden" && a.Hidden }) {
				t.Errorf("the admin's %q credits %+v, want Hidden among them", e.Name, e.Credit)
			}
		}
	}
}

// An artist name with a feat. part is two artists (ADR-0008 amendment of 2026-12-20, area A11): with the featured one
// hidden, a guest sees it in none of the three top lists; the main artist stays charted, and the admin's track
// credit keeps the hidden one.
func TestArtistNameFeatNeverNamesAHiddenArtistToGuests(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-03-01 10:00", "Alpha (feat. Hush)", "Song", "Album"),
		f.play("2025-03-01 10:05", "Alpha [feat. Hush]", "Song", "Album"),
		f.play("2025-03-02 10:00", "Hush", "Own", "Own Album"),
	)
	f.hide("artists", "Hush")
	for _, role := range []string{"guest", "admin"} {
		ctx := t.Context()
		if role == "admin" {
			ctx = admin(t)
		}
		var seen []string
		for _, top := range []func(context.Context, stats.Query) (stats.Chart, error){
			f.svc.TopArtists, f.svc.TopTracks, f.svc.TopReleases,
		} {
			c, err := top(ctx, allTime)
			if err != nil {
				t.Fatal(err)
			}
			seen = append(seen, credits(c)...)
			seen = append(seen, entries(c)...)
		}
		want := []string{"Alpha: ", "1 Alpha 2", "Song: Alpha", "1 Alpha/Song 2", "Album: ", "1 Alpha/Album 2"}
		if role == "admin" {
			want[2] = "Song: Alpha, Hush*"
		}
		if !slices.Equal(seen, want) {
			t.Errorf("%s sees %q, want %q", role, seen, want)
		}
	}
}
