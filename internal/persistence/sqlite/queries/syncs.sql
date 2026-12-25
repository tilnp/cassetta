-- name: CreateSyncRun :one
INSERT INTO sync_runs (account_id, mode, status, started_at, finished_at) VALUES (?, ?, ?, ?, ?) RETURNING id;

-- name: UpdateSyncProgress :exec
UPDATE sync_runs SET fetched = ?, inserted = ?, updated = ?, vanished = ?, rejected = ?
WHERE id = ? AND status = 'running';

-- name: FinishSyncRun :execrows
UPDATE sync_runs SET status = ?, error = ?, fetched = ?, inserted = ?, updated = ?, vanished = ?, rejected = ?,
  lb_count = ?, local_count = ?, finished_at = ?
WHERE id = ? AND status = 'running';

-- name: SyncRun :one
SELECT id, account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected,
  lb_count, local_count, error
FROM sync_runs WHERE id = ?;

-- name: SyncRuns :many
SELECT id, account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected,
  lb_count, local_count, error
FROM sync_runs WHERE account_id = ? ORDER BY id DESC LIMIT ?;

-- name: FailInterruptedSyncs :execrows
UPDATE sync_runs SET status = 'failed', error = ?, finished_at = ? WHERE status = 'running';

-- name: NewestCoveredListenedAt :one
-- The newest listen a sync is known to have covered: listened at or before the start of the account's latest ok
-- incremental or full sync that started by now, or, before any, the newest exported one; never one dated after now
-- or after its own submission (a client's clock ahead).
SELECT l.listened_at FROM listens l
WHERE l.account_id = sqlc.arg(account_id) AND l.listened_at <= sqlc.arg(now)
  AND (l.inserted_at IS NULL OR l.listened_at <= l.inserted_at) AND (
  l.listened_at <= (SELECT r.started_at FROM sync_runs r WHERE r.account_id = sqlc.arg(account_id) AND r.status = 'ok'
    AND r.mode IN ('incremental', 'full') AND r.started_at <= sqlc.arg(now)
    ORDER BY r.started_at DESC, r.id DESC LIMIT 1)
  OR l.origin = 'export' AND NOT EXISTS (SELECT 1 FROM sync_runs r WHERE r.account_id = sqlc.arg(account_id)
    AND r.status = 'ok' AND r.mode IN ('incremental', 'full') AND r.started_at <= sqlc.arg(now)))
ORDER BY l.listened_at DESC LIMIT 1;

-- name: CountListens :one
SELECT COUNT(*) FROM listens WHERE account_id = ?;

-- name: FinishedSyncRuns :many
SELECT id, account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected,
  lb_count, local_count, error
FROM sync_runs WHERE status <> 'running' ORDER BY id;

-- name: AddSyncRun :exec
INSERT INTO sync_runs (account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected,
  lb_count, local_count, error)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
