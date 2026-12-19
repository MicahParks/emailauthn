-- name: CreateFlow :one
INSERT INTO flow (
    id, project_id, intent, surface, step, browser_hash, api_key_id, email, user_id, session_id, inert,
    required_aal, skip_session, redirect_uri, locale, captcha_passed_at, request_id, ip_address,
    user_agent, created_at, expires_at, offer_enrollment
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
RETURNING *;

-- name: GetFlow :one
SELECT * FROM flow WHERE project_id = $1 AND id = $2;

-- name: GetFlowForUpdate :one
SELECT * FROM flow WHERE project_id = $1 AND id = $2 FOR UPDATE;

-- name: GetFlowByRequestID :one
SELECT * FROM flow WHERE project_id = $1 AND request_id = $2;

-- name: UpdateFlow :one
UPDATE flow
SET
    intent = sqlc.arg('intent'),
    state = sqlc.arg('state'),
    step = sqlc.arg('step'),
    email = sqlc.arg('email'),
    user_id = sqlc.narg('user_id'),
    session_id = sqlc.narg('session_id'),
    inert = sqlc.arg('inert'),
    user_created = sqlc.arg('user_created'),
    required_aal = sqlc.arg('required_aal'),
    amr = sqlc.arg('amr'),
    aal = sqlc.arg('aal'),
    first_factor = sqlc.narg('first_factor'),
    second_factor = sqlc.narg('second_factor'),
    password_change_reason = sqlc.narg('password_change_reason'),
    captcha_passed_at = sqlc.narg('captcha_passed_at'),
    failed_attempts = sqlc.arg('failed_attempts'),
    completed_at = sqlc.narg('completed_at'),
    collected_at = sqlc.narg('collected_at'),
    passkey_challenge = sqlc.narg('passkey_challenge'),
    passkey_ceremony = sqlc.narg('passkey_ceremony')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: MarkFlowApprovedElsewhere :exec
UPDATE flow SET approved_elsewhere = TRUE WHERE id = $1;

-- name: MarkFlowCaptchaPassed :exec
UPDATE flow SET captcha_passed_at = sqlc.arg('now')
WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id') AND captcha_passed_at IS NULL;

-- name: CancelChangeEmailFlows :exec
UPDATE flow SET state = 'cancelled' WHERE user_id = $1 AND intent = 'change_email' AND state = 'active';

-- name: CancelUserFlows :exec
UPDATE flow
SET state = 'cancelled'
WHERE
    flow.user_id = sqlc.arg('user_id')
    AND flow.expires_at > sqlc.arg('now')
    AND (
        (flow.state = 'active' AND (flow.aal > 0 OR flow.intent NOT IN ('sign_in', 'reset_password')))
        OR (
            flow.state = 'completed'
            AND (
                flow.collected_at IS NULL
                OR EXISTS (SELECT 1 FROM oidc_login WHERE oidc_login.flow_id = flow.id AND oidc_login.completed_at IS NULL)
            )
        )
    )
    AND (sqlc.narg('keep_session')::UUID IS NULL OR flow.session_id IS DISTINCT FROM sqlc.narg('keep_session'))
    AND (sqlc.narg('keep_flow')::UUID IS NULL OR flow.id <> sqlc.narg('keep_flow'));

-- name: CountOpenVerifyEmailFlows :one
SELECT COUNT(*)
FROM flow
WHERE user_id = $1 AND intent = 'verify_email' AND state = 'active' AND expires_at > $2;

-- name: DeleteExpiredFlows :execrows
DELETE FROM flow WHERE expires_at < $1;
