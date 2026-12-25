-- name: CreateSession :exec
INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?);

-- name: SessionByHash :one
SELECT token_hash, created_at, expires_at, last_seen_at FROM sessions WHERE token_hash = ?;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = sqlc.arg(at) WHERE token_hash = sqlc.arg(token_hash) AND last_seen_at < sqlc.arg(at);

-- name: DeleteSession :execrows
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= sqlc.arg(now) OR last_seen_at <= sqlc.arg(idle_cutoff);

-- name: DeleteAllSessions :execrows
DELETE FROM sessions;

-- name: AllSessions :many
SELECT token_hash, created_at, expires_at, last_seen_at FROM sessions;
