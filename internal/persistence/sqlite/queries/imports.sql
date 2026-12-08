-- name: CreateImportJob :one
INSERT INTO import_jobs (account_id, status, bytes, created_at) VALUES (?, 'running', ?, ?) RETURNING id;

-- name: SetImportTotal :exec
UPDATE import_jobs SET total = ? WHERE id = ?;

-- name: UpdateImportProgress :exec
UPDATE import_jobs SET listens = ?, inserted = ?, rejected = ? WHERE id = ? AND status = 'running';

-- name: FinishImportJob :execrows
UPDATE import_jobs SET status = ?, error = ?, listens = ?, inserted = ?, rejected = ?, finished_at = ?
WHERE id = ? AND status = 'running';

-- name: ImportJob :one
SELECT id, account_id, status, bytes, total, listens, inserted, rejected, error, created_at, finished_at
FROM import_jobs WHERE id = ?;

-- name: FailInterruptedImports :execrows
UPDATE import_jobs SET status = 'failed', error = ?, finished_at = ? WHERE status IN ('queued', 'running');
