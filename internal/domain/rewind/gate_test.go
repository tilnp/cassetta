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

// The date of "On repeat" is a week: a guest who may open every week misses nothing of it (DateOfWeek), but for the week still running, an accepted limit (ADR-0034). With a limit, older weeks are coarser.
func TestGateOfAWeeksDate(t *testing.T) {
	every, some := rewind.Reach{All: true}, rewind.Reach{Previous: 52}
	for _, c := range []struct {
		week rewind.KindAccess
		want rewind.Part
	}{
		{rewind.KindAccess{Enabled: true, Reach: every}, ""},
		{rewind.KindAccess{Enabled: true, Reach: some}, rewind.ExactDates},
		{rewind.KindAccess{Reach: every}, rewind.ExactDates},
	} {
		guest := rewind.Viewer{Access: rewind.Access{Week: c.week, Year: rewind.KindAccess{Enabled: true}}}
		if got := guest.Gate(rewind.CardOnRepeat, timeframe.Year); got != (rewind.Gate{Missing: c.want}) {
			t.Errorf("weeks %+v: %+v, want %q missing", c.week, got, c.want)
		}
		if got := guest.Gate(rewind.CardBinge, timeframe.Year); got.Missing != rewind.ExactDates {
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
