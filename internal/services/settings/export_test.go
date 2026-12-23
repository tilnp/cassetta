package settings

import "time"

// SetWriterWait shortens how long a save waits for the database's writer.
func SetWriterWait(s *Service, d time.Duration) { s.writerWait = d }
