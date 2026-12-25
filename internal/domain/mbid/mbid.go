// Package mbid knows the form of a MusicBrainz identifier.
package mbid

// Valid reports whether s is an MBID in MusicBrainz's canonical form: a lowercase UUID with dashes. Only those become
// entity attributes and covers, since they end up in URLs and file names (ADR-0022); the listen keeps whatever its
// source sent.
func Valid(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
