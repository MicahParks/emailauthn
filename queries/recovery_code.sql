-- name: DeleteRecoveryCodes :execrows
DELETE FROM recovery_code WHERE project_id = $1 AND user_id = $2;

-- name: CreateRecoveryCodes :exec
INSERT INTO recovery_code (project_id, user_id, code_hash, created_at)
SELECT sqlc.arg('project_id'), sqlc.arg('user_id'), hash, sqlc.arg('created_at')
FROM unnest(sqlc.arg('code_hashes')::BYTEA[]) AS hash;

-- name: UseRecoveryCode :execrows
UPDATE recovery_code
SET used_at = sqlc.arg('now')::TIMESTAMPTZ
WHERE project_id = sqlc.arg('project_id') AND user_id = sqlc.arg('user_id') AND code_hash = sqlc.arg('code_hash') AND used_at IS NULL;
