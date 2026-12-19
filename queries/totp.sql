-- name: GetUserSecondFactors :one
SELECT
    EXISTS (
        SELECT 1 FROM totp_factor t
        WHERE t.project_id = sqlc.arg('project_id') AND t.user_id = sqlc.arg('user_id') AND t.confirmed_at IS NOT NULL
    ) AS totp,
    (
        SELECT COUNT(*) FROM recovery_code r
        WHERE r.project_id = sqlc.arg('project_id') AND r.user_id = sqlc.arg('user_id') AND r.used_at IS NULL
    ) AS recovery_codes,
    (
        SELECT COUNT(*) FROM recovery_code r
        WHERE r.project_id = sqlc.arg('project_id') AND r.user_id = sqlc.arg('user_id')
    ) AS recovery_codes_issued,
    (
        SELECT COUNT(*) FROM passkey p
        WHERE p.project_id = sqlc.arg('project_id') AND p.user_id = sqlc.arg('user_id')
    ) AS passkeys;

-- name: DeletePendingTotpFactor :exec
DELETE FROM totp_factor WHERE project_id = $1 AND user_id = $2 AND confirmed_at IS NULL;

-- name: CreatePendingTotpFactor :one
INSERT INTO totp_factor (project_id, user_id, secret_sealed, created_at, expires_at)
VALUES ($1, $2, $3, $4, sqlc.arg('expires_at')::TIMESTAMPTZ)
RETURNING *;

-- name: GetPendingTotpFactorForUpdate :one
SELECT * FROM totp_factor WHERE project_id = $1 AND user_id = $2 AND confirmed_at IS NULL FOR UPDATE;

-- name: GetConfirmedTotpFactor :one
SELECT * FROM totp_factor WHERE project_id = $1 AND user_id = $2 AND confirmed_at IS NOT NULL;

-- name: DeleteConfirmedTotpFactor :execrows
DELETE FROM totp_factor WHERE project_id = $1 AND user_id = $2 AND confirmed_at IS NOT NULL;

-- name: ConfirmTotpFactor :one
UPDATE totp_factor
SET confirmed_at = sqlc.arg('now')::TIMESTAMPTZ, expires_at = NULL, last_used_step = sqlc.arg('step'), last_used_at = sqlc.arg('now')::TIMESTAMPTZ
WHERE id = sqlc.arg('id') AND confirmed_at IS NULL
RETURNING *;

-- name: UseTotpStep :execrows
UPDATE totp_factor
SET last_used_step = sqlc.arg('step'), last_used_at = sqlc.arg('now')::TIMESTAMPTZ
WHERE id = sqlc.arg('id') AND confirmed_at IS NOT NULL AND last_used_step < sqlc.arg('step');

-- name: DeleteExpiredPendingTotpFactors :execrows
DELETE FROM totp_factor WHERE confirmed_at IS NULL AND expires_at < sqlc.arg('now')::TIMESTAMPTZ;
