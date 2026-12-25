package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// Viewer is who looks at Rewind, and today in the configured zone: the admin, who sees everything, or a guest with what guests
// may see (ADR-0034).
type Viewer struct {
	Admin  bool
	Access Access // a guest's; unused for the admin
	Today  int64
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
