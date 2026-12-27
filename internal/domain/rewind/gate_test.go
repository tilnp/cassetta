package rewind_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// What keeps each card, or a part of it, from guests: every card, on every kind it is on, with every combination of the settings (ADR-0034).
// The admin misses nothing.
func TestGate(t *testing.T) {
	kinds := []timeframe.Kind{timeframe.Week, timeframe.Month, timeframe.Year, timeframe.AllTime}
	dated := []rewind.Card{
		rewind.CardTopArtists, rewind.CardOnRepeat, rewind.CardComebacks, rewind.CardMilestones, rewind.CardArtistMilestones,
		rewind.CardReleaseMilestones, rewind.CardTrackMilestones, rewind.CardSession, rewind.CardBinge,
	}
	for bits := range 1 << 7 {
		on := func(i int) bool { return bits&(1<<i) != 0 }
		open := map[timeframe.Kind]bool{timeframe.Week: on(0), timeframe.Month: on(1), timeframe.Year: on(2), timeframe.AllTime: on(3)}
		days, habits, more := on(4), on(5), on(6)
		guest := rewind.Viewer{ShowMore: more, Access: rewind.Access{
			Week: rewind.KindAccess{Enabled: on(0)}, Month: rewind.KindAccess{Enabled: on(1)}, Year: rewind.KindAccess{Enabled: on(2)}, AllTime: on(3),
			SingleDays: days, ListeningHabits: habits,
		}}
		for _, card := range rewind.Cards() {
			for _, kind := range kinds {
				if got := (rewind.Viewer{Admin: true}).Gate(card, kind); got != (rewind.Gate{}) {
					t.Fatalf("the admin's %s in %s: %+v", card, kind, got)
				}
				var want rewind.Gate
				switch {
				case card == rewind.CardBookends:
					want.Closed = rewind.NeverForGuests
				case !open[kind]:
					want.Closed = rewind.PeriodClosed
				case card == rewind.CardTopDays && !days, card == rewind.CardBreakdown && (kind == timeframe.Week || kind == timeframe.Month) && !days:
					want.Closed = rewind.SingleDaysOff
				case (card == rewind.CardClock || card == rewind.CardWeekdays) && !habits:
					want.Closed = rewind.HabitsOff
				case card == rewind.CardBreakdown && kind == timeframe.Year && !open[timeframe.Month]:
					want.Closed = rewind.MonthsClosed
				case card == rewind.CardBreakdown && kind == timeframe.AllTime && !open[timeframe.Year]:
					want.Closed = rewind.YearsClosed
				case card == rewind.CardOnRepeat && !days && open[timeframe.Week]:
					want.Missing = rewind.ClosedWeeks
				case slices.Contains(dated, card) && !days:
					want.Missing = rewind.ExactDates
				case card == rewind.CardCoverWall && !more:
					want.Missing = rewind.HalfTheCovers
				}
				if got := guest.Gate(card, kind); got != want {
					t.Fatalf("%s in %s for %+v: %+v, want %+v", card, kind, guest, got, want)
				}
			}
		}
	}
}

// The date of "On repeat" is a week, which guests get only if they may open it (DateOfWeek): with any reach some are closed to them, at least the one
// still running. Without weeks they get its month at most, and with "Single days" they miss nothing.
func TestGateOfAWeeksDate(t *testing.T) {
	every, some := rewind.Reach{All: true}, rewind.Reach{Previous: 52}
	for _, c := range []struct {
		week rewind.KindAccess
		days bool
		want rewind.Part
	}{
		{rewind.KindAccess{Enabled: true, Reach: every}, false, rewind.ClosedWeeks},
		{rewind.KindAccess{Enabled: true, Reach: some}, false, rewind.ClosedWeeks},
		{rewind.KindAccess{Reach: every}, false, rewind.ExactDates},
		{rewind.KindAccess{Enabled: true, Reach: some}, true, ""},
		{rewind.KindAccess{Reach: every}, true, ""},
	} {
		guest := rewind.Viewer{Access: rewind.Access{Week: c.week, Year: rewind.KindAccess{Enabled: true}, SingleDays: c.days}}
		if got := guest.Gate(rewind.CardOnRepeat, timeframe.Year); got != (rewind.Gate{Missing: c.want}) {
			t.Errorf("weeks %+v, single days %t: %+v, want %q missing", c.week, c.days, got, c.want)
		}
		if got := guest.Gate(rewind.CardBinge, timeframe.Year); !c.days && got.Missing != rewind.ExactDates {
			t.Errorf("weeks %+v: the binge, which has a day, misses %q", c.week, got.Missing)
		}
	}
}

func TestCovers(t *testing.T) {
	for _, c := range []struct {
		viewer rewind.Viewer
		want   int
	}{{rewind.Viewer{Admin: true}, 18}, {rewind.Viewer{ShowMore: true}, 18}, {rewind.Viewer{}, 9}} {
		if got := c.viewer.Covers(); got != c.want {
			t.Errorf("%+v gets %d covers, want %d", c.viewer, got, c.want)
		}
	}
}
