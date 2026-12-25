package synth

import (
	"fmt"
	"math/rand"
	"slices"
	"time"
)

// Demo is a small library of invented names over the three years before now, for the screenshots in docs/images: the
// days differ, some have no listen, and nobody listens at night. It ends with the last full day (UTC).
func Demo(seed int64, now time.Time) Config {
	to := now.UTC().Truncate(24 * time.Hour)
	return Config{
		Seed: seed, Listens: 42_000, Artists: 420, Credits: 600, Tracks: 2_600, Releases: 450,
		From: to.AddDate(-3, 0, 0), To: to, Demo: true, Covers: RealCovers,
	}
}

// The words of the invented names. Any two may happen to be the name of a real artist; none is meant. No "and", "&" or
// the like: such a name would be split into several artists (ADR-0008).
var (
	adjectives = []string{
		"Paper", "Slow", "Velvet", "Distant", "Copper", "Quiet", "Northern", "Hollow", "Amber", "Restless", "Silver",
		"Borrowed", "Wooden", "Pale", "Electric", "Drifting", "Crooked", "Winter", "Golden", "Sleepless", "Marble", "Tidal",
		"Broken", "Lunar", "Dusty", "Gentle", "Scarlet", "Foreign", "Glass", "Wandering",
	}
	things = []string{
		"Harbour", "Lantern", "Orchard", "Signal", "Meridian", "Sparrow", "Avenue", "Cartographer", "Tide", "Parade",
		"Compass", "Station", "Balcony", "Ferry", "Mirror", "Almanac", "Satellite", "Garden", "Telegraph", "Chimney",
		"Carousel", "Window", "Voyage", "Postcard", "Staircase", "Canyon", "Ballroom", "Umbrella", "Lighthouse", "Kite",
	}
	places = []string{
		"the Rain", "Autumn", "the Attic", "October", "the Valley", "Blue Light", "the City", "Low Water", "the Morning",
		"July", "the Backseat", "Slow Motion", "the Snow", "Plain Sight", "the Suburbs", "Midwinter",
	}
)

func artistName(i int) string {
	return numbered(i, len(adjectives)*len(things), func(i int) string {
		return pick(adjectives, i) + " " + pick(things, i/len(adjectives)+7*i)
	})
}

func trackName(i int) string {
	return numbered(i, len(adjectives)*len(places)*len(things), func(i int) string {
		thing := pick(things, i)
		i /= len(things)
		place := pick(places, i+i/len(places))
		return pick(adjectives, i/len(places)) + " " + thing + " in " + place
	})
}

func releaseName(i int) string {
	return numbered(i, len(things)*len(places), func(i int) string {
		return pick(things, i) + " in " + pick(places, i/len(things)+i)
	})
}

func pick(words []string, i int) string { return words[i%len(words)] }

// numbered names index i of the n names there are; from the n-th on they repeat with a number.
func numbered(i, n int, name func(int) string) string {
	if i < n {
		return name(i)
	}
	return fmt.Sprintf("%s %d", name(i%n), i/n+1)
}

// rhythm turns a listen's position u in [0, 1) into its time: a share of the listens per day, by weekday, season and
// chance, spread over the day from 07:00 on. It is increasing in u.
type rhythm struct {
	from int64
	upTo []float64 // the share of all listens up to the end of each day
}

func newRhythm(r *rand.Rand, from, to time.Time) rhythm {
	out := rhythm{from: from.Unix()}
	sum := 0.0
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		w := 0.3 + r.Float64()*r.Float64()*2.4
		switch day.Weekday() {
		case time.Friday, time.Saturday:
			w *= 1.5
		case time.Monday:
			w *= 0.7
		}
		if m := day.Month(); m == time.July || m == time.August {
			w *= 0.6
		}
		if r.Float64() < 0.05 {
			w = 0
		}
		sum += w
		out.upTo = append(out.upTo, sum)
	}
	for i := range out.upTo {
		out.upTo[i] /= sum
	}
	return out
}

func (h rhythm) at(u float64) int64 {
	day, _ := slices.BinarySearch(h.upTo, u)
	for day < len(h.upTo)-1 && h.upTo[day] <= u { // u is the end of a day: the next one with listens
		day++
	}
	start := 0.0
	if day > 0 {
		start = h.upTo[day-1]
	}
	const wake, awake = 7 * 3600, 17 * 3600
	in := (u - start) / (h.upTo[day] - start)
	return h.from + int64(day)*86400 + wake + int64(in*awake)
}
