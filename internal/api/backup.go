package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Backups makes backups (ADR-0019); services/backup implements it.
type Backups interface {
	// Download writes a backup to w. An error before its first write leaves w untouched.
	Download(ctx context.Context, w io.Writer) error
	// CanDownload is the error Download would begin with.
	CanDownload(ctx context.Context) error
}

func (s strictServer) GetBackup(ctx context.Context, _ gen.GetBackupRequestObject) (gen.GetBackupResponseObject, error) {
	if s.backups == nil {
		return nil, errs.ErrUnavailable
	}
	if s.download.stopping.Err() != nil {
		return nil, errs.ErrUnavailable
	}
	if isHead(ctx) {
		return backupResponse(func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusOK)
			return nil
		}), s.backups.CanDownload(ctx)
	}
	return backupResponse(func(w http.ResponseWriter) error { return s.download.run(ctx, w, s.backups.Download) }), nil
}

// Download limits (ADR-0019): a backup holds a snapshot of the database open until its client has taken it.
const (
	BackupIdleTimeout = WriteTimeout // the longest wait for the client to take the next bytes
	BackupTimeout     = time.Hour    // the longest a download may take in all
)

// downloadLimits bound a streamed answer.
type downloadLimits struct {
	idle     time.Duration
	total    time.Duration
	stopping context.Context // done once the server shuts down: the download ends at once
}

// run lets write send an answer to w that may take longer than the server's fixed timeouts, within the limits. Past them, or once
// the server shuts down, w's writes fail, also one that waits for the client, and the context write gets is done.
func (l downloadLimits) run(ctx context.Context, w http.ResponseWriter, write func(context.Context, io.Writer) error) error {
	end := time.Now().Add(l.total)
	ctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	d := &downloadWriter{w: w, rc: http.NewResponseController(w), idle: l.idle, end: end}
	interrupted := make(chan struct{})
	stop := context.AfterFunc(l.stopping, func() {
		defer close(interrupted)
		cancel()
		d.interrupt()
	})
	defer stop() // also when write panics
	err := write(ctx, d)
	if !stop() {
		<-interrupted // it moves the write deadline, which must not happen after the answer's end or to the next one
	}
	if err == nil || !responseStarted(w) {
		_ = d.rc.SetWriteDeadline(time.Now().Add(l.idle)) // what is left to send: the end of the file, or a problem instead of it
	}
	if err != nil && l.stopping.Err() != nil {
		return errors.Join(errs.ErrUnavailable, err)
	}
	return err
}

// downloadWriter moves the connection's write deadline before each write.
type downloadWriter struct {
	w    http.ResponseWriter
	rc   *http.ResponseController
	idle time.Duration
	end  time.Time

	mu          sync.Mutex // never held during a write; guards what follows and the write deadline
	interrupted bool
}

func (d *downloadWriter) Write(p []byte) (int, error) {
	if err := d.extend(); err != nil {
		return 0, err
	}
	return d.w.Write(p)
}

func (d *downloadWriter) extend() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.interrupted || !now.Before(d.end) {
		return errDownloadCut
	}
	deadline := now.Add(d.idle)
	if deadline.After(d.end) {
		deadline = d.end
	}
	_ = d.rc.SetWriteDeadline(deadline) // a writer without deadlines (a test's recorder) keeps the server's own timeouts
	return nil
}

// interrupt fails a write that waits for the client, and every later one.
func (d *downloadWriter) interrupt() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.interrupted = true
	_ = d.rc.SetWriteDeadline(time.Now())
}

var errDownloadCut = errors.New("api: the download took longer than its limit, or the server is shutting down")

// backupResponse answers with the file it writes. The headers go out with the first byte: an error before it is answered with
// a problem, one after it breaks the connection off (ErrorWriter.Write), so a part never looks like a whole file.
type backupResponse func(w http.ResponseWriter) error

// VisitGetBackupResponse sends the answer.
func (b backupResponse) VisitGetBackupResponse(w http.ResponseWriter) error {
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="cassetta-backup-`+time.Now().UTC().Format("2006-01-02-150405")+`.zip"`)
	return b(w)
}

type headKey struct{}

// withHead tells the handlers a HEAD request, which the ServeMux sends to the GET operation: one that would do much for
// an answer nobody gets asks isHead.
func withHead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			r = r.WithContext(context.WithValue(r.Context(), headKey{}, true))
		}
		next.ServeHTTP(w, r)
	})
}

func isHead(ctx context.Context) bool { return ctx.Value(headKey{}) != nil }
