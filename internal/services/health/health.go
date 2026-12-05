// Package health reports liveness and readiness (ADR-0021). Readiness checks the database and its migration
// version, never ListenBrainz.
package health

import "time"

// LastSync is the latest finished sync that wasn't skipped.
type LastSync struct {
	At time.Time
	OK bool
}

// Report is the readiness of the server.
type Report struct {
	Ready    bool
	LastSync *LastSync // nil before the first sync
}
