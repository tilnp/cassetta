package stats_test

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// Every page of top tracks is its slice of the whole chart, computed here by hand: ranks shared by ties (RANK), ties
// ordered by title, the hidden track and the hidden artist's tracks left out of ranks and the total, excluded
// listens counted nowhere, and each entry's credit the one with the most plays (a tie to the one heard first). The
// store ranks first and votes the credit for the page's tracks only, so a page whose first rows tie with rows of the
// page before must still carry their shared rank.
func TestTopTracksPagesMatchReference(t *testing.T) {
	f := newFixture(t)
	rnd := rand.New(rand.NewPCG(3, 11)) //nolint:gosec // a fixed seed: reproducible test data, not secrets
	type vote struct {
		plays int
		first int64
	}
	type track struct {
		artist, title string
		plays         int
		credits       map[string]*vote
	}
	tracks := map[string]*track{}
	var ls []listen.Raw
	var excludedIDs []string
	start := f.at("2025-01-01 00:00").Unix()
	for _, order := range rnd.Perm(160) { // each listen at its own minute, in random order
		artist := "A"
		if rnd.IntN(6) == 0 {
			artist = "B" // hidden below, with every track filed under it
		}
		title := fmt.Sprintf("T%02d", rnd.IntN(24))
		at := start + int64(order)*60
		l := f.playAt(time.Unix(at, 0), artist, title, "")
		credit := artist
		if rnd.IntN(3) == 0 {
			l, credit = with(l, artist, "X"), artist+", X"
		}
		ls = append(ls, l)
		if rnd.IntN(8) == 0 {
			excludedIDs = append(excludedIDs, l.RecordingMSID)
			continue
		}
		if artist == "B" || title == "T05" {
			continue
		}
		tr := tracks[title]
		if tr == nil {
			tr = &track{artist: artist, title: title, credits: map[string]*vote{}}
			tracks[title] = tr
		}
		tr.plays++
		v := tr.credits[credit]
		if v == nil {
			v = &vote{first: at}
			tr.credits[credit] = v
		}
		v.plays++
		v.first = min(v.first, at)
	}
	f.add(ls...)
	f.hide("tracks", "T05")
	f.hide("artists", "B")
	f.exec("UPDATE listens SET excluded = 1 WHERE recording_msid IN ('" + strings.Join(excludedIDs, "', '") + "')")

	chart := slices.SortedFunc(func(yield func(*track) bool) {
		for _, tr := range tracks {
			if !yield(tr) {
				return
			}
		}
	}, func(a, b *track) int { return cmp.Or(cmp.Compare(b.plays, a.plays), cmp.Compare(a.title, b.title)) })
	var want []string
	for i, tr := range chart {
		rank := i + 1
		if i > 0 && chart[i-1].plays == tr.plays {
			rank = rankOf(want[i-1])
		}
		best := ""
		for name, v := range tr.credits {
			if b := tr.credits[best]; best == "" || v.plays > b.plays || v.plays == b.plays && v.first < b.first {
				best = name
			}
		}
		want = append(want, fmt.Sprintf("%d %s/%s %d: %s", rank, tr.artist, tr.title, tr.plays, best))
	}
	if len(want) < 10 {
		t.Fatalf("the fixture charts only %d tracks", len(want))
	}
	for limit := 1; limit <= len(want)+1; limit++ {
		for offset := 0; offset <= len(want)+1; offset++ {
			qq := allTime
			qq.Limit, qq.Offset = limit, offset
			c, err := f.svc.TopTracks(admin(t), qq)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for i, e := range entries(c) {
				got = append(got, e+": "+strings.SplitN(credits(c)[i], ": ", 2)[1])
			}
			page := want[min(offset, len(want)):min(offset+limit, len(want))]
			if !slices.Equal(got, page) || c.Total != int64(len(want)) {
				t.Fatalf("limit %d offset %d: %q (total %d), want %q (total %d)", limit, offset, got, c.Total, page, len(want))
			}
		}
	}
}

// rankOf is the rank at the start of an entries line.
func rankOf(line string) int {
	var r int
	_, _ = fmt.Sscan(line, &r)
	return r
}
