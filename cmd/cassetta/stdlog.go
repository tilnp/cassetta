package main

import (
	"log"
	"log/slog"
	"strings"
)

// takeStdLog makes Go's standard logger write into Cassetta's log, without the text: a library can put anything there. net/http's
// client, which can't be given a logger, quotes what another server sent on an idle connection, and that never goes into a
// log (ADR-0020). What is left is where the line came from ("transport.go:2668"), which leads to the text in the source. The
// HTTP server's own errors don't come this way: they have a logger of their own (api.NewHTTPServer) and are logged in
// full. restore undoes it.
func takeStdLog(logger *slog.Logger) (restore func()) {
	out, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	log.SetFlags(log.Lshortfile) // a line is then "<file>:<line>: <text>"
	log.SetPrefix("")
	log.SetOutput(stdLog{logger})
	return func() {
		log.SetOutput(out)
		log.SetFlags(flags)
		log.SetPrefix(prefix)
	}
}

type stdLog struct{ log *slog.Logger }

// Write gets one whole line of the standard logger at a time.
func (w stdLog) Write(line []byte) (int, error) {
	source, _, _ := strings.Cut(string(line), ": ")
	w.log.Warn("a library wrote to Go's standard log, its text is left out", "source", source)
	return len(line), nil
}
