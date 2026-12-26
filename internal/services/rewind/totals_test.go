package rewind_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

func TestMainCard(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-03-01 10:00", "Alpha", "One", "LP"),
		f.play("2025-03-01 11:00", "Alpha", "Two", ""),
		with(f.play("2025-03-31 23:59", "", "Three", "EP"), "Beta", "Hush"),
		f.play("2025-04-01 00:00", "Gamma", "Four", "LP"),
		f.play("2025-03-05 10:00", "Alpha", "Gone", "LP"),
	)
	f.excludeGone()
	f.hide("artists", "Hush")
	f.hide("releases", "EP")
	f.guests(everything)
	want := rewind.Main{Plays: 3, DurationMS: 540_000, DaysActive: 2, Artists: 3, Releases: 2, Tracks: 3}
	if got := f.open(admin(t), "2025-03").Main; !reflect.DeepEqual(got, want) {
		t.Errorf("admin: %+v, want %+v", got, want)
	}
	want.Artists, want.Releases = 2, 1 // the hidden ones' plays still count
	if got := f.open(t.Context(), "2025-03").Main; !reflect.DeepEqual(got, want) {
		t.Errorf("guest: %+v, want %+v", got, want)
	}
}

// change is a card's changes as "plays,time,days,artists,albums,tracks", "-" for none.
func change(c *rewind.Change) string {
	if c == nil {
		return "none"
	}
	var out []string
	for _, n := range []*int64{c.Plays, c.DurationMS, c.DaysActive, c.Artists, c.Releases, c.Tracks} {
		if n == nil {
			out = append(out, "-")
		} else {
			out = append(out, fmt.Sprintf("%+d", *n))
		}
	}
	same := ""
	if c.SameDays {
		same = " same days"
	}
	return fmt.Sprintf("%s%s: %s", c.With, same, strings.Join(out, ","))
}

// ADR-0033: no ± % for all time, when the listens don't reach back to the previous period's first day, or when nothing was
// heard on its days; a number that was 0 there has none.
func TestMainCardChange(t *testing.T) {
	for _, tc := range []struct {
		name    string
		listens []string // "time artist release"
		now     string   // "" for 2025-12-31
		address string
		want    string
	}{
		{"a past year", []string{"2023-01-01 10:00 A L", "2023-12-31 10:00 B L", "2024-05-01 10:00 A L"}, "", "2024", "2023: -50,-50,-50,-50,-50,-50"},
		{"the history starts on the first day", []string{"2023-01-01 23:59 A L", "2024-05-01 10:00 A L"}, "", "2024", "2023: +0,+0,+0,+0,+0,+0"},
		{"a day later", []string{"2023-01-02 00:00 A L", "2024-05-01 10:00 A L"}, "", "2024", "none"},
		{"all time", []string{"2023-01-01 10:00 A L", "2024-05-01 10:00 A L"}, "", "all", "none"},
		{"nothing heard then", []string{"2022-01-01 10:00 A L", "2024-05-01 10:00 A L"}, "", "2024", "none"},
		{"a number that was 0", []string{"2023-01-01 10:00 A -", "2024-05-01 10:00 A L"}, "", "2024", "2023: +0,+0,+0,+0,-,+0"},
		{"thirds are rounded", []string{"2023-01-01 10:00 A L", "2023-01-01 11:00 A L", "2023-01-01 12:00 A L", "2024-05-01 10:00 A L"}, "", "2024", "2023: -67,-67,+0,+0,+0,-67"},
		// A preview: today, 25 December, counts on both sides.
		{"a preview", []string{"2024-01-01 10:00 A L", "2024-12-25 23:59 A L", "2024-12-26 00:00 A L", "2025-06-15 10:00 A L"}, "2025-12-25 14:00", "2025", "2024 same days: -50,-50,-50,+0,+0,-50"},
		{"nothing yet", []string{"2024-01-01 10:00 A L"}, "2025-12-25 14:00", "2025", "2024 same days: -100,-100,-100,-100,-100,-100"},
		{"a year before its preview", []string{"2024-01-01 10:00 A L", "2025-01-01 10:00 A L"}, "2025-12-24 23:59", "2025", "none"},
		{"a running month", []string{"2025-11-01 10:00 A L", "2025-12-01 10:00 A L"}, "", "2025-12", "none"},
		{"a running week", []string{"2025-12-22 10:00 A L", "2025-12-29 10:00 A L"}, "", "2026-W01", "none"},
		{"a month that is over, with the whole month before", []string{"2025-10-01 10:00 A L", "2025-10-31 10:00 A L", "2025-11-01 10:00 A L"}, "", "2025-11", "2025-10: -50,-50,-50,+0,+0,-50"},
		{"a period that hasn't begun", []string{"2024-01-01 10:00 A L"}, "", "2026", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.now != "" {
				f.now = f.at(tc.now)
			}
			for i, l := range tc.listens {
				w := strings.Fields(l)
				f.add(f.play(w[0]+" "+w[1], w[2], fmt.Sprint("Song ", i), strings.TrimPrefix(w[3], "-")))
			}
			if got := change(f.open(admin(t), tc.address).Main.Change); got != tc.want {
				t.Errorf("%s, want %s", got, tc.want)
			}
		})
	}
}

// A year's preview is of the day: without any new listen it is another one the next day, and on 1 January the year is final.
func TestThePreviewChangesFromDayToDay(t *testing.T) {
	f := newFixture(t)
	f.guests(everything)
	f.add(f.play("2024-01-01 10:00", "A", "1", "L"), f.play("2024-12-25 10:00", "A", "2", "L"), f.play("2024-12-26 10:00", "A", "3", "L"),
		f.play("2024-12-31 10:00", "A", "4", "L"), f.play("2025-02-01 10:00", "A", "5", "L"))
	for _, day := range []struct{ now, until, want string }{
		{"2025-12-24 23:59", "", "none"},
		{"2025-12-25 00:00", "2025-12-25", "2024 same days: -50,-50,-50,+0,+0,-50"},
		{"2025-12-25 23:59", "2025-12-25", "2024 same days: -50,-50,-50,+0,+0,-50"},
		{"2025-12-26 00:00", "2025-12-26", "2024 same days: -67,-67,-67,+0,+0,-67"},
		{"2025-12-31 23:59", "2025-12-31", "2024 same days: -75,-75,-75,+0,+0,-75"},
		{"2026-01-01 00:00", "", "2024: -75,-75,-75,+0,+0,-75"},
	} {
		f.now = f.at(day.now)
		got := f.open(admin(t), "2025")
		until := ""
		if got.Until != nil {
			until = timeframe.Date(*got.Until)
		}
		if change(got.Main.Change) != day.want || until != day.until {
			t.Errorf("%s: %s, until %q; want %s, until %q", day.now, change(got.Main.Change), until, day.want, day.until)
		}
	}
}

// What isn't available has no numbers, not even for the admin: a running week and month, and a year before its preview.
func TestARunningPeriodIsEmpty(t *testing.T) {
	f := newFixture(t)
	f.now = f.at("2025-06-15 14:00")
	f.add(f.play("2025-06-14 10:00", "A", "1", "L"))
	for _, address := range []string{"2025", "2025-06", "2025-W24"} {
		p, err := domain.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.open(admin(t), address); !reflect.DeepEqual(got, rewind.Rewind{Period: p}) {
			t.Errorf("%s: %+v", address, got)
		}
		f.guests(everything)
		if _, err := f.svc.Period(t.Context(), p); !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("a guest, %s: %v", address, err)
		}
	}
}

// A preview and all time end with today: a listen dated in the future isn't in them.
func TestPeriodEndsToday(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-12-25 23:59", "A", "1", "L"), f.play("2025-12-26 00:00", "A", "2", "L"))
	for now, want := range map[string]int64{"2025-12-25 14:00": 1, "2025-12-26 14:00": 2} {
		f.now = f.at(now)
		for _, address := range []string{"2025", "all"} {
			if got := f.open(admin(t), address).Main.Plays; got != want {
				t.Errorf("%s: %s: %d plays, want %d", now, address, got, want)
			}
		}
	}
}

func TestRewindWithoutListens(t *testing.T) {
	for name, f := range map[string]*fixture{"before setup": newFixtureWithoutAccount(t), "an empty account": newFixture(t)} {
		for _, address := range []string{"2025", "2024-02", "2025-W01", "all", "2030"} {
			got := f.open(admin(t), address)
			p, _ := domain.Parse(address)
			want := rewind.Rewind{Period: p}
			if address == "2025" { // a preview all the same
				want.Until = new(timeframe.DayOf(time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC).Unix()))
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s: %+v", name, address, got)
			}
		}
	}
}

func TestRewindIsAuthorizedFirst(t *testing.T) {
	f := newFixture(t)
	f.guests(domain.Access{Year: domain.KindAccess{Enabled: true}})
	f.open(t.Context(), "2025")
	p, _ := domain.Parse("2024")
	if _, err := f.svc.Period(t.Context(), p); !errors.Is(err, errs.ErrForbidden) {
		t.Errorf("a closed year: %v", err)
	}
	_ = f.db.Close()
	if _, err := f.svc.Period(admin(t), p); err == nil {
		t.Error("no error from a closed database")
	}
}

// moving writes to the database whenever a history was read, up to a number of times.
type moving struct {
	rewind.Store
	f     *fixture
	left  int
	scans int
}

func (m *moving) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	m.scans++
	if err := m.Store.RewindSnapshot(ctx, fn); err != nil {
		return err
	}
	if m.left > 0 {
		m.left--
		m.f.add(m.f.play("2025-02-01 10:00", "A", fmt.Sprint(m.left), "L"))
	}
	return nil
}

// A period is never put together from the history of other data: when listens arrive between the two, both are read again,
// in the end from one snapshot.
func TestPeriodAndHistoryAreOfOneGeneration(t *testing.T) {
	for writes, want := range map[int]int{0: 2, 1: 3, 2: 5, 3: 7, 4: 8} {
		f := newFixture(t)
		f.add(f.play("2025-01-01 10:00", "A", "first", "L"))
		m := &moving{Store: f.store, f: f, left: writes}
		f.serve(m)
		if got := f.open(admin(t), "2025").Main.Plays; got != int64(1+writes) {
			t.Errorf("%d writes: %d plays, want %d", writes, got, 1+writes)
		}
		if m.scans != want {
			t.Errorf("%d writes: %d snapshots, want %d", writes, m.scans, want)
		}
	}
}

// A period is computed once until the statistics change; the history serves every period.
func TestRewindIsKept(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "A", "1", "L"))
	m := &moving{Store: f.store, f: f}
	f.serve(m)
	f.guests(everything)
	for _, step := range []struct {
		what string
		do   func()
		want int
	}{
		{"the first", func() { f.open(admin(t), "2025") }, 2},
		{"again, for a guest too", func() { f.open(admin(t), "2025"); f.open(t.Context(), "2025") }, 0},
		{"another period", func() { f.open(admin(t), "2025-01") }, 1},
		{"after a write", func() { f.add(f.play("2025-01-02 10:00", "A", "2", "L")); f.open(admin(t), "2025") }, 2},
		{"tomorrow", func() { f.now = f.now.Add(24 * time.Hour); f.open(admin(t), "2025") }, 1},
	} {
		m.scans = 0
		if step.do(); m.scans != step.want {
			t.Errorf("%s: %d snapshots, want %d", step.what, m.scans, step.want)
		}
	}
}

// A period in which nothing was heard, nor in the one it is compared with, needs no computation of its own: the history says so.
func TestAnEmptyPeriodIsNotComputed(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2023-01-01 10:00", "A", "1", "L"), f.play("2025-02-01 10:00", "A", "2", "L"))
	m := &moving{Store: f.store, f: f}
	f.serve(m)
	f.open(admin(t), "all")
	m.scans = 0
	for _, address := range []string{"0100", "2022", "2022-12", "2023-03", "2025-W10", "2025-11"} {
		p, err := domain.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.open(admin(t), address); !reflect.DeepEqual(got, rewind.Rewind{Period: p}) || m.scans != 0 {
			t.Errorf("%s: %d snapshots, %+v", address, m.scans, got)
		}
	}
	if got := change(f.open(admin(t), "2024").Main.Change); got != "2023: -100,-100,-100,-100,-100,-100" || m.scans != 1 {
		t.Errorf("nothing heard after a year with a listen: %s, %d snapshots", got, m.scans)
	}
}
