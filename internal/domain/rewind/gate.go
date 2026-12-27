package rewind

import (
	"slices"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Gate is what keeps a card from the viewer, or a part of it; the zero value is nothing.
type Gate struct {
	Closed  Reason // why they don't get the card, "" when they do
	Missing Part   // what a card they get leaves out, "" for nothing
}

// Has reports whether the viewer gets the card on the periods of a kind that are open to them: the card is on such periods, it isn't switched
// off, and nothing keeps it from them.
func (v Viewer) Has(c Card, kind timeframe.Kind) bool {
	return c.On(kind) && !slices.Contains(v.Off, c) && v.Gate(c, kind).Closed == ""
}

// Reason is why a guest doesn't get a card.
type Reason string

// The reasons.
const (
	NeverForGuests Reason = "never"
	PeriodClosed   Reason = "period-closed" // the kind of period isn't open to guests
	SingleDaysOff  Reason = "single-days-off"
	HabitsOff      Reason = "listening-habits-off"
	MonthsClosed   Reason = "months-closed" // a year's bars are months
	YearsClosed    Reason = "years-closed"  // all time's bars are years
)

// Part is what a guest doesn't get of a card.
type Part string

// The parts. The dates of a card are then coarser, or there are none (Date).
const (
	ExactDates    Part = "exact-dates"
	ClosedWeeks   Part = "closed-weeks" // the date is a week, and is there only if the guest may open that week
	HalfTheCovers Part = "half-the-covers"
)

// Gate is the one place that decides which cards a guest gets on the periods of a kind that are open to them (ADR-0034): the cards follow
// it, and the settings show it. How far back a kind goes doesn't matter here (May).
func (v Viewer) Gate(c Card, kind timeframe.Kind) Gate {
	switch {
	case v.Admin:
		return Gate{}
	case c == CardBookends: // without the hidden listens it would be untrue, with them it would tell too much
		return Gate{Closed: NeverForGuests}
	case !v.SeesKind(kind):
		return Gate{Closed: PeriodClosed}
	}
	switch c {
	case CardBreakdown:
		switch by := BreakdownBy(kind); {
		case by == timeframe.Day && !v.SeesDays():
			return Gate{Closed: SingleDaysOff}
		case by == timeframe.Month && !v.SeesKind(by):
			return Gate{Closed: MonthsClosed}
		case by == timeframe.Year && !v.SeesKind(by):
			return Gate{Closed: YearsClosed}
		}
	case CardTopDays:
		if !v.SeesDays() {
			return Gate{Closed: SingleDaysOff}
		}
	case CardClock, CardWeekdays:
		if !v.Access.ListeningHabits {
			return Gate{Closed: HabitsOff}
		}
	case CardOnRepeat: // its date is a week (DateOfWeek)
		switch {
		case v.SeesDays():
		case v.SeesKind(timeframe.Week):
			return Gate{Missing: ClosedWeeks} // with every reach: a week still running isn't open to them yet
		default:
			return Gate{Missing: ExactDates}
		}
	case CardTopArtists, CardComebacks, CardMilestones, CardArtistMilestones, CardReleaseMilestones, CardTrackMilestones, CardSession, CardBinge:
		if !v.SeesDays() {
			return Gate{Missing: ExactDates}
		}
	case CardCoverWall:
		if v.Covers() < WallCovers {
			return Gate{Missing: HalfTheCovers}
		}
	}
	return Gate{}
}

// A cover wall has WallCovers covers, or, when there are fewer, at least WallLeast.
const (
	WallCovers = 18
	WallLeast  = 9
)

// Covers is how many covers the viewer gets of a cover wall: a guest without "Show more" half of them.
func (v Viewer) Covers() int {
	if v.Admin || v.ShowMore {
		return WallCovers
	}
	return WallLeast
}
