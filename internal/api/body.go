package api

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// unreadLinger is how long the server goes on reading the rest of a body after an answer that didn't wait for it: long
// enough for the client to get the answer before the connection is cut, as net/http's own pause before such a cut.
const unreadLinger = 500 * time.Millisecond

// closeUnread ends the connection of a request whose body wasn't read to its end, instead of waiting for the rest
// (ADR-0020). A request with a body is marked to be closed after the answer until its body has been read to its end: to
// keep the connection, net/http would wait for the rest before it sends a header, up to the read deadline if the client
// stalls. And once an answer closes the connection, the read deadline moves to unreadLinger from now: net/http still
// reads up to 256 KiB of the rest after the answer, which would hold a shutdown up. It goes around everything that reads
// or replaces the body.
func closeUnread(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Connection", "close")
		r.Body = &markedBody{ReadCloser: r.Body, header: w.Header()}
		defer func() {
			if w.Header().Get("Connection") == "close" {
				_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(unreadLinger))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// markedBody is a request's body that takes closeUnread's mark back at its end: nothing is left unread.
type markedBody struct {
	io.ReadCloser
	header http.Header // the answer's
}

func (b *markedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		b.header.Del("Connection")
	}
	return n, err
}
