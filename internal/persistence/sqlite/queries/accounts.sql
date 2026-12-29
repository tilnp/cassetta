-- name: CreateAccount :one
INSERT INTO accounts (lb_username, created_at, is_current) VALUES (?, ?, ?) RETURNING id;

-- name: CurrentAccount :one
SELECT id, lb_username, created_at, is_current FROM accounts WHERE is_current = 1;

-- name: Accounts :many
SELECT id, lb_username, created_at, is_current FROM accounts ORDER BY id;

-- name: IsNewInstallation :one
SELECT CAST(NOT EXISTS (SELECT 1 FROM accounts)
        AND NOT EXISTS (SELECT 1 FROM settings WHERE key IN ('admin_password_hash', 'admin_credential')) AS INTEGER) AS is_new;
