package auth

// StartSession exposes startSession, which only Login calls, to the session tests.
var StartSession = (*Service).startSession

// Len is how many clients b tracks.
func (b *Backoff) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients)
}
