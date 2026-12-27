package rewind

import (
	"slices"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Viewer is who looks at Rewind, and today in the configured zone: the admin, who sees every card that is on, or a guest with what
// guests may see of those (ADR-0034).
type Viewer struct {
	Admin    bool
	Access   Access // a guest's; unused for the admin
	ShowMore bool   // whether a guest gets the longer lists (guest_show_more); unused for the admin
	Off      []Card // the cards the admin switched off, for everyone (ADR-0033)
	Today    int64
}

// May reports whether the viewer may open the period. It doesn't depend on what was heard.
func (v Viewer) May(p Period) bool {
	if v.Admin {
		return true
	}
	k := v.kind(p.Kind)
	return k.Enabled && k.Allows(p, v.Today)
}

// Opening is a kind of Rewind a viewer may open and the earliest period of it, nil when they may go back to the first listen.
type Opening struct {
	Kind timeframe.Kind
	From *Period
}

// Openings are the kinds the viewer may open, coarse to fine; never nil.
func (v Viewer) Openings() []Opening {
	out := []Opening{}
	for _, kind := range []timeframe.Kind{timeframe.AllTime, timeframe.Year, timeframe.Month, timeframe.Week} {
		switch k := v.kind(kind); {
		case v.Admin, k.Enabled && k.All:
			out = append(out, Opening{Kind: kind})
		case k.Enabled:
			from := k.earliest(kind, v.Today)
			out = append(out, Opening{Kind: kind, From: &from})
		}
	}
	return out
}

// Offer is a kind of Rewind a viewer may open: its periods from From to To, the newest available one, whether To is a preview, and
// which of them have listens, the latest first. Upcoming is the running period after To, nil once it is available and for all time: it
// can't be opened, and nothing is said of it but that it comes (Period.AvailableFrom).
type Offer struct {
	Kind     timeframe.Kind
	From, To Period
	Preview  bool
	Heard    []Period
	Upcoming *Period
}

// Offers are the periods to offer the viewer, in the order of Openings, never nil. days are the days with listens, in order;
// those after today, or in a period that isn't available yet, don't count. The periods begin with the first one within the reach that
// has a listen: where nothing was heard, a guest doesn't learn whether anything was before.
func (v Viewer) Offers(days []int64) []Offer {
	out := []Offer{}
	for _, open := range v.Openings() {
		reach := Reach{All: true}
		if !v.Admin {
			reach = v.kind(open.Kind).Reach
		}
		last := v.Today
		if open.Kind != timeframe.AllTime {
			last = min(last, Newest(open.Kind, v.Today).Last)
		}
		n, _ := slices.BinarySearch(days, last+1)
		first, from := last, 0
		if open.From != nil {
			from, _ = slices.BinarySearch(days, open.From.First)
		}
		if from < n {
			first = days[from]
		}
		o := Offer{Kind: open.Kind}
		o.From, o.To = Window(open.Kind, reach, v.Today, first)
		o.Preview = o.To.Preview(v.Today)
		if p := Of(open.Kind, v.Today); !p.Available(v.Today) {
			o.Upcoming = &p
		}
		for i := n; i > 0; {
			p := Of(open.Kind, days[i-1])
			if p.First < o.From.First {
				break
			}
			o.Heard = append(o.Heard, p)
			i, _ = slices.BinarySearch(days, p.First)
			if p.Kind == timeframe.AllTime {
				break
			}
		}
		out = append(out, o)
	}
	return out
}

// kind is a guest's access to a kind; all time goes back to the first listen, a kind that Rewind doesn't have is off.
func (v Viewer) kind(k timeframe.Kind) KindAccess {
	switch k {
	case timeframe.Year:
		return v.Access.Year
	case timeframe.Month:
		return v.Access.Month
	case timeframe.Week:
		return v.Access.Week
	case timeframe.AllTime:
		return KindAccess{Enabled: v.Access.AllTime, Reach: Reach{All: true}}
	default:
		return KindAccess{}
	}
}
