package rewind

import (
	"context"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Milestones are the round numbers of all plays and of the listening time that were reached in the period, in that order.
type Milestones struct {
	Plays   []PlayMilestone
	Minutes []MinuteMilestone
}

// PlayMilestone is the listen that made so many, also of a hidden track: Track is nil for a guest, always (ADR-0034).
type PlayMilestone struct {
	Plays int64
	Date  rewind.Date
	Track *Entry
}

// MinuteMilestone is when so many minutes were full.
type MinuteMilestone struct {
	Minutes int64
	Date    rewind.Date
}

func (v view) milestones() *Milestones {
	if len(v.playMarks)+len(v.minuteMarks) == 0 {
		return nil
	}
	m := &Milestones{}
	for _, p := range v.playMarks {
		m.Plays = append(m.Plays, PlayMilestone{
			Plays: p.Plays, Date: v.Date(timeframe.DayOf(p.At)), Track: v.listen(heard{p.Track, p.Credit}),
		})
	}
	for _, p := range v.minuteMarks {
		m.Minutes = append(m.Minutes, MinuteMilestone{Minutes: p.Minutes, Date: v.Date(timeframe.DayOf(p.At))})
	}
	return m
}

// heard is a listen's track and credit.
type heard struct{ track, credit int64 }

// listen is the track of one listen with the credit it had, for the admin; nil for a guest: it may be hidden.
func (v view) listen(h heard) *Entry {
	if !v.Admin {
		return nil
	}
	e := v.listens[h]
	return &e
}

// describeListens reads the listens that the admin sees as they were.
func (d *data) describeListens(ctx context.Context, tx persistence.RewindTx, r persistence.StatsRange, cat rewind.Catalog) error {
	var listens []heard
	for _, p := range d.playMarks {
		listens = append(listens, heard{p.Track, p.Credit})
	}
	if d.facts.Plays > 0 {
		listens = append(listens, heard{d.facts.First.Track, d.facts.First.Credit}, heard{d.facts.Last.Track, d.facts.Last.Credit})
	}
	var tracks, artists []int64
	for _, h := range listens {
		tracks = append(tracks, h.track)
		artists = append(artists, cat.Credits[h.credit]...)
	}
	track, err := tx.Describe(ctx, persistence.KindTrack, r, unique(tracks))
	if err != nil {
		return err
	}
	artist, err := tx.Describe(ctx, persistence.KindArtist, r, unique(artists))
	if err != nil {
		return err
	}
	d.listens = make(map[heard]Entry, len(listens))
	for _, h := range listens {
		e := track[h.track]
		e.Credit = nil
		for _, a := range cat.Credits[h.credit] {
			_, hidden := cat.HiddenArtists[a]
			e.Credit = append(e.Credit, persistence.CreditedArtist{ID: a, Name: artist[a].Name, Hidden: hidden})
		}
		d.listens[h] = e
	}
	return nil
}

func unique(ids []int64) []int64 {
	slices.Sort(ids)
	return slices.Compact(ids)
}
