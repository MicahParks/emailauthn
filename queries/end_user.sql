-- name: GetEndUser :one
SELECT * FROM end_user_with_email WHERE project_id = $1 AND id = $2;

-- name: GetEndUserForUpdate :one
SELECT * FROM end_user WHERE project_id = $1 AND id = $2 FOR UPDATE;

-- name: GetEndUserByAddress :one
SELECT end_user_with_email.*
FROM end_user_with_email
JOIN user_email ON user_email.user_id = end_user_with_email.id
WHERE user_email.project_id = $1 AND user_email.address = $2;

-- name: GetEndUserByExternalID :one
SELECT * FROM end_user_with_email WHERE project_id = $1 AND external_id = $2;

-- name: CreateEndUser :one
INSERT INTO end_user (project_id, display_name, external_id, metadata, custom_claims, blocked_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateEndUser :one
UPDATE end_user
SET
    display_name = COALESCE(sqlc.narg('display_name'), display_name),
    external_id = CASE WHEN sqlc.arg('set_external_id')::BOOLEAN THEN sqlc.narg('external_id') ELSE external_id END,
    metadata = COALESCE(sqlc.narg('metadata'), metadata),
    custom_claims = COALESCE(sqlc.narg('custom_claims'), custom_claims),
    blocked_at = CASE
        WHEN sqlc.narg('blocked')::BOOLEAN IS NULL THEN blocked_at
        WHEN sqlc.narg('blocked') THEN COALESCE(blocked_at, NOW())
        ELSE NULL
    END,
    updated_at = NOW()
WHERE
    project_id = sqlc.arg('project_id')
    AND id = sqlc.arg('id')
RETURNING *;

-- name: MarkEndUserSignedIn :exec
UPDATE end_user SET last_sign_in_at = $2, updated_at = $2 WHERE id = $1;

-- name: DeleteEndUser :execrows
DELETE FROM end_user WHERE project_id = $1 AND id = $2;

-- name: ListEndUsers :many
SELECT *
FROM end_user_with_email
WHERE
    end_user_with_email.project_id = sqlc.arg('project_id')
    AND (sqlc.narg('before')::UUID IS NULL OR end_user_with_email.id < sqlc.narg('before'))
    AND (sqlc.arg('email_contains')::TEXT = '' OR EXISTS (
        SELECT 1 FROM user_email
        WHERE user_email.user_id = end_user_with_email.id AND POSITION(sqlc.arg('email_contains') IN user_email.address) > 0
    ))
    AND (NOT sqlc.arg('multiple_emails')::BOOLEAN OR EXISTS (
        SELECT 1 FROM user_email
        WHERE user_email.project_id = end_user_with_email.project_id AND user_email.user_id = end_user_with_email.id AND NOT user_email.is_primary
    ))
ORDER BY end_user_with_email.id DESC
LIMIT sqlc.arg('row_limit');

-- name: CountEndUsers :one
SELECT COUNT(*)
FROM end_user_with_email
WHERE
    end_user_with_email.project_id = sqlc.arg('project_id')
    AND (sqlc.arg('email_contains')::TEXT = '' OR EXISTS (
        SELECT 1 FROM user_email
        WHERE user_email.user_id = end_user_with_email.id AND POSITION(sqlc.arg('email_contains') IN user_email.address) > 0
    ));
