-- name: CreateSession :one
INSERT INTO session (
    id, project_id, end_user_id, oidc_client_id, browser_session_id, scope, amr, aal, auth_time,
    refresh_seed_encrypted, ip_address, user_agent, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetSession :one
SELECT * FROM session WHERE project_id = $1 AND id = $2;

-- name: GetSessionForUpdate :one
SELECT * FROM session WHERE id = $1 FOR UPDATE;

-- name: RotateSession :one
UPDATE session SET refresh_counter = refresh_counter + 1, refreshed_at = $2 WHERE id = $1 RETURNING *;

-- name: ReauthenticateSession :one
UPDATE session SET amr = $2, aal = $3, auth_time = $4 WHERE id = $1 RETURNING *;

-- name: RevokeSession :one
UPDATE session
SET revoked_at = COALESCE(revoked_at, sqlc.arg('now')), revoke_cause = COALESCE(revoke_cause, sqlc.arg('cause'))
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: RevokeEndUserSessions :execrows
UPDATE session
SET revoked_at = sqlc.arg('now'), revoke_cause = sqlc.arg('cause')
WHERE
    end_user_id = sqlc.arg('end_user_id')
    AND revoked_at IS NULL
    AND expires_at > sqlc.arg('now')
    AND (sqlc.narg('keep')::UUID IS NULL OR id <> sqlc.narg('keep'));

-- name: ListSessions :many
SELECT *
FROM session
WHERE
    end_user_id = sqlc.arg('end_user_id')
    AND (sqlc.narg('before')::UUID IS NULL OR id < sqlc.narg('before'))
    AND (sqlc.arg('show_inactive')::BOOLEAN OR (revoked_at IS NULL AND expires_at > NOW()))
ORDER BY id DESC
LIMIT sqlc.arg('row_limit');

-- name: DeleteExpiredSessions :execrows
DELETE FROM session WHERE expires_at < $1;
