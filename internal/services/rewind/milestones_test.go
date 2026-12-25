package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

func reached(m *rewind.Milestones) string {
	if m == nil {
		return "none"
	}
	var out []string
	for _, p := range m.Plays {
		s := fmt.Sprintf("%d plays %s", p.Plays, p.Date)
		if p.Track != nil {
			s += " " + p.Track.Name + " by"
			for _, a := range p.Track.Credit {
				s += "/" + a.Name
			}
		}
		out = append(out, s)
	}
	for _, p := range m.Minutes {
		out = append(out, fmt.Sprintf("%d min %s", p.Minutes, p.Date))
	}
	return strings.Join(out, ", ")
}

// The 1,000th listen is by a hidden artist, credited with another one: the admin reads what it was, a guest only when, as
// exactly as they may know, whatever is hidden and whatever they may see.
func TestPlayMilestones(t *testing.T) {
	f := newFixture(t)
	tenMinutes := func(l listen.Raw) listen.Raw { l.DurationMS = 600_000; return l } // 1,000 of them are 10,000 minutes
	f.add(f.times(600, tenMinutes(f.play("2025-01-01 10:00", "Alpha", "Song", "LP")))...)
	f.add(f.times(399, tenMinutes(f.play("2025-02-01 10:00", "Beta", "Other", "LP")))...)
	f.add(f.play("2025-02-01 09:00", "Alpha", "Gone", "LP"))
	f.excludeGone()
	f.add(tenMinutes(with(f.play("2025-03-05 10:00", "", "Secret (feat. Hush)", "LP"), "Hush", "Alpha")))
	f.add(f.play("2025-03-05 11:00", "Hush", "Secret (feat. Hush)", "LP"), f.play("2025-03-05 12:00", "Hush", "Secret (feat. Hush)", "LP"))
	f.guests(everything)
	for _, hidden := range []bool{false, true} {
		if hidden {
			f.hide("artists", "Hush")
		}
		for address, want := range map[string]string{
			"2025-W10": "1000 plays 2025-03-05 Secret (feat. Hush) by/Hush/Alpha, 10000 min 2025-03-05",
			"2025-03":  "1000 plays 2025-03-05 Secret (feat. Hush) by/Hush/Alpha, 10000 min 2025-03-05",
			"2025":     "1000 plays 2025-03-05 Secret (feat. Hush) by/Hush/Alpha, 10000 min 2025-03-05",
			"all":      "1000 plays 2025-03-05 Secret (feat. Hush) by/Hush/Alpha, 10000 min 2025-03-05",
			"2025-02":  "none",
		} {
			if got := reached(f.open(admin(t), address).Milestones); got != want {
				t.Errorf("hidden %t: %s: %s, want %s", hidden, address, got, want)
			}
			want = strings.Replace(want, " Secret (feat. Hush) by/Hush/Alpha", "", 1)
			if got := reached(f.open(t.Context(), address).Milestones); got != want {
				t.Errorf("hidden %t: a guest, %s: %s, want %s", hidden, address, got, want)
			}
		}
	}
	f.guests(domain.Access{Year: domain.KindAccess{Enabled: true}})
	if got, want := reached(f.open(t.Context(), "2025").Milestones), "1000 plays , 10000 min "; got != want {
		t.Errorf("a guest who may open only the year: %q, want %q", got, want)
	}
}
