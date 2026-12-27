package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func cardsOff(cards []settings.RewindCard) []rewind.Card {
	var off []rewind.Card
	for _, c := range cards {
		if !c.On {
			off = append(off, c.Card)
		}
	}
	return off
}

// Every card is on for a new installation; the list of those that are off is stored as a whole, and changes no statistics (ADR-0033).
func TestSetRewindCardsRoundTrips(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	read := func() []settings.RewindCard {
		t.Helper()
		s, err := svc.Read(admin(t))
		if err != nil {
			t.Fatal(err)
		}
		return s.RewindCards
	}
	before, err := store.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got) != len(rewind.Cards()) || cardsOff(got) != nil {
		t.Errorf("a fresh database: %d cards, %v off", len(got), cardsOff(got))
	}
	for _, c := range []struct {
		off  []string
		want []rewind.Card
	}{
		{[]string{"session", "duo"}, []rewind.Card{rewind.CardDuo, rewind.CardSession}},
		{[]string{"clock"}, []rewind.Card{rewind.CardClock}},
		{[]string{}, nil},
	} {
		got, err := svc.SetRewindCards(admin(t), c.off)
		if err != nil || !slices.Equal(cardsOff(got), c.want) || !reflect.DeepEqual(got, read()) {
			t.Fatalf("%v: %v, %v; read %v", c.off, cardsOff(got), err, cardsOff(read()))
		}
	}
	if after, err := store.DBGeneration(t.Context()); err != nil || after != before {
		t.Errorf("db_generation %d, %v; want %d as before", after, err, before)
	}
}

// What is refused changes nothing: another role, no list, an unknown card (the main one is none), a repeated one.
func TestSetRewindCardsRefuses(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	if _, err := svc.SetRewindCards(admin(t), []string{"duo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRewindCards(t.Context(), []string{}); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest: %v, want ErrUnauthorized", err)
	}
	for _, c := range []struct {
		off  []string
		want string
	}{
		{nil, "[{/off required}]"},
		{[]string{"duo", "secret", "main", "Duo", ""}, "[{/off/1 enum} {/off/2 enum} {/off/3 enum} {/off/4 enum}]"},
		{[]string{"duo", "clock", "duo"}, "[{/off/2 uniqueItems}]"},
	} {
		_, err := svc.SetRewindCards(admin(t), c.off)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || fmt.Sprint(ve.Fields) != c.want {
			t.Errorf("%v: %v, want %s", c.off, err, c.want)
		}
	}
	if raw, err := store.Setting(t.Context(), persistence.SettingRewindCards); err != nil || string(raw) != `["duo"]` {
		t.Errorf("a refused change was stored: %s, %v", raw, err)
	}
}

// Each card comes with the kinds of period it is on, what its bars are there, and what guests get by their stored access.
func TestRewindCardsSayWhatGuestsGet(t *testing.T) {
	store := seededStore(t) // for guests: years and months, neither single days nor listening habits
	svc := settings.NewService(store)
	periods := func(card rewind.Card) string {
		t.Helper()
		s, err := svc.Read(admin(t))
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(s.RewindCards, func(c settings.RewindCard) bool { return c.Card == card })
		var out []string
		for _, p := range s.RewindCards[i].Periods {
			out = append(out, fmt.Sprintf("%s/%s/%s%s", p.Kind, p.By, p.Gate.Closed, p.Gate.Missing))
		}
		return fmt.Sprint(out)
	}
	for card, want := range map[rewind.Card]string{
		rewind.CardBreakdown:   "[week/day/period-closed month/day/single-days-off year/month/ all-time/year/period-closed]",
		rewind.CardClock:       "[week//period-closed month//listening-habits-off year//listening-habits-off all-time//period-closed]",
		rewind.CardTopReleases: "[week//period-closed month// year// all-time//period-closed]",
		rewind.CardCoverWall:   "[week//period-closed month//half-the-covers year//half-the-covers all-time//period-closed]",
		rewind.CardLoyal:       "[year// all-time//period-closed]",
		rewind.CardBookends:    "[year//never all-time//never]",
	} {
		if got := periods(card); got != want {
			t.Errorf("%s: %s, want %s", card, got, want)
		}
	}
	yes := true
	open := rewind.Access{SingleDays: true, ListeningHabits: true, AllTime: true}
	if _, err := svc.SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{}, Heatmap: &yes, ShowMore: &yes, Rewind: &open}); err != nil {
		t.Fatal(err)
	}
	for card, want := range map[rewind.Card]string{
		rewind.CardBreakdown: "[week/day/period-closed month/day/period-closed year/month/period-closed all-time/year/years-closed]",
		rewind.CardClock:     "[week//period-closed month//period-closed year//period-closed all-time//]",
		rewind.CardCoverWall: "[week//period-closed month//period-closed year//period-closed all-time//]",
	} {
		if got := periods(card); got != want {
			t.Errorf("after a change of the guest access, %s: %s, want %s", card, got, want)
		}
	}
	if by := rewind.BreakdownBy(timeframe.AllTime); by != timeframe.Year {
		t.Errorf("all time's bars are %s", by)
	}
}

// A stored value that is no list is an internal error, one with a card this version doesn't know isn't.
func TestReadRewindCardsStored(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	for _, c := range []struct {
		raw string
		ok  bool
	}{{`null`, false}, {`{"off":[]}`, false}, {`[1]`, false}, {`["aCardOfALater","duo"]`, true}} {
		if err := store.SetSetting(t.Context(), persistence.SettingRewindCards, json.RawMessage(c.raw)); err != nil {
			t.Fatal(err)
		}
		s, err := svc.Read(admin(t))
		if (err == nil) != c.ok || errors.Is(err, errs.ErrNotFound) || c.ok && !slices.Equal(cardsOff(s.RewindCards), []rewind.Card{rewind.CardDuo}) {
			t.Errorf("%s: %v off, %v", c.raw, cardsOff(s.RewindCards), err)
		}
	}
}

// savedMeanwhile is a store in which a save of the guest access gets the writer first, while the cards' save waits for it.
type savedMeanwhile struct {
	*sqlite.Store
	save func()
}

func (s savedMeanwhile) SetSetting(ctx context.Context, key string, value json.RawMessage) error {
	s.save()
	return s.Store.SetSetting(ctx, key, value)
}

// The answer says what guests get as it is stored once the cards are, not as it was before the wait.
func TestSetRewindCardsAnswersWhatIsStored(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(savedMeanwhile{store, func() {
		a, err := json.Marshal(rewind.Access{AllTime: true, ListeningHabits: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetSetting(t.Context(), persistence.SettingGuestRewind, a); err != nil {
			t.Fatal(err)
		}
	}})
	got, err := svc.SetRewindCards(admin(t), []string{"duo"})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := svc.Read(admin(t)); err != nil || !reflect.DeepEqual(got, s.RewindCards) {
		t.Errorf("answered %+v, stored %+v, %v", got, s.RewindCards, err)
	}
}
