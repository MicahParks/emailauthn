-- name: ListSecurityEvents :many
SELECT *
FROM security_event
WHERE
    (
        (sqlc.arg('instance')::BOOLEAN AND project_id IS NULL)
        OR (sqlc.arg('every_project')::BOOLEAN AND project_id IS NOT NULL)
        OR project_id = ANY (sqlc.arg('project_ids')::UUID[])
    )
    AND (sqlc.narg('before')::UUID IS NULL OR id < sqlc.narg('before'))
    AND (COALESCE(CARDINALITY(sqlc.arg('types')::TEXT[]), 0) = 0 OR type = ANY (sqlc.arg('types')))
    AND (sqlc.arg('outcome')::TEXT = '' OR outcome = sqlc.arg('outcome'))
    AND (sqlc.arg('actor_kind')::TEXT = '' OR actor_kind = sqlc.arg('actor_kind'))
    AND (sqlc.narg('actor_id')::UUID IS NULL OR actor_id = sqlc.narg('actor_id'))
    AND (sqlc.narg('user_id')::UUID IS NULL OR user_id = sqlc.narg('user_id'))
    AND (sqlc.arg('email')::TEXT = '' OR email = sqlc.arg('email'))
    AND (sqlc.narg('ip_address')::INET IS NULL OR ip_address = sqlc.narg('ip_address'))
    AND (sqlc.arg('request_id')::TEXT = '' OR request_id = sqlc.arg('request_id'))
    AND (sqlc.narg('start_time')::TIMESTAMPTZ IS NULL OR created_at >= sqlc.narg('start_time'))
    AND (sqlc.narg('end_time')::TIMESTAMPTZ IS NULL OR created_at < sqlc.narg('end_time'))
    AND (COALESCE(CARDINALITY(sqlc.arg('sources')::TEXT[]), 0) = 0 OR source = ANY (sqlc.arg('sources')))
    AND (sqlc.arg('email_contains')::TEXT = '' OR POSITION(sqlc.arg('email_contains') IN email) > 0)
    AND (sqlc.arg('actor_label_contains')::TEXT = '' OR POSITION(sqlc.arg('actor_label_contains') IN actor_label) > 0)
    AND (sqlc.arg('type_prefix')::TEXT = '' OR starts_with(type, sqlc.arg('type_prefix')))
    AND (COALESCE(CARDINALITY(sqlc.arg('actor_kinds')::TEXT[]), 0) = 0 OR actor_kind = ANY (sqlc.arg('actor_kinds')))
ORDER BY id DESC
LIMIT sqlc.arg('row_limit');

-- name: GetSecurityEvent :one
SELECT * FROM security_event WHERE id = $1;

-- name: ListSecurityEventsByID :many
SELECT * FROM security_event WHERE id = ANY (sqlc.arg('ids')::UUID[]) ORDER BY id;

-- name: DeleteSecurityEventsBefore :execrows
DELETE FROM security_event
WHERE id IN (
    SELECT old.id FROM security_event AS old WHERE old.created_at < sqlc.arg('before') ORDER BY old.created_at LIMIT sqlc.arg('row_limit')
);

-- name: UpsertInstanceWebhookEndpoint :exec
INSERT INTO webhook_endpoint (project_id, uri, event_types, disabled, secret_encrypted)
VALUES (NULL, sqlc.arg('uri'), '{}', FALSE, sqlc.arg('secret_encrypted'))
ON CONFLICT ((project_id IS NULL)) WHERE project_id IS NULL
DO UPDATE SET
    uri = EXCLUDED.uri,
    event_types = '{}',
    disabled = FALSE,
    secret_encrypted = EXCLUDED.secret_encrypted,
    updated_at = NOW();

-- name: DeleteInstanceWebhookEndpoint :execrows
DELETE FROM webhook_endpoint WHERE project_id IS NULL;

-- name: AnalyticsPoints :many
SELECT
    date_trunc(sqlc.arg('bucket')::TEXT, created_at, 'UTC')::TIMESTAMPTZ AS bucket,
    COUNT(*) FILTER (WHERE type = 'challenge.created') AS challenges_created,
    COUNT(*) FILTER (WHERE type = 'challenge.verified' AND detail ->> 'by' = 'code') AS verified_by_code,
    COUNT(*) FILTER (WHERE type = 'challenge.verified' AND detail ->> 'by' = 'link') AS verified_by_link,
    COUNT(*) FILTER (WHERE type = 'challenge.failed') AS challenges_failed,
    COUNT(*) FILTER (WHERE type = 'sign_in.blocked') AS challenges_blocked,
    COUNT(*) FILTER (WHERE type = 'user.created') AS users_created,
    COUNT(*) FILTER (WHERE type = 'session.created') AS sessions_created,
    COUNT(*) FILTER (WHERE type = 'email.sent') AS emails_sent,
    COUNT(*) FILTER (WHERE type = 'email.bounced') AS emails_bounced
FROM security_event
WHERE project_id = sqlc.arg('project_id') AND created_at >= sqlc.arg('start_time') AND created_at < sqlc.arg('end_time')
GROUP BY bucket
ORDER BY bucket;

-- name: AnalyticsSummary :one
SELECT
    COUNT(DISTINCT user_id) FILTER (WHERE type = 'sign_in.succeeded') AS active_users,
    COALESCE(
        PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY (detail ->> 'time_to_verify_ms')::DOUBLE PRECISION)
            FILTER (WHERE type = 'challenge.verified' AND jsonb_typeof(detail -> 'time_to_verify_ms') = 'number'),
        0
    )::DOUBLE PRECISION AS median_time_to_verify_ms
FROM security_event
WHERE project_id = sqlc.arg('project_id') AND created_at >= sqlc.arg('start_time') AND created_at < sqlc.arg('end_time');
