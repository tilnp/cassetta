package api_test

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api/gen"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// The definition's cards are the members of the API's answer: all but the period and the main card, which can't be switched off (ADR-0033).
func TestCardsAreTheAPIs(t *testing.T) {
	var members, cards []string
	for f := range reflect.TypeFor[gen.Rewind]().Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "period" && name != "main" {
			members = append(members, name)
		}
	}
	for _, c := range domain.Cards() {
		cards = append(cards, string(c))
	}
	slices.Sort(members)
	slices.Sort(cards)
	if !slices.Equal(cards, members) {
		t.Errorf("the definition has %v, the API %v", cards, members)
	}
}

// Each kind of period has exactly the cards the definition says, and the breakdown its parts: what the admin gets in two years of listens.
func TestCardsOnTheirPeriods(t *testing.T) {
	always := []string{
		"topArtists", "topReleases", "topTracks", "coverWall", "breakdown", "clock", "milestones", "duo", "diversity", "artistMilestones",
		"releaseMilestones", "trackMilestones", "binge", "session",
	}
	long := []string{"onRepeat", "comebacks", "weekdays", "topDays", "deepDives"}
	weeks, months := []string{}, []string{}
	for y := 2024; y <= 2025; y++ {
		for w := 1; w <= 51; w++ {
			weeks = append(weeks, fmt.Sprintf("%d-W%02d", y, w))
		}
		for m := 1; m <= 11; m++ {
			months = append(months, fmt.Sprintf("%d-%02d", y, m))
		}
	}
	h, _, _ := rewindAPI(t, rand.New(rand.NewPCG(1, 10))) //nolint:gosec // reproducible test data, not secrets
	for kind, want := range map[timeframe.Kind]struct {
		addresses []string
		by        timeframe.Kind
		cards     []string
	}{
		timeframe.Week:    {weeks, timeframe.Day, slices.Concat(always, []string{"discoveries", "climbers"})},
		timeframe.Month:   {months, timeframe.Day, slices.Concat(always, long, []string{"discoveries", "climbers"})},
		timeframe.Year:    {[]string{"2024", "2025"}, timeframe.Month, slices.Concat(always, long, []string{"discoveries", "climbers", "loyal", "bookends"})},
		timeframe.AllTime: {[]string{"all"}, timeframe.Year, slices.Concat(always, long, []string{"loyal", "bookends"})},
	} {
		slices.Sort(want.cards)
		got := map[string]bool{}
		for _, address := range want.addresses {
			for card, raw := range getRewind(t, h, "/api/rewind/"+address) {
				if card == "period" || card == "main" {
					continue
				}
				got[card] = true
				if card == "breakdown" && !strings.Contains(string(raw), fmt.Sprintf(`"by":"%s"`, want.by)) {
					t.Errorf("%s isn't by %s: %s", address, want.by, raw)
				}
			}
		}
		if by := domain.BreakdownBy(kind); by != want.by {
			t.Errorf("%s is defined by %s, want %s", kind, by, want.by)
		}
		var defined, seen []string
		for _, c := range domain.Cards() {
			if c.On(kind) {
				defined = append(defined, string(c))
			}
		}
		for c := range got {
			seen = append(seen, c)
		}
		slices.Sort(defined)
		slices.Sort(seen)
		if !slices.Equal(defined, want.cards) {
			t.Errorf("%s is defined with %v, want %v", kind, defined, want.cards)
		}
		if !slices.Equal(seen, want.cards) {
			t.Errorf("%s has %v, want %v", kind, seen, want.cards)
		}
	}
}
