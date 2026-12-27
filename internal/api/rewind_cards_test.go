package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api/gen"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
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

// Each card can be switched off: then it is missing for the admin and for a guest, and everything else is the same to the byte.
func TestSwitchedOffCards(t *testing.T) {
	h, store, _ := rewindAPI(t, rand.New(rand.NewPCG(1, 10))) //nolint:gosec // reproducible test data, not secrets
	set := func(key, value string) {
		t.Helper()
		if err := store.SetSetting(t.Context(), key, json.RawMessage(value)); err != nil {
			t.Fatal(err)
		}
	}
	const all = `{"enabled":true,"unlimited":true,"lookback":0}`
	set(persistence.SettingGuestRewind, `{"year":`+all+`,"month":`+all+`,"week":`+all+`,"allTime":true,"singleDays":true,"listeningHabits":true}`)
	open := func(admin bool) map[string]json.RawMessage {
		t.Helper()
		var cards map[string]json.RawMessage
		if code := getStats(t, h, "/api/rewind/2025", admin, &cards); code != http.StatusOK {
			t.Fatalf("admin %v: %d", admin, code)
		}
		return cards
	}
	same := func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }
	for name, c := range map[string]struct {
		admin bool
		cards int
	}{"the admin": {true, 23}, "a guest": {false, 22}} { // a guest never gets the bookends
		set(persistence.SettingRewindCards, `[]`)
		before := open(c.admin)
		if n := len(before) - 2; n != c.cards { // without the period and the main card
			t.Fatalf("%s has %d cards, want %d: the test proves nothing of those that are missing", name, n, c.cards)
		}
		for _, card := range domain.Cards() {
			set(persistence.SettingRewindCards, `["`+string(card)+`"]`)
			want := maps.Clone(before)
			delete(want, string(card))
			if got := open(c.admin); !maps.EqualFunc(got, want, same) {
				t.Errorf("%s without %s: %v, want %v", name, card, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
			}
		}
		everyone, err := json.Marshal(domain.Cards())
		if err != nil {
			t.Fatal(err)
		}
		set(persistence.SettingRewindCards, string(everyone))
		if got := slices.Sorted(maps.Keys(open(c.admin))); !slices.Equal(got, []string{"main", "period"}) {
			t.Errorf("%s with every card off: %v", name, got)
		}
	}
}

// With a damaged list nobody gets the period, since it isn't known what is off, and nothing says why. Which periods there are doesn't need it.
func TestDamagedRewindCards(t *testing.T) {
	h, store, _ := rewindAPI(t, rand.New(rand.NewPCG(1, 10))) //nolint:gosec // reproducible test data, not secrets
	if err := store.SetSetting(t.Context(), persistence.SettingRewindCards, json.RawMessage(`{"secretcard":1}`)); err != nil {
		t.Fatal(err)
	}
	for _, admin := range []bool{true, false} {
		r := newReq(t, http.MethodGet, "/api/rewind/2025", nil)
		if admin {
			r = asAdminReq(r)
		}
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		if body := rec.Body.String(); rec.Code != http.StatusInternalServerError || strings.Contains(body, "card") {
			t.Errorf("admin %v: %d %s", admin, rec.Code, body)
		}
		if code := getStats(t, h, "/api/rewind", admin, nil); code != http.StatusOK {
			t.Errorf("admin %v: the list of periods is %d", admin, code)
		}
	}
}
