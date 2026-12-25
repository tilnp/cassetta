package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// Reach is how far back a guest may go in a kind of Rewind (ADR-0034): the current period and Previous ones before it, or every
// one. Previous counts only without All. All time has none.
type Reach struct {
	All      bool `json:"unlimited"`
	Previous int  `json:"lookback"`
}

// Allows reports whether p is within the reach: not in the future, and not too far back. It doesn't depend on what was heard
// when, so a refusal says nothing about it.
func (r Reach) Allows(p Period, today int64) bool {
	if p.Kind == timeframe.AllTime {
		return true
	}
	return p.First <= today && (r.All || p.First >= r.earliest(p.Kind, today).First)
}

// earliest is the first period within a reach that isn't every one.
func (r Reach) earliest(kind timeframe.Kind, today int64) Period {
	p := Of(kind, today)
	for range r.Previous {
		q, ok := p.Previous()
		if !ok {
			break
		}
		p = q
	}
	return p
}

// Window is the first and the last period of kind to offer: up to the current one, as far back as the reach goes, and not
// before the one that contains the day of the first listen.
func Window(kind timeframe.Kind, r Reach, today, firstListen int64) (from, to Period) {
	to = Of(kind, today)
	from = Of(kind, min(firstListen, today))
	if kind != timeframe.AllTime && !r.All {
		if e := r.earliest(kind, today); e.First > from.First {
			from = e
		}
	}
	return from, to
}
