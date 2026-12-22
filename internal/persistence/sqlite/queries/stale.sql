-- name: QueueStale :exec
INSERT INTO stale_entities (what, entity_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: NextStale :many
SELECT what, entity_id FROM stale_entities
WHERE what > sqlc.arg(after_what) OR (what = sqlc.arg(after_what) AND entity_id > sqlc.arg(after_id))
ORDER BY what, entity_id
LIMIT sqlc.arg(max);

-- name: DropStale :exec
DELETE FROM stale_entities WHERE what = ? AND entity_id = ?;
