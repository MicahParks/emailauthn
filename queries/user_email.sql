-- name: CreateUserEmail :one
INSERT INTO user_email (project_id, user_id, address, verified_at, is_primary, source)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetUserEmail :one
SELECT * FROM user_email WHERE project_id = $1 AND user_id = $2 AND id = $3;

-- name: GetUserEmailByAddress :one
SELECT * FROM user_email WHERE project_id = $1 AND address = $2;

-- name: ListUserEmails :many
SELECT * FROM user_email WHERE user_id = $1 ORDER BY is_primary DESC, id;

-- name: ListUserEmailsForUsers :many
SELECT * FROM user_email
WHERE project_id = $1 AND user_id = ANY (sqlc.arg('user_ids')::UUID[])
ORDER BY user_id, is_primary DESC, id;

-- name: CountUserEmails :one
SELECT COUNT(*) FROM user_email WHERE user_id = $1;

-- name: CountUsersWithSeveralEmails :one
SELECT COUNT(DISTINCT user_id) FROM user_email WHERE project_id = $1 AND NOT is_primary;

-- name: VerifyUserEmail :one
UPDATE user_email SET verified_at = COALESCE(verified_at, sqlc.arg('now')) WHERE id = sqlc.arg('id') RETURNING *;

-- name: DeletePrimaryUserEmail :one
DELETE FROM user_email WHERE user_id = $1 AND is_primary RETURNING *;

-- name: ClearPrimaryUserEmail :exec
UPDATE user_email SET is_primary = FALSE WHERE user_id = $1 AND is_primary;

-- name: SetPrimaryUserEmail :one
UPDATE user_email SET is_primary = TRUE WHERE id = $1 RETURNING *;

-- name: DeleteUserEmail :execrows
DELETE FROM user_email WHERE id = $1;
