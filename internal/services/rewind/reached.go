package rewind

import (
	"cmp"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

const maxMarks = 3

// Reached are the round numbers of plays that artists, albums and tracks reached in the period: at most three of each, the
// highest first, of equals the one reached first; each entity once, with its highest.
type Reached struct {
	Artists, Releases, Tracks []Milestone
}

// Milestone is an entity and how many plays, ever, it reached when.
type Milestone struct {
	Entry Entry
	Plays int64
	Date  rewind.Date
}

func (v view) artistMilestones() []Milestone {
	return v.reached(persistence.KindArtist, func(id int64) Entry { return v.artist(rewind.Ranked{ID: id}) })
}

func (v view) releaseMilestones() []Milestone {
	return v.reached(persistence.KindRelease, func(id int64) Entry { return v.release(id, 0) })
}

func (v view) trackMilestones() []Milestone {
	return v.reached(persistence.KindTrack, func(id int64) Entry { return *v.track(id, 0) })
}

func (v view) reached(kind persistence.Kind, entry func(id int64) Entry) (out []Milestone) {
	for _, m := range v.marks[kind] {
		out = append(out, Milestone{Entry: entry(m.ID), Plays: m.Plays, Date: v.Date(timeframe.DayOf(m.At))})
	}
	return out
}

// marksIn are the highest milestones reached in the span, one per entity.
func marksIn(sp span, all []rewind.Mark) []rewind.Mark {
	in := within(all, sp, func(m rewind.Mark) int64 { return m.At })
	highest := make(map[int64]int64, len(in))
	for _, m := range in {
		highest[m.ID] = m.Plays // in the order they were reached
	}
	var marks []rewind.Mark
	for _, m := range in {
		if highest[m.ID] == m.Plays {
			marks = append(marks, m)
		}
	}
	return best(marks, maxMarks, compareMarks)
}

func compareMarks(a, b rewind.Mark) int {
	return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.At, b.At))
}
