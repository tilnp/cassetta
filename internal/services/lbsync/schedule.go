package lbsync

import "time"

// NextRun is when the first scheduled sync after now runs (ADR-0017): at local midnight + k × intervalHours in loc,
// for each k within the day. A local time a DST change skips runs at the instant time.Date maps it to, which may
// be another run's (it runs once) or fall on the evening before (a skipped midnight); one that comes twice runs
// once. An interval that doesn't divide a day counts as 24 (settings allows none).
func NextRun(now time.Time, loc *time.Location, intervalHours int) time.Time {
	if intervalHours < 1 || 24%intervalHours != 0 {
		intervalHours = 24
	}
	y, m, d := now.In(loc).Date()
	for day := 0; ; day++ { // ends by day 2: that day's midnight is after now, whatever the zone does
		for h := 0; h < 24; h += intervalHours {
			if t := time.Date(y, m, d+day, h, 0, 0, 0, loc); t.After(now) {
				return t
			}
		}
	}
}
