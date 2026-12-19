-- name: CreateChallenge :one
INSERT INTO challenge (
    id, project_id, flow_id, email, purpose, preset, delivery, code_hash, link_token_hash, redirect_uri, locale,
    max_attempts, inert, created_at, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetCurrentChallenge :one
SELECT * FROM challenge WHERE flow_id = $1 AND superseded_at IS NULL ORDER BY id DESC LIMIT 1;

-- name: GetChallengeByLinkHash :one
SELECT * FROM challenge WHERE link_token_hash = $1;

-- name: GetChallengeProjectByLinkHash :one
SELECT project_id FROM challenge WHERE link_token_hash = $1;

-- name: SupersedeChallenges :exec
UPDATE challenge SET superseded_at = $2 WHERE flow_id = $1 AND superseded_at IS NULL;

-- name: RecordChallengeAttempt :one
UPDATE challenge
SET
    attempts = attempts + 1,
    failed_at = CASE WHEN attempts + 1 >= max_attempts THEN sqlc.arg('now') ELSE failed_at END
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: MarkChallengeVerified :one
UPDATE challenge SET verified_at = $2, verified_by = $3 WHERE id = $1 RETURNING *;

-- name: DeleteExpiredChallenges :execrows
DELETE FROM challenge WHERE expires_at < $1;
