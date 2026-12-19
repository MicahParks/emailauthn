-- name: CreatePersonalAccessToken :one
INSERT INTO personal_access_token (account_id, display_name, prefix, secret_hash, read_only, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: AuthenticatePersonalAccessToken :one
SELECT
    sqlc.embed(personal_access_token),
    sqlc.embed(account),
    end_user.email
FROM
    personal_access_token
    JOIN account ON account.id = personal_access_token.account_id
    JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE
    personal_access_token.secret_hash = $1
    AND personal_access_token.revoked_at IS NULL
    AND (personal_access_token.expires_at IS NULL OR personal_access_token.expires_at > sqlc.arg('now')::TIMESTAMPTZ)
    AND end_user.blocked_at IS NULL;

-- name: TouchPersonalAccessToken :exec
UPDATE personal_access_token SET last_used_at = date_trunc('hour', sqlc.arg('now')::TIMESTAMPTZ) WHERE id = $1;

-- name: ListPersonalAccessTokens :many
SELECT * FROM personal_access_token WHERE account_id = $1 AND revoked_at IS NULL ORDER BY id DESC;

-- name: CountLivePersonalAccessTokens :one
SELECT COUNT(*) FROM personal_access_token
WHERE account_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > sqlc.arg('now')::TIMESTAMPTZ);

-- name: RevokePersonalAccessToken :one
UPDATE personal_access_token SET revoked_at = sqlc.arg('now')::TIMESTAMPTZ
WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL
RETURNING *;
