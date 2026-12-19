-- name: CreateSigningKey :one
INSERT INTO signing_key (id, project_id, algorithm, public_jwk, private_key_encrypted, state, activate_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListPublishedSigningKeys :many
SELECT * FROM signing_key WHERE project_id = $1 AND state IN ('pending', 'active', 'retiring') ORDER BY id DESC;

-- name: ListSigningKeys :many
SELECT * FROM signing_key WHERE project_id = $1 ORDER BY id DESC;

-- name: LockCurrentSigningKeys :many
SELECT * FROM signing_key WHERE project_id = $1 AND state IN ('pending', 'active') FOR UPDATE;

-- name: SetSigningKeyState :exec
UPDATE signing_key SET state = $3 WHERE id = $1 AND project_id = $2;

-- name: ScheduleActiveSigningKeyRetirement :exec
UPDATE signing_key SET retire_at = $2 WHERE project_id = $1 AND state = 'active';

-- name: DiscardPendingSigningKey :exec
UPDATE signing_key SET state = 'retired', retire_at = $2 WHERE project_id = $1 AND state = 'pending';

-- name: ListProjectsWithDueSigningKeys :many
SELECT project_id FROM signing_key WHERE state = 'pending' AND activate_at <= $1;

-- name: RetireDueSigningKeys :execrows
UPDATE signing_key SET state = 'retired' WHERE state = 'retiring' AND retire_at < $1;
