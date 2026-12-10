package stats_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// A play of a two-artist credit counts for both artists (ADR-0008).
func TestTopArtistsCountsEveryCreditedArtist(t *testing.T) {
	f := newFixture(t)
	f.add(
		with(f.play("2025-01-01 10:00", "", "Duet", ""), "Alpha", "Beta"),
		with(f.play("2025-01-02 10:00", "", "Duet", ""), "Alpha", "Beta"),
		f.play("2025-01-03 10:00", "Alpha", "Solo", ""),
		f.play("2025-01-04 10:00", "Gamma", "Other", ""),
	)
	c, err := f.svc.TopArtists(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Alpha 3", "2 Beta 2", "3 Gamma 1")
	if c.Total != 3 || c.Entries[0].DurationMS != 3*180_000 || !c.Range.All {
		t.Fatalf("total %d, Alpha %d ms, range %+v", c.Total, c.Entries[0].DurationMS, c.Range)
	}
}

// A hidden artist is left out; its listens still count for its co-artist (ADR-0012).
func TestTopArtistsLeavesHiddenArtistsOut(t *testing.T) {
	f := newFixture(t)
	f.add(
		with(f.play("2025-01-01 10:00", "", "Duet", ""), "Alpha", "Beta"),
		f.play("2025-01-02 10:00", "Beta", "Solo", ""),
		f.play("2025-01-02 11:00", "Beta", "Solo", ""),
		f.play("2025-01-03 10:00", "Gamma", "Other", ""),
	)
	f.hide("artists", "Beta")
	c, err := f.svc.TopArtists(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Alpha 1", "1 Gamma 1")
	if c.Total != 2 {
		t.Fatalf("total %d, want 2", c.Total)
	}
}

// Ties share a rank (RANK, not DENSE_RANK) and are ordered by name; excluded listens count nowhere.
func TestTopArtistsTiesAndExcluded(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-01-01 10:00", "Echo", "E1", ""),
		f.play("2025-01-01 11:00", "Echo", "E1", ""),
		f.play("2025-01-01 12:00", "Delta", "D1", ""),
		f.play("2025-01-01 13:00", "Delta", "D1", ""),
		f.play("2025-01-01 14:00", "Foxtrot", "F1", ""),
		f.play("2025-01-01 15:00", "Golf", "Static", ""),
		f.play("2025-01-01 16:00", "Golf", "Static", ""),
		f.play("2025-01-01 17:00", "Golf", "Static", ""),
	)
	f.exclude("Static")
	c, err := f.svc.TopArtists(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Delta 2", "1 Echo 2", "3 Foxtrot 1")
}

// Only the timeframe's listens count.
func TestTopArtistsInRange(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2024-12-31 23:59", "Alpha", "A1", ""),
		f.play("2025-01-01 00:00", "Beta", "B1", "Album"),
		f.play("2025-12-31 23:59", "Beta", "B1", ""),
		f.play("2026-01-01 00:00", "Alpha", "A1", ""),
	)
	c, err := f.svc.TopArtists(admin(t), q(timeframe.Year, "2025"))
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c, "1 Beta 2")
	if timeframe.Date(c.Range.First) != "2025-01-01" || timeframe.Date(c.Range.Last) != "2025-12-31" {
		t.Fatalf("range %+v", c.Range)
	}
}

// Pages: limit and offset slice the ranked list; the total is the whole list's, also past its end.
func TestTopArtistsPages(t *testing.T) {
	f := newFixture(t)
	for i, name := range []string{"A", "B", "C", "D", "E"} {
		for range 5 - i {
			f.add(f.play("2025-01-01 10:00", name, "T", ""))
		}
	}
	for _, c := range []struct {
		limit, offset int
		want          []string
	}{
		{2, 0, []string{"1 A 5", "2 B 4"}},
		{2, 2, []string{"3 C 3", "4 D 2"}},
		{2, 4, []string{"5 E 1"}},
		{2, 5, nil},
		{0, 0, []string{"1 A 5", "2 B 4", "3 C 3", "4 D 2", "5 E 1"}}, // the default limit
	} {
		qq := allTime
		qq.Limit, qq.Offset = c.limit, c.offset
		got, err := f.svc.TopArtists(admin(t), qq)
		if err != nil {
			t.Fatal(err)
		}
		wantEntries(t, got, c.want...)
		if got.Total != 5 {
			t.Fatalf("limit %d offset %d: total %d, want 5", c.limit, c.offset, got.Total)
		}
	}
}

func TestTopArtistsRefusesABadPage(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		q    stats.Query
		want []errs.FieldError
	}{
		{stats.Query{Timeframe: timeframe.AllTime, Limit: stats.MaxLimit + 1}, []errs.FieldError{{Path: "limit", Rule: "maximum"}}},
		{stats.Query{Timeframe: timeframe.AllTime, Limit: -1}, []errs.FieldError{{Path: "limit", Rule: "minimum"}}},
		{stats.Query{Timeframe: timeframe.AllTime, Offset: -1}, []errs.FieldError{{Path: "offset", Rule: "minimum"}}},
		{stats.Query{Timeframe: timeframe.Year}, []errs.FieldError{{Path: "anchor", Rule: "required"}}},
	} {
		_, err := f.svc.TopArtists(admin(t), c.q)
		wantFields(t, err, c.want...)
	}
	if _, err := f.svc.TopArtists(admin(t), stats.Query{Timeframe: timeframe.AllTime, Limit: stats.MaxLimit}); err != nil {
		t.Fatal(err)
	}
}

// Before setup there is no account and no listens: an empty chart.
func TestTopArtistsBeforeSetup(t *testing.T) {
	f := newFixtureIn(t, "UTC", false)
	c, err := f.svc.TopArtists(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantEntries(t, c)
	if c.Total != 0 || c.Entries == nil {
		t.Fatalf("%+v", c)
	}
}
