package auth

import "time"

// StartSession exposes startSession, which only Login calls, to the session tests.
var StartSession = (*Service).startSession

// Len is how many clients b tracks.
func (b *Backoff) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients)
}

// WrapVerify wraps s's password check, so a test can count or block verifications.
func WrapVerify(s *Service, wrap func(next func(string) bool) func(string) bool) {
	s.verify = wrap(s.verify)
}

// SetVerifyWait shortens how long a login waits for a verification slot.
func SetVerifyWait(s *Service, d time.Duration) { s.verifyWait = d }

// SetWriterWait shortens how long a sign-in or sign-out waits for the database's writer.
func SetWriterWait(s *Service, d time.Duration) { s.writerWait = d }

// VerifyWait is how long a login waits for a verification slot.
const VerifyWait = verifyWait
