// Package time derives local time for statistics (ADR-0014). LocalTS is the only writer of listens.local_ts.
package time

import "time"

// LocalTS is the wall-clock time of listenedAt (unix seconds, UTC) in loc, written as seconds as if that wall clock
// were UTC. Calendar periods are then plain integer ranges on it, with no DST arithmetic at query time. In the
// repeated hour of a fall DST change two instants share one local_ts. A nil loc is UTC.
func LocalTS(listenedAt int64, loc *time.Location) int64 {
	if loc == nil {
		loc = time.UTC
	}
	_, offset := time.Unix(listenedAt, 0).In(loc).Zone()
	return listenedAt + int64(offset)
}
