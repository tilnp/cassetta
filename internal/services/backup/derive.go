package backup

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// derive makes a filled database complete: the names its batches queued are recounted (ADR-0010), the covers computed under a new
// key (ADR-0022), the planner's statistics rebuilt (ADR-0003), and every invariant of `cassetta check` checked. A broken one is an
// error that names it: a bug, since the ingest path keeps them.
func derive(ctx context.Context, db persistence.FreshDatabase, log *slog.Logger) error {
	if err := ingest.NewService(db, log).Recount(ctx); err != nil {
		return err
	}
	covers := art.NewService(db, art.Options{Logger: log})
	defer covers.Close()
	if err := covers.Recompute(ctx); err != nil {
		return err
	}
	if err := covers.RotateKey(ctx); err != nil {
		return err
	}
	if err := db.AfterBulkWrite(ctx, persistence.BulkRestore); err != nil {
		return err
	}
	broken, err := check.Run(ctx, db)
	if err != nil {
		return err
	}
	if len(broken) > 0 {
		names := make([]string, len(broken))
		for i, v := range broken {
			names[i] = v.Invariant
		}
		return fmt.Errorf("backup: the restored database breaks %q", names)
	}
	return nil
}
