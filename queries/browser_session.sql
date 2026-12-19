-- name: CreateBrowserSession :one
INSERT INTO browser_session (id, project_id, end_user_id, token_hash, amr, aal, auth_time, ip_address, user_agent, created_at, last_seen_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetBrowserSessionByToken :one
SELECT * FROM browser_session WHERE project_id = $1 AND token_hash = $2;

-- name: GetBrowserSession :one
SELECT * FROM browser_session WHERE project_id = $1 AND id = $2;

-- name: ReauthenticateBrowserSession :one
UPDATE browser_session SET amr = $2, aal = $3, auth_time = $4, last_seen_at = $5 WHERE id = $1 RETURNING *;

-- name: TouchBrowserSession :exec
UPDATE browser_session SET last_seen_at = $2 WHERE id = $1;

-- name: RevokeBrowserSession :execrows
UPDATE browser_session SET revoked_at = sqlc.arg('now') WHERE id = sqlc.arg('id') AND revoked_at IS NULL;

-- name: RevokeBrowserSessionSessions :execrows
UPDATE session
SET revoked_at = sqlc.arg('now'), revoke_cause = sqlc.arg('cause')
WHERE browser_session_id = sqlc.arg('browser_session_id') AND revoked_at IS NULL AND expires_at > sqlc.arg('now');

-- name: DeleteExpiredBrowserSessions :execrows
DELETE FROM browser_session WHERE expires_at < $1;
