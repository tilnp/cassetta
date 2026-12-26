package rewind

// SetMaxBytes bounds the memory of a computation.
func SetMaxBytes(s *Service, n int) { s.maxBytes = n }
