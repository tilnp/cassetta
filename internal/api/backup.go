package api

import (
	"context"
	"io"
	"net/http"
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
	if isHead(ctx) {
		return backupResponse(func(w http.ResponseWriter) error {
			w.WriteHeader(http.StatusOK)
			return nil
		}), s.backups.CanDownload(ctx)
	}
	return backupResponse(func(w http.ResponseWriter) error { return s.backups.Download(ctx, w) }), nil
}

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
