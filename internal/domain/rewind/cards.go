package rewind

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Card is a card of Rewind that can be switched off, by its name in the API. The main card, "In numbers", is none: it is always there.
type Card string

// The cards.
const (
	CardTopArtists        Card = "topArtists"
	CardCoverWall         Card = "coverWall"
	CardTopTracks         Card = "topTracks"
	CardTopReleases       Card = "topReleases"
	CardOnRepeat          Card = "onRepeat"
	CardLoyal             Card = "loyal"
	CardDuo               Card = "duo"
	CardDeepDives         Card = "deepDives"
	CardBreakdown         Card = "breakdown"
	CardClock             Card = "clock"
	CardWeekdays          Card = "weekdays"
	CardTopDays           Card = "topDays"
	CardDiscoveries       Card = "discoveries"
	CardClimbers          Card = "climbers"
	CardComebacks         Card = "comebacks"
	CardDiversity         Card = "diversity"
	CardMilestones        Card = "milestones"
	CardArtistMilestones  Card = "artistMilestones"
	CardReleaseMilestones Card = "releaseMilestones"
	CardTrackMilestones   Card = "trackMilestones"
	CardSession           Card = "session"
	CardBinge             Card = "binge"
	CardBookends          Card = "bookends"
)

// Where a card is, short to long. A week leaves out what its breakdown or its top lists say already; all time has nothing before it to
// compare with, and nothing in it is new.
var (
	everywhere = []timeframe.Kind{timeframe.Week, timeframe.Month, timeframe.Year, timeframe.AllTime}
	notInAWeek = everywhere[1:]
	longest    = everywhere[2:]
	calendar   = everywhere[:3]
)

// definition is the one definition of the cards and of the kinds of period each is on: Rewind makes its cards by it, and the settings show it.
var definition = []struct {
	card  Card
	kinds []timeframe.Kind
}{
	{CardTopArtists, everywhere},
	{CardCoverWall, everywhere},
	{CardTopTracks, everywhere},
	{CardTopReleases, everywhere},
	{CardOnRepeat, notInAWeek},
	{CardLoyal, longest},
	{CardDuo, everywhere},
	{CardDeepDives, notInAWeek},
	{CardBreakdown, everywhere},
	{CardClock, everywhere},
	{CardWeekdays, notInAWeek},
	{CardTopDays, notInAWeek},
	{CardDiscoveries, calendar},
	{CardClimbers, calendar},
	{CardComebacks, notInAWeek},
	{CardDiversity, everywhere},
	{CardMilestones, everywhere},
	{CardArtistMilestones, everywhere},
	{CardReleaseMilestones, everywhere},
	{CardTrackMilestones, everywhere},
	{CardSession, everywhere},
	{CardBinge, everywhere},
	{CardBookends, longest},
}

// Cards are all the cards.
func Cards() []Card {
	out := make([]Card, len(definition))
	for i, d := range definition {
		out[i] = d.card
	}
	return out
}

// Kinds are the kinds of period the card is on, short to long; none for a card there isn't.
func (c Card) Kinds() []timeframe.Kind {
	for _, d := range definition {
		if d.card == c {
			return slices.Clone(d.kinds)
		}
	}
	return nil
}

// On reports whether the card is on periods of the kind.
func (c Card) On(kind timeframe.Kind) bool { return slices.Contains(c.Kinds(), kind) }

// BreakdownBy is the kind of the parts in which the breakdown shows a period: a week's and a month's days, a year's months, all time's years.
func BreakdownBy(kind timeframe.Kind) timeframe.Kind {
	switch kind {
	case timeframe.Year:
		return timeframe.Month
	case timeframe.AllTime:
		return timeframe.Year
	default:
		return timeframe.Day
	}
}

// errSwitchedOff never quotes what was read.
var errSwitchedOff = errors.New("rewind: not a list of cards")

// ParseSwitchedOff reads a stored or restored list of the cards that are off, each once, in the order of Cards; never nil without an error.
// A card this version doesn't know is ignored: a later version may have stored it.
func ParseSwitchedOff(raw []byte) ([]Card, error) {
	var names *[]*string
	if err := jsonv2.Unmarshal(raw, &names); err != nil || names == nil || slices.Contains(*names, nil) {
		return nil, errSwitchedOff
	}
	return slices.DeleteFunc(Cards(), func(c Card) bool {
		return !slices.ContainsFunc(*names, func(n *string) bool { return *n == string(c) })
	}), nil
}
