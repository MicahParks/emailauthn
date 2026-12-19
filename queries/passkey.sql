-- name: CreatePasskey :one
INSERT INTO passkey (
    id, project_id, user_id, rp_id, credential_id, public_key, algorithm, sign_count, aaguid, transports,
    backup_eligible, backed_up, display_name, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: ListUserPasskeys :many
SELECT * FROM passkey WHERE project_id = $1 AND user_id = $2 ORDER BY id;

-- name: GetPasskeyByCredentialID :one
SELECT * FROM passkey WHERE project_id = $1 AND credential_id = $2;

-- name: GetPasskeyByCredentialIDForUpdate :one
SELECT * FROM passkey WHERE project_id = $1 AND credential_id = $2 FOR UPDATE;

-- name: RecordPasskeyUse :one
UPDATE passkey
SET sign_count = GREATEST(sign_count, sqlc.arg('sign_count')), backed_up = sqlc.arg('backed_up'), last_used_at = sqlc.arg('used_at')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: RenamePasskey :one
UPDATE passkey SET display_name = $4 WHERE project_id = $1 AND user_id = $2 AND id = $3 RETURNING *;

-- name: DeletePasskey :one
DELETE FROM passkey WHERE project_id = $1 AND user_id = $2 AND id = $3 RETURNING *;

-- name: CreatePasskeyRegistration :one
INSERT INTO passkey_registration (id, project_id, user_id, challenge, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: TakePasskeyRegistration :one
DELETE FROM passkey_registration WHERE project_id = $1 AND user_id = $2 AND id = $3 RETURNING *;

-- name: DeleteUserPasskeyRegistrations :exec
DELETE FROM passkey_registration WHERE project_id = $1 AND user_id = $2;

-- name: DeleteExpiredPasskeyRegistrations :execrows
DELETE FROM passkey_registration WHERE expires_at < $1;

-- name: GetUserSignInMethods :one
SELECT
    (SELECT COUNT(*) FROM passkey p WHERE p.user_id = sqlc.arg('user_id'))::INT AS passkeys,
    EXISTS (SELECT 1 FROM totp_factor t WHERE t.user_id = sqlc.arg('user_id') AND t.confirmed_at IS NOT NULL) AS totp;

-- name: DismissPasskeyPrompt :exec
UPDATE end_user SET enroll_prompt_dismissed_at = $3 WHERE project_id = $1 AND id = $2;

-- name: ListPasskeyProjectsForRPID :many
SELECT sqlc.embed(p), sqlc.embed(sp)
FROM project p
JOIN sign_in_policy sp ON sp.project_id = p.id
WHERE sp.passkey_enabled AND sp.passkey_rp_id = $1
ORDER BY p.created_at, p.id;
