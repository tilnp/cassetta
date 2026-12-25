package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

func returned(cs []rewind.Comeback) string {
	var out []string
	for _, c := range cs {
		out = append(out, fmt.Sprintf("%s %d %s..%s", c.Artist.Name, c.Months, c.Last, c.Back))
	}
	return strings.Join(out, ", ")
}

// comeback is ten plays of the artist on a day, and five on a later one.
func (f *fixture) comeback(artist, before, after string) {
	f.t.Helper()
	f.add(f.times(10, f.play(before+" 10:00", artist, "Song", "LP"))...)
	f.add(f.times(5, f.play(after+" 10:00", artist, "Song", "LP"))...)
}

func TestComebacks(t *testing.T) {
	f := newFixture(t)
	f.comeback("Alpha", "2024-01-10", "2025-03-05") // 13 months
	f.comeback("Beta", "2024-02-10", "2025-03-06")  // 12
	f.comeback("Delta", "2024-04-10", "2025-03-07") // 10
	f.comeback("Gamma", "2024-03-10", "2025-03-08") // 11
	f.comeback("Late", "2023-01-10", "2025-04-01")
	f.comeback("Hush", "2022-01-10", "2025-03-09")
	f.comeback("Split", "2023-02-10", "2025-03-31") // the fifth play is in April
	f.change("UPDATE listens SET local_ts = local_ts + 86400, listened_at = listened_at + 86400 WHERE id = (SELECT MAX(id) FROM listens)")
	f.hide("artists", "Hush")
	f.guests(everything)
	march := "Alpha 13 2024-01-10..2025-03-05, Beta 12 2024-02-10..2025-03-06, Gamma 11 2024-03-10..2025-03-08"
	for address, want := range map[string]string{
		"2025-03":  march,
		"2025-04":  "Late 26 2023-01-10..2025-04-01",
		"2025":     "Late 26 2023-01-10..2025-04-01, Split 25 2023-02-10..2025-03-31, Alpha 13 2024-01-10..2025-03-05",
		"2024":     "",
		"2025-W10": "", // not in a week
		"all":      "Late 26 2023-01-10..2025-04-01",
	} {
		if got := returned(f.open(admin(t), address).Comebacks); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
	if got := returned(f.open(t.Context(), "2025-03").Comebacks); got != march {
		t.Errorf("a guest who may see everything: %s", got)
	}
	f.guests(domain.Access{Month: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 12}}})
	if got, want := returned(f.open(t.Context(), "2025-03").Comebacks), "Alpha 13 ..2025-03, Beta 12 ..2025-03, Gamma 11 ..2025-03"; got != want {
		t.Errorf("a guest with 12 months: %s, want %s", got, want)
	}
}

// An artist comes back once, after its longest gap; artists of one credit come back together, by name.
func TestComebacksOfOneArtistAndOfOneCredit(t *testing.T) {
	f := newFixture(t)
	f.comeback("Alpha", "2022-01-10", "2024-01-05")
	f.add(f.times(5, f.play("2024-09-05 10:00", "Alpha", "Song", "LP"))...)
	if got, want := returned(f.open(admin(t), "2024").Comebacks), "Alpha 23 2022-01-10..2024-01-05"; got != want {
		t.Errorf("%s, want %s", got, want)
	}

	f = newFixture(t)
	four := with(f.play("2024-01-10 10:00", "", "Song", "LP"), "D", "B", "C", "A")
	f.add(f.times(10, four)...)
	f.add(f.times(5, with(f.play("2025-01-10 10:00", "", "Song", "LP"), "D", "B", "C", "A"))...)
	var names []string
	for _, c := range f.open(admin(t), "2025").Comebacks {
		names = append(names, c.Artist.Name)
	}
	if got := strings.Join(names, ""); got != "ABC" {
		t.Errorf("of one credit: %s, want ABC", got)
	}
	if got := f.open(admin(t), "all").Comebacks; len(got) != 1 || got[0].Artist.Name != "A" {
		t.Errorf("all time: %s", returned(got))
	}
}
