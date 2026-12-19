-- name: CreateOauthAuthorization :one
INSERT INTO oauth_authorization (client_id, client_name, redirect_uri, scope, state, code_challenge, auth_method, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetOauthAuthorization :one
SELECT * FROM oauth_authorization WHERE id = $1;

-- name: ApproveOauthAuthorization :one
UPDATE oauth_authorization
SET
    account_id = sqlc.arg('account_id'),
    granted_scope = sqlc.arg('granted_scope'),
    code_hash = sqlc.arg('code_hash'),
    code_expires_at = sqlc.arg('code_expires_at'),
    decided_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND decided_at IS NULL AND expires_at > sqlc.arg('now')
RETURNING *;

-- name: DenyOauthAuthorization :one
UPDATE oauth_authorization
SET decided_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND decided_at IS NULL AND expires_at > sqlc.arg('now')
RETURNING *;

-- name: ConsumeOauthCode :one
UPDATE oauth_authorization
SET code_consumed_at = sqlc.arg('now')
WHERE code_hash = sqlc.arg('code_hash') AND code_consumed_at IS NULL AND code_expires_at > sqlc.arg('now')
RETURNING *;

-- name: DeleteExpiredOauthAuthorizations :execrows
DELETE FROM oauth_authorization
WHERE expires_at < sqlc.arg('now') AND (code_expires_at IS NULL OR code_expires_at < sqlc.arg('now'));

-- name: CreateOauthConnection :one
INSERT INTO oauth_connection (account_id, client_id, client_name, auth_method, scope, seed_encrypted, created_at, refreshed_at, expires_at)
VALUES (sqlc.arg('account_id'), sqlc.arg('client_id'), sqlc.arg('client_name'), sqlc.arg('auth_method'), sqlc.arg('scope'), sqlc.arg('seed_encrypted'), sqlc.arg('now'), sqlc.arg('now'), sqlc.arg('expires_at'))
RETURNING *;

-- name: GetOauthConnectionAccount :one
SELECT sqlc.embed(oauth_connection), sqlc.embed(account), end_user.email
FROM oauth_connection
JOIN account ON account.id = oauth_connection.account_id
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE oauth_connection.id = $1;

-- name: LockOauthConnection :one
SELECT * FROM oauth_connection WHERE id = $1 FOR UPDATE;

-- name: RotateOauthConnection :one
UPDATE oauth_connection
SET refresh_counter = refresh_counter + 1, refreshed_at = sqlc.arg('now'), expires_at = sqlc.arg('expires_at')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: TouchOauthConnection :exec
UPDATE oauth_connection SET last_used_at = sqlc.arg('now') WHERE id = sqlc.arg('id');

-- name: ListOauthConnections :many
SELECT * FROM oauth_connection WHERE account_id = sqlc.arg('account_id') AND expires_at > sqlc.arg('now') ORDER BY id DESC;

-- name: DeleteOauthConnection :execrows
DELETE FROM oauth_connection WHERE id = $1;

-- name: DeleteAccountOauthConnection :one
DELETE FROM oauth_connection WHERE id = $1 AND account_id = $2 RETURNING *;

-- name: DeleteExpiredOauthConnections :execrows
DELETE FROM oauth_connection WHERE expires_at < $1;

-- name: UseOauthAssertion :execrows
INSERT INTO oauth_assertion (client_id, jti, expires_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: DeleteExpiredOauthAssertions :execrows
DELETE FROM oauth_assertion WHERE expires_at < $1;
