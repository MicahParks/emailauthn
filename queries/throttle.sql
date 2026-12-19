-- name: GetCredentialThrottle :one
SELECT * FROM credential_throttle WHERE project_id = $1 AND subject = $2 AND factor = $3;

-- name: RecordCredentialFailure :one
INSERT INTO credential_throttle (project_id, subject, factor, failures, locked_until, updated_at)
VALUES (
    sqlc.arg('project_id'),
    sqlc.arg('subject'),
    sqlc.arg('factor'),
    1,
    sqlc.arg('now')::TIMESTAMPTZ + INTERVAL '1 second' * NULLIF((sqlc.arg('lock_seconds')::INT[])[1], 0),
    sqlc.arg('now')::TIMESTAMPTZ
)
ON CONFLICT (project_id, subject, factor) DO UPDATE SET
    failures = credential_throttle.failures + 1,
    locked_until = EXCLUDED.updated_at + INTERVAL '1 second' * NULLIF((sqlc.arg('lock_seconds')::INT[])[credential_throttle.failures + 1], 0),
    updated_at = EXCLUDED.updated_at
WHERE
    credential_throttle.failures < sqlc.arg('hard_limit')::INT
    AND (credential_throttle.locked_until IS NULL OR credential_throttle.locked_until <= EXCLUDED.updated_at)
RETURNING *;

-- name: DeleteUnlockedCredentialThrottle :execrows
DELETE FROM credential_throttle
WHERE
    project_id = sqlc.arg('project_id') AND subject = sqlc.arg('subject') AND factor = sqlc.arg('factor')
    AND failures < sqlc.arg('hard_limit')::INT
    AND (locked_until IS NULL OR locked_until <= sqlc.arg('now')::TIMESTAMPTZ);

-- name: DeleteCredentialThrottle :exec
DELETE FROM credential_throttle WHERE project_id = $1 AND subject = $2 AND factor = $3;

-- name: DeleteUserPasswordThrottles :exec
DELETE FROM credential_throttle
WHERE
    credential_throttle.project_id = sqlc.arg('project_id')
    AND credential_throttle.factor = 'password'
    AND credential_throttle.subject IN (
        SELECT 'email:' || user_email.address FROM user_email
        WHERE user_email.user_id = sqlc.arg('user_id')
    );

-- name: DeleteStaleCredentialThrottles :execrows
DELETE FROM credential_throttle
WHERE updated_at < sqlc.arg('untouched_since') AND failures < sqlc.arg('hard_limit')::INT AND (locked_until IS NULL OR locked_until <= sqlc.arg('now'));

-- name: GetRateWindowCount :one
SELECT COALESCE((SELECT count FROM rate_window WHERE project_id = $1 AND key = $2 AND window_start = $3), 0)::INT AS count;

-- name: GetRateWindowCountForShare :one
SELECT count FROM rate_window WHERE project_id = $1 AND key = $2 AND window_start = $3 FOR SHARE;

-- name: ReserveRateWindow :execrows
INSERT INTO rate_window (project_id, key, window_start, count)
VALUES (sqlc.arg('project_id'), sqlc.arg('key'), sqlc.arg('window_start'), 1)
ON CONFLICT (project_id, key, window_start) DO UPDATE SET count = rate_window.count + 1
WHERE rate_window.count < sqlc.arg('max_count')::INT;

-- name: RefundRateWindow :exec
UPDATE rate_window SET count = count - 1
WHERE project_id = $1 AND key = $2 AND window_start = $3 AND count > 0;

-- name: DeleteRateWindowsBefore :execrows
DELETE FROM rate_window WHERE window_start < $1;
