package lbclient

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// Listen is a listen a walk yields: decoded, or Malformed when it isn't a listen object of the expected types
// (listen.DecodeLB), to be counted as rejected; OverLimit is a malformed listen that is only too large
// (listen.ErrOverLimit). A malformed listen whose time and msid read is Identified: ListenedAt
// and RecordingMSID are its identity (ADR-0006), else zero.
type Listen struct {
	Raw           listen.Raw
	Malformed     bool
	OverLimit     bool
	Identified    bool
	ListenedAt    int64
	RecordingMSID string
}

// Window bounds a walk: listens before Before (no bound when 0) back to Since. The walk stops once a page reaches
// below Since, and yields no listen whose listened_at it knows to be older. Skipped, when set, is told each second
// whose listens the walk couldn't all fetch (more than a page).
type Window struct {
	Before  int64
	Since   int64
	Skipped func(second int64)
}

// Walk pages backward through user's listens in w (ADR-0017), calling fn with each page's listens that no earlier
// page yielded, newest first, each once (a listen LB sends twice in a page is one listen: one identity, ADR-0006);
// fn's error ends the walk with it. It ends at an empty page.
//
// max_ts is exclusive, so the next page starts at the oldest second of the last one plus one: that second is fetched
// again, and its listens (and those whose time it can't read) are deduplicated against the last page's. A page all
// in one second moves below it; if that page is full, the second may hold more listens than a page, which max_ts
// can't reach: the rest of it is skipped and logged.
func (c *Client) Walk(ctx context.Context, user string, w Window, fn func([]Listen) error) error {
	maxTS := w.Before
	var prev map[string]bool // keys of the last page's listens the next page fetches again
	for {
		page, err := c.Listens(ctx, user, maxTS)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			return nil
		}
		entries := make([]entry, len(page))
		oldest := int64(math.MaxInt64)
		for i, b := range page {
			entries[i] = decode(b)
			e := entries[i]
			if e.known && maxTS != 0 && e.ts >= maxTS { // an earlier page yielded it, or the page can't be paged from
				return fmt.Errorf("lbclient: walk: a listen past its page's max_ts: %w", ErrUpstream)
			}
			if e.known && e.ts < oldest {
				oldest = e.ts
			}
		}
		if oldest == math.MaxInt64 {
			return fmt.Errorf("lbclient: walk: a page without a listen time to page from: %w", ErrUpstream)
		}
		out := make([]Listen, 0, len(entries))
		seen := make(map[string]bool, len(entries)) // a listen sent twice in the page is yielded once
		for _, e := range entries {
			if prev[e.key] || seen[e.key] || e.known && e.ts < w.Since {
				continue
			}
			seen[e.key] = true
			out = append(out, e.Listen)
		}
		if len(out) > 0 {
			if err := fn(out); err != nil {
				return err
			}
		}
		if oldest < w.Since {
			return nil
		}
		next := oldest + 1
		below := maxTS != 0 && next >= maxTS // the page's known listens are all one second, maxTS-1
		if below {
			if len(page) == c.page {
				c.log.WarnContext(ctx, "more listens in one second than a page: the rest of that second is skipped",
					"pageSize", c.page)
				if w.Skipped != nil {
					w.Skipped(oldest)
				}
			}
			next = oldest
		}
		// The next page fetches the oldest second again, unless it starts below it; a listen whose time is unknown
		// may come again either way.
		prev = make(map[string]bool)
		for _, e := range entries {
			if !e.known || e.ts == oldest && !below {
				prev[e.key] = true
			}
		}
		if next <= 0 { // nothing comes before second 0, and max_ts 0 would mean no bound
			return nil
		}
		maxTS = next
	}
}

// entry is a page's listen with its time, when it can be read, and its dedupe key.
type entry struct {
	Listen
	ts    int64
	known bool
	key   string
}

// decode reads a listen, and the time of a malformed one when it can. Its key is its identity (ADR-0006) when its
// time and msid read, else a digest of its bytes: LB sends the same listen the same way twice, but may change a
// listen's bytes when it re-maps it between two requests. A malformed listen's identity is a key of its own, so that
// a decoded copy of the same listen is never dropped in favour of a malformed one.
func decode(b json.RawMessage) entry {
	raw, err := listen.DecodeLB(b)
	if err != nil { // its time, if it reads, still pages and bounds the walk
		ts, known := listen.ListenedAtOfLB(b)
		e := entry{Listen: Listen{Malformed: true, OverLimit: errors.Is(err, listen.ErrOverLimit)}, ts: ts, known: known}
		msid := listen.RecordingMSIDOfLB(b)
		if known && msid != "" {
			e.Identified, e.ListenedAt, e.RecordingMSID = true, ts, msid
		}
		e.key = key("malformed", e, msid, b)
		return e
	}
	e := entry{Listen: Listen{Raw: raw}}
	ts, reason := listen.ListenedAt(raw.ListenedAt)
	e.ts, e.known = ts, reason == listen.Valid
	e.key = key("listen", e, raw.RecordingMSID, b)
	return e
}

// key is a listen's identity in kind's namespace when its time and msid read, else a digest of its bytes.
func key(kind string, e entry, msid string, b []byte) string {
	if e.known && msid != "" {
		return kind + "\x00" + strconv.FormatInt(e.ts, 10) + "\x00" + msid
	}
	return digest(b)
}

func digest(b []byte) string {
	d := sha256.Sum256(b)
	return "sha256:" + string(d[:])
}
