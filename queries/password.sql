-- name: GetPasswordCredential :one
SELECT * FROM password_credential WHERE project_id = $1 AND user_id = $2;

-- name: UpsertPasswordCredential :one
INSERT INTO password_credential (user_id, project_id, hash_sealed, algorithm, normalized, change_required, breached_at, breach_checked_at, created_at, updated_at)
VALUES (
    sqlc.arg('user_id'), sqlc.arg('project_id'), sqlc.arg('hash_sealed'), sqlc.arg('algorithm'), sqlc.arg('normalized'), sqlc.arg('change_required'),
    NULL, sqlc.narg('breach_checked_at'), sqlc.arg('now'), sqlc.arg('now')
)
ON CONFLICT (user_id) DO UPDATE SET
    hash_sealed = EXCLUDED.hash_sealed,
    algorithm = EXCLUDED.algorithm,
    normalized = EXCLUDED.normalized,
    change_required = EXCLUDED.change_required,
    breached_at = NULL,
    breach_checked_at = EXCLUDED.breach_checked_at,
    updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: RehashPasswordCredential :execrows
UPDATE password_credential SET hash_sealed = sqlc.arg('hash_sealed'), algorithm = sqlc.arg('algorithm'), normalized = TRUE, updated_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id') AND hash_sealed = sqlc.arg('previous');

-- name: RecordPasswordBreachCheck :one
UPDATE password_credential
SET
    breach_checked_at = sqlc.arg('now'),
    breached_at = CASE WHEN sqlc.arg('breached')::BOOLEAN THEN COALESCE(breached_at, sqlc.arg('now')) ELSE breached_at END
WHERE user_id = sqlc.arg('user_id')
RETURNING *;

-- name: RequirePasswordChange :one
UPDATE password_credential SET change_required = TRUE, updated_at = sqlc.arg('now')
WHERE project_id = sqlc.arg('project_id') AND user_id = sqlc.arg('user_id')
RETURNING *;

-- name: DeletePasswordCredential :execrows
DELETE FROM password_credential WHERE project_id = $1 AND user_id = $2;

-- name: UserHasSecondFactor :one
SELECT
    EXISTS (SELECT 1 FROM totp_factor WHERE totp_factor.user_id = $1 AND confirmed_at IS NOT NULL)
    OR EXISTS (SELECT 1 FROM passkey WHERE passkey.user_id = $1);

-- name: RevokeUserBrowserSessions :execrows
UPDATE browser_session SET revoked_at = sqlc.arg('now')
WHERE end_user_id = sqlc.arg('end_user_id') AND revoked_at IS NULL AND expires_at > sqlc.arg('now');
