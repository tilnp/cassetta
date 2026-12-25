package persistence

// CoverCandidate is a cover an album, a track or an artist could have (ADR-0022): for an album a release MBID some of its
// counted listens name, for a track or an artist one of their albums with its cover.
type CoverCandidate struct {
	MBID       string // the cover's release MBID, as stored: not checked
	ReleaseID  int64  // the album the cover is from
	Plays      int64  // the entity's counted listens with it
	FirstHeard int64  // the earliest local_ts among them
	Hidden     bool   // the album or its album artist is hidden or excluded; false for an album's own cover
}
