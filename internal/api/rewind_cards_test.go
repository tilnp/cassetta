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

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/access"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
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

// Where the settings say that guests get a card without exact dates, or with a week only if they may open it, no answer of that card has a day:
// every period, with "Single days" off and weeks off, limited and every one. The admin's have days, but for "On repeat", whose date is a week.
func TestNoExactDayWithoutSingleDays(t *testing.T) {
	h, store, _ := rewindAPI(t, rand.New(rand.NewPCG(1, 10))) //nolint:gosec // reproducible test data, not secrets
	set := func(key, value string) {
		t.Helper()
		if err := store.SetSetting(t.Context(), key, json.RawMessage(value)); err != nil {
			t.Fatal(err)
		}
	}
	addresses := []string{"all", "2024", "2025"}
	for y := 2024; y <= 2025; y++ {
		for m := 1; m <= 11; m++ {
			addresses = append(addresses, fmt.Sprintf("%d-%02d", y, m))
		}
		for w := 3; w <= 51; w += 4 { // the last two are within the reach of 4
			addresses = append(addresses, fmt.Sprintf("%d-W%02d", y, w))
		}
	}
	full := map[string]map[string]json.RawMessage{}
	for _, address := range addresses {
		full[address] = getRewind(t, h, "/api/rewind/"+address)
	}
	const every = `{"enabled":true,"unlimited":true,"lookback":0}`
	dated := []domain.Card{
		domain.CardTopArtists, domain.CardOnRepeat, domain.CardComebacks, domain.CardMilestones, domain.CardArtistMilestones,
		domain.CardReleaseMilestones, domain.CardTrackMilestones, domain.CardSession, domain.CardBinge,
	}
	for name, week := range map[string]string{
		"off": `{"enabled":false,"unlimited":false,"lookback":4}`, "4 back": `{"enabled":true,"unlimited":false,"lookback":4}`, "every": every,
	} {
		set(persistence.SettingGuestRewind, `{"year":`+every+`,"month":`+every+`,"week":`+week+`,"allTime":true,"singleDays":false,"listeningHabits":true}`)
		saved, err := settings.NewService(store).Read(access.WithRole(t.Context(), access.Admin))
		if err != nil {
			t.Fatal(err)
		}
		partly := map[timeframe.Kind][]string{} // the cards whose dates guests don't get in full, as the settings say it
		all := map[domain.Card]bool{}
		for _, c := range saved.RewindCards {
			for _, p := range c.Periods {
				if p.Gate.Missing == domain.ExactDates || p.Gate.Missing == domain.ClosedWeeks {
					partly[p.Kind] = append(partly[p.Kind], string(c.Card))
					all[c.Card] = true
				}
			}
		}
		if len(all) != len(dated) || slices.ContainsFunc(dated, func(c domain.Card) bool { return !all[c] }) {
			t.Errorf("weeks %s: the settings say it of %v, want %v", name, all, dated)
		}
		guests, admins := map[string]bool{}, map[string]bool{}
		for _, address := range addresses {
			p, err := domain.Parse(address)
			if err != nil {
				t.Fatal(err)
			}
			var cards map[string]json.RawMessage
			switch code := getStats(t, h, "/api/rewind/"+address, false, &cards); {
			case code == http.StatusForbidden && p.Kind == timeframe.Week && name != "every":
				continue
			case code != http.StatusOK:
				t.Fatalf("weeks %s, %s: %d", name, address, code)
			}
			for _, card := range partly[p.Kind] {
				if raw, ok := cards[card]; ok {
					guests[card] = true
					if day := exactDay.Find(raw); day != nil {
						t.Errorf("weeks %s, %s: a guest's %s has the day %s", name, address, card, day)
					}
				}
				if exactDay.Match(full[address][card]) {
					admins[card] = true
				}
			}
		}
		for _, card := range dated {
			if !guests[string(card)] || admins[string(card)] != (card != domain.CardOnRepeat) {
				t.Errorf("weeks %s: guests got %s %t, the admin a day in it %t: the test proves nothing of it", name, card, guests[string(card)], admins[string(card)])
			}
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

// defaultRewindCards are the cards of a new installation as the API writes them, with what guests get by default.
var defaultRewindCards = func() string {
	const (
		all    = `{"kind":"week","guests":"period-closed"},{"kind":"month","guests":"MONTH"},{"kind":"year","guests":"YEAR"},{"kind":"all-time","guests":"period-closed"}`
		noWeek = `{"kind":"month","guests":"MONTH"},{"kind":"year","guests":"YEAR"},{"kind":"all-time","guests":"period-closed"}`
		long   = `{"kind":"year","guests":"YEAR"},{"kind":"all-time","guests":"period-closed"}`
		short  = `{"kind":"week","guests":"period-closed"},{"kind":"month","guests":"MONTH"},{"kind":"year","guests":"YEAR"}`
	)
	var out []string
	for _, c := range []struct{ card, periods, guests string }{
		{"coverWall", all, "half-the-covers"},
		{"topArtists", all, "exact-dates"},
		{"topTracks", all, "shown"},
		{"topReleases", all, "shown"},
		{"onRepeat", noWeek, "exact-dates"},
		{"loyal", long, "shown"},
		{"duo", all, "shown"},
		{"deepDives", noWeek, "shown"},
		{"breakdown", `{"kind":"week","by":"day","guests":"period-closed"},{"kind":"month","by":"day","guests":"single-days-off"},` +
			`{"kind":"year","by":"month","guests":"shown"},{"kind":"all-time","by":"year","guests":"period-closed"}`, ""},
		{"clock", all, "listening-habits-off"},
		{"weekdays", noWeek, "listening-habits-off"},
		{"topDays", noWeek, "single-days-off"},
		{"discoveries", short, "shown"},
		{"climbers", short, "shown"},
		{"comebacks", noWeek, "exact-dates"},
		{"diversity", all, "shown"},
		{"milestones", all, "exact-dates"},
		{"artistMilestones", all, "exact-dates"},
		{"releaseMilestones", all, "exact-dates"},
		{"trackMilestones", all, "exact-dates"},
		{"session", all, "exact-dates"},
		{"binge", all, "exact-dates"},
		{"bookends", `{"kind":"year","guests":"never"},{"kind":"all-time","guests":"never"}`, ""},
	} {
		periods := strings.NewReplacer("MONTH", c.guests, "YEAR", c.guests).Replace(c.periods)
		out = append(out, `{"card":"`+c.card+`","on":true,"periods":[`+periods+`]}`)
	}
	return "[" + strings.Join(out, ",") + "]"
}()

// The spec's cards are the domain's, in order: the settings page and a client get them in that order.
func TestSpecRewindCardsAreTheDomains(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var got []domain.Card
	for _, v := range spec.Components.Schemas["RewindCard"].Value.Enum {
		got = append(got, domain.Card(fmt.Sprint(v)))
	}
	if !slices.Equal(got, domain.Cards()) {
		t.Errorf("the spec has %v, the domain %v", got, domain.Cards())
	}
}

// PUT /api/settings/rewind-cards stores the whole list and answers every card. A guest is a 401, a request without the CSRF header a 403, and a
// list that is missing, null or has a card there isn't a 400; none of them changes what is stored, or shows what was sent.
func TestSetRewindCardsThroughTheAPI(t *testing.T) {
	_, store := settingsHandler(t)
	stored := func() string {
		t.Helper()
		raw, err := store.Setting(t.Context(), persistence.SettingRewindCards)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	var log bytes.Buffer
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: settings.NewService(store), Logger: testLogger(&log)})
	put := func(body string, admin, csrf bool) (int, string) {
		t.Helper()
		r := newReq(t, http.MethodPut, "/api/settings/rewind-cards", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if admin {
			r = asAdminReq(r)
		}
		if csrf {
			r.Header.Set(api.CSRFHeader, "1")
		}
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	off := strings.NewReplacer(`{"card":"duo","on":true`, `{"card":"duo","on":false`, `{"card":"session","on":true`, `{"card":"session","on":false`)
	if code, body := put(`{"off":["session","duo"]}`, true, true); code != 200 || !sameJSON(t, body, off.Replace(defaultRewindCards)) {
		t.Fatalf("PUT = %d %s", code, body)
	}
	const kept = `["duo","session"]`
	if got := stored(); got != kept {
		t.Fatalf("stored %s, want %s", got, kept)
	}
	if _, body := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil))); !strings.Contains(body, `{"card":"duo","on":false,`) {
		t.Errorf("the settings don't have it: %s", body)
	}
	for name, c := range map[string]struct {
		body        string
		admin, csrf bool
		code        int
	}{
		"a guest": {`{"off":[]}`, false, true, 401}, "no CSRF header": {`{"off":[]}`, true, false, 403},
		"an unknown card": {`{"off":["duo","secretcard"]}`, true, true, 400}, "the main card": {`{"off":["main"]}`, true, true, 400},
		"a repeated card": {`{"off":["duo","duo"]}`, true, true, 400}, "no list": {`{}`, true, true, 400}, "null": {`{"off":null}`, true, true, 400},
		"another type": {`{"off":"secretcard"}`, true, true, 400}, "another member": {`{"off":[],"secretcard":true}`, true, true, 400},
		"no body": {``, true, true, 400},
	} {
		log.Reset()
		code, body := put(c.body, c.admin, c.csrf)
		if code != c.code || strings.Contains(body, "secretcard") || strings.Contains(log.String(), "secretcard") {
			t.Errorf("%s: %d %s, want %d without what was sent; log %s", name, code, body, c.code, log.String())
		}
		if got := stored(); got != kept {
			t.Fatalf("%s stored %s", name, got)
		}
	}
	if code, body := put(`{"off":[]}`, true, true); code != 200 || !sameJSON(t, body, defaultRewindCards) || stored() != `[]` {
		t.Errorf("an empty list: %d %s, stored %s", code, body, stored())
	}
}
