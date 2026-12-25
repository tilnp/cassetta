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
	f.exclude("Gone")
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
		now     string   // "" for 2025-06-15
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
		// Today, 15 June, counts on both sides.
		{"the current year", []string{"2024-01-01 10:00 A L", "2024-06-15 23:59 A L", "2024-06-16 00:00 A L", "2025-06-15 10:00 A L"}, "", "2025", "2024 same days: -50,-50,-50,+0,+0,-50"},
		{"the current month", []string{"2025-05-01 10:00 A L", "2025-05-15 10:00 A L", "2025-05-16 10:00 A L", "2025-06-01 10:00 A L"}, "", "2025-06", "2025-05 same days: -50,-50,-50,+0,+0,-50"},
		{"the current week on its last day", []string{"2025-06-02 10:00 A L", "2025-06-08 10:00 A L", "2025-06-15 10:00 A L"}, "", "2025-W24", "2025-W23 same days: -50,-50,-50,+0,+0,-50"},
		{"nothing yet", []string{"2024-01-01 10:00 A L"}, "", "2025", "2024 same days: -100,-100,-100,-100,-100,-100"},
		{"a period that hasn't begun", []string{"2024-01-01 10:00 A L"}, "", "2026", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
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

// What was computed on one day isn't used on another: on February's last day January counts up to the 28th, a day later all of
// it. And on 1 January the year, the month and the week begin together.
func TestChangeFromDayToDay(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "A", "1", "L"), f.play("2025-01-31 10:00", "A", "2", "L"), f.play("2025-02-01 10:00", "A", "3", "L"))
	f.now = f.at("2025-02-28 12:00")
	if got := change(f.open(admin(t), "2025-02").Main.Change); got != "2025-01 same days: +0,+0,+0,+0,+0,+0" {
		t.Errorf("on the 28th: %s", got)
	}
	f.now = f.at("2025-03-01 12:00")
	if got := change(f.open(admin(t), "2025-02").Main.Change); got != "2025-01: -50,-50,-50,+0,+0,-50" {
		t.Errorf("a day later: %s", got)
	}

	f = newFixture(t)
	f.add(f.play("2023-01-01 10:00", "A", "1", "L"), f.play("2023-12-01 10:00", "A", "2", "L"), f.play("2023-12-25 10:00", "A", "3", "L"),
		f.play("2023-12-25 11:00", "A", "4", "L"), f.play("2024-01-01 10:00", "A", "5", "L"))
	f.now = f.at("2024-01-01 12:00") // a Monday
	for address, want := range map[string]string{
		"2024":     "2023 same days: +0,+0,+0,+0,+0,+0",
		"2024-01":  "2023-12 same days: +0,+0,+0,+0,+0,+0",
		"2024-W01": "2023-W52 same days: -50,-50,+0,+0,+0,-50",
	} {
		if got := change(f.open(admin(t), address).Main.Change); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}

// The current period ends with today: a listen dated in the future isn't in it.
func TestPeriodEndsToday(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-06-15 23:59", "A", "1", "L"), f.play("2025-06-16 00:00", "A", "2", "L"))
	for _, address := range []string{"2025", "2025-06", "2025-W24", "all"} {
		if got := f.open(admin(t), address).Main.Plays; got != 1 {
			t.Errorf("%s: %d plays, want 1", address, got)
		}
	}
}

func TestRewindWithoutListens(t *testing.T) {
	for name, f := range map[string]*fixture{"before setup": newFixtureWithoutAccount(t), "an empty account": newFixture(t)} {
		for _, address := range []string{"2025", "2024-02", "2025-W01", "all", "2030"} {
			got := f.open(admin(t), address)
			if p, _ := domain.Parse(address); !reflect.DeepEqual(got, rewind.Rewind{Period: p}) {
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
	for writes, want := range map[int]int{0: 2, 1: 4, 2: 6, 3: 7} {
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
		{"another period", func() { f.open(admin(t), "2024") }, 1},
		{"after a write", func() { f.add(f.play("2025-01-02 10:00", "A", "2", "L")); f.open(admin(t), "2025") }, 2},
		{"tomorrow", func() { f.now = f.now.Add(24 * time.Hour); f.open(admin(t), "2025") }, 1},
	} {
		m.scans = 0
		if step.do(); m.scans != step.want {
			t.Errorf("%s: %d snapshots, want %d", step.what, m.scans, step.want)
		}
	}
}
