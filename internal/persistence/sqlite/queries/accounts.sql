-- name: CreateAccount :one
INSERT INTO accounts (lb_username, created_at, is_current) VALUES (?, ?, ?) RETURNING id;

-- name: CurrentAccount :one
SELECT id, lb_username, created_at, is_current FROM accounts WHERE is_current = 1;

-- name: Accounts :many
SELECT id, lb_username, created_at, is_current FROM accounts ORDER BY id;
