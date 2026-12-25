package lbsync

import (
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// replacedLock is a job lock that a restore of another user's backup releases right before a sync gets it.
type replacedLock struct {
	Locker
	t  *testing.T
	db *sqlite.DB
}

func (l replacedLock) TryAcquire() (func() error, error) {
	for _, q := range []string{
		"DELETE FROM accounts", "INSERT INTO accounts (id, lb_username, is_current, created_at) VALUES (99, 'alice', 1, 0)",
	} {
		if _, err := l.db.Write.ExecContext(l.t.Context(), q); err != nil {
			l.t.Error(err)
		}
	}
	return l.Locker.TryAcquire()
}

// TestSyncAfterARestore: a sync that was asked for while a restore ran syncs the account there is afterwards. With the one it read
// before it had the job lock it would store the old user's listens (ADR-0016, ADR-0017).
func TestSyncAfterARestore(t *testing.T) {
	for name, sync := range map[string]func(f fixture) error{
		"manual": func(f fixture) error {
			_, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental})
			f.svc.Wait()
			return err
		},
		"scheduled": func(f fixture) error { return f.svc.RunScheduled(t.Context()) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.onLB(raw(day, "a", "Robs", "T"))
			f.fake.AddUser("alice")
			f.svc.lock = replacedLock{Locker: f.svc.lock, t: t, db: f.db}
			if err := sync(f); err != nil {
				t.Fatal(err)
			}
			var listens, runs int
			if err := f.db.Read.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM listens),
				(SELECT count(*) FROM sync_runs WHERE account_id = 99 AND status = 'ok')`).Scan(&listens, &runs); err != nil {
				t.Fatal(err)
			}
			if listens != 0 || runs != 1 {
				t.Errorf("%d listens of the old user and %d good runs of the new one, want 0 and 1", listens, runs)
			}
		})
	}
}
