package rewind

// SetMaxBytes bounds the memory of the catalog and of each scan.
func SetMaxBytes(s *Service, n int) { s.maxBytes = n }
