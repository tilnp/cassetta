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

-- name: LastSync :one
SELECT id, account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected,
  lb_count, local_count, error
FROM sync_runs WHERE status IN ('ok', 'failed') ORDER BY finished_at DESC, id DESC LIMIT 1;

-- name: FailInterruptedSyncs :execrows
UPDATE sync_runs SET status = 'failed', error = ?, finished_at = ? WHERE status = 'running';

-- name: NewestListenedAt :one
SELECT listened_at FROM listens WHERE account_id = ? ORDER BY listened_at DESC LIMIT 1;

-- name: CountListens :one
SELECT COUNT(*) FROM listens WHERE account_id = ?;
