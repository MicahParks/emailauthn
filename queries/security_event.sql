-- name: CreateSecurityEvent :one
INSERT INTO security_event (
    id, project_id, type, outcome, reason, source, actor_kind, actor_id, actor_label, agent, target_type, target_id,
    target_label, target_resource, user_id, email, session_id, flow_id, oidc_client_id, ip_address, user_agent,
    request_id, detail, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
RETURNING *;

-- name: ListSecurityEventsForFlow :many
SELECT * FROM security_event WHERE flow_id = $1 ORDER BY id;

-- name: RedactUserEvents :many
UPDATE security_event
SET
    email = CASE WHEN email = ANY (sqlc.arg('addresses')::TEXT[]) OR (user_id = sqlc.arg('user_id') AND email <> '') THEN '[redacted]' ELSE email END,
    actor_label = CASE WHEN actor_id = sqlc.arg('user_id') OR actor_label = ANY (sqlc.arg('addresses')::TEXT[]) THEN '[redacted]' ELSE actor_label END,
    target_label = CASE
        WHEN target_id = sqlc.arg('user_id') OR target_label = ANY (sqlc.arg('addresses')::TEXT[]) THEN '[redacted]'
        WHEN user_id = sqlc.arg('user_id') AND target_type IN ('user_email', 'email_message') THEN '[redacted]'
        ELSE target_label
    END,
    detail = '{}',
    ip_address = CASE WHEN actor_kind IN ('account', 'personal_token', 'bootstrap_token') THEN ip_address END,
    user_agent = CASE WHEN actor_kind IN ('account', 'personal_token', 'bootstrap_token') THEN user_agent ELSE '' END
WHERE
    project_id = sqlc.arg('project_id')
    AND (
        user_id = sqlc.arg('user_id')
        OR actor_id = sqlc.arg('user_id')
        OR target_id = sqlc.arg('user_id')
        OR email = ANY (sqlc.arg('addresses')::TEXT[])
        OR actor_label = ANY (sqlc.arg('addresses')::TEXT[])
        OR target_label = ANY (sqlc.arg('addresses')::TEXT[])
    )
RETURNING id;

-- name: RedactWebhookEvents :exec
UPDATE webhook_event
SET payload = jsonb_set(
    jsonb_set(
        (webhook_event.payload - 'user' - 'session' - 'ipAddress')
        || jsonb_build_object('email', e.email, 'userAgent', e.user_agent, 'detail', '{}'::JSONB)
        || CASE WHEN e.ip_address IS NULL THEN '{}'::JSONB ELSE jsonb_build_object('ipAddress', host(e.ip_address)) END,
        '{actor,label}', to_jsonb(e.actor_label), FALSE
    ),
    '{target,label}', to_jsonb(e.target_label), FALSE
)
FROM security_event AS e
WHERE webhook_event.security_event_id = e.id AND e.id = ANY (sqlc.arg('event_ids')::UUID[]);

-- name: ListInstanceState :many
SELECT key, value FROM instance_state FOR UPDATE;

-- name: SetInstanceState :exec
INSERT INTO instance_state (key, value, updated_at) VALUES ($1, $2, $3)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at;
