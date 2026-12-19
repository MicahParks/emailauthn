-- name: ListSubscribedWebhookEndpoints :many
SELECT id, (project_id IS NULL)::BOOLEAN AS instance
FROM webhook_endpoint
WHERE
    (project_id = sqlc.narg('project_id') OR project_id IS NULL)
    AND NOT disabled
    AND (CARDINALITY(event_types) = 0 OR sqlc.arg('event_type')::TEXT = ANY (event_types));

-- name: CreateWebhookEvent :one
INSERT INTO webhook_event (id, project_id, security_event_id, type, payload) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: CreateWebhookDelivery :one
INSERT INTO webhook_delivery (webhook_endpoint_id, webhook_event_id, next_attempt_at) VALUES ($1, $2, NOW()) RETURNING *;

-- name: ListDueWebhookLanes :many
SELECT e.project_id
FROM
    webhook_endpoint e
    CROSS JOIN LATERAL (
        SELECT d.next_attempt_at
        FROM webhook_delivery d
        WHERE d.webhook_endpoint_id = e.id AND d.state IN ('pending', 'retrying') AND d.next_attempt_at <= NOW()
        ORDER BY d.next_attempt_at
        LIMIT 1
    ) due
GROUP BY e.project_id
ORDER BY MIN(due.next_attempt_at)
LIMIT sqlc.arg('row_limit');

-- name: ClaimDueWebhookDeliveries :many
WITH claimed AS (
    UPDATE webhook_delivery
    SET next_attempt_at = NOW() + MAKE_INTERVAL(secs => sqlc.arg('lease_seconds')::DOUBLE PRECISION)
    WHERE id IN (
        SELECT d.id
        FROM
            webhook_delivery d
            JOIN webhook_endpoint e ON e.id = d.webhook_endpoint_id
        WHERE
            (e.project_id = sqlc.narg('project_id') OR (sqlc.narg('project_id')::UUID IS NULL AND e.project_id IS NULL))
            AND d.state IN ('pending', 'retrying')
            AND d.next_attempt_at <= NOW()
        ORDER BY d.next_attempt_at, d.id
        LIMIT sqlc.arg('row_limit')
        FOR UPDATE OF d SKIP LOCKED
    )
    RETURNING *
)
SELECT * FROM claimed ORDER BY id;

-- name: GetWebhookDeliveryTarget :one
SELECT
    webhook_endpoint.uri,
    webhook_endpoint.secret_encrypted,
    webhook_endpoint.disabled,
    webhook_event.security_event_id AS event_id,
    webhook_event.type,
    webhook_event.payload
FROM
    webhook_delivery
    JOIN webhook_endpoint ON webhook_endpoint.id = webhook_delivery.webhook_endpoint_id
    JOIN webhook_event ON webhook_event.id = webhook_delivery.webhook_event_id
WHERE
    webhook_delivery.id = $1;

-- name: FinishWebhookDelivery :execrows
UPDATE webhook_delivery
SET
    state = sqlc.arg('state'),
    attempt_count = attempt_count + 1,
    response_code = sqlc.arg('response_code'),
    response_excerpt = sqlc.arg('response_excerpt'),
    last_attempt_at = NOW(),
    next_attempt_at = sqlc.narg('next_attempt_at')
WHERE id = sqlc.arg('id') AND next_attempt_at = sqlc.arg('claimed_until');

-- name: CreateWebhookEndpoint :one
INSERT INTO webhook_endpoint (project_id, uri, event_types, disabled, secret_encrypted)
VALUES (sqlc.arg('project_id')::UUID, $1, $2, $3, $4)
RETURNING *;

-- name: GetWebhookEndpoint :one
SELECT * FROM webhook_endpoint WHERE project_id = sqlc.arg('project_id')::UUID AND id = sqlc.arg('id');

-- name: GetWebhookEndpointForUpdate :one
SELECT * FROM webhook_endpoint WHERE project_id = sqlc.arg('project_id')::UUID AND id = sqlc.arg('id') FOR UPDATE;

-- name: ListWebhookEndpoints :many
SELECT * FROM webhook_endpoint WHERE project_id = sqlc.arg('project_id')::UUID ORDER BY id;

-- name: UpdateWebhookEndpoint :one
UPDATE webhook_endpoint
SET
    uri = COALESCE(sqlc.narg('uri'), uri),
    event_types = COALESCE(sqlc.narg('event_types'), event_types),
    disabled = COALESCE(sqlc.narg('disabled'), disabled),
    secret_encrypted = COALESCE(sqlc.narg('secret_encrypted'), secret_encrypted),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')::UUID AND id = sqlc.arg('id')
RETURNING *;

-- name: DeleteWebhookEndpoint :execrows
DELETE FROM webhook_endpoint WHERE project_id = sqlc.arg('project_id')::UUID AND id = sqlc.arg('id');

-- name: ListWebhookDeliveries :many
SELECT
    sqlc.embed(webhook_delivery),
    webhook_event.type,
    webhook_event.payload
FROM
    webhook_delivery
    JOIN webhook_event ON webhook_event.id = webhook_delivery.webhook_event_id
WHERE
    webhook_delivery.webhook_endpoint_id = sqlc.arg('webhook_endpoint_id')
    AND (sqlc.narg('before')::UUID IS NULL OR webhook_delivery.id < sqlc.narg('before'))
ORDER BY webhook_delivery.id DESC
LIMIT sqlc.arg('row_limit');

-- name: GetWebhookDelivery :one
SELECT
    sqlc.embed(webhook_delivery),
    webhook_event.type,
    webhook_event.payload
FROM
    webhook_delivery
    JOIN webhook_event ON webhook_event.id = webhook_delivery.webhook_event_id
WHERE
    webhook_delivery.webhook_endpoint_id = $1 AND webhook_delivery.id = $2;

-- name: RetryWebhookDelivery :exec
UPDATE webhook_delivery SET state = 'retrying', next_attempt_at = NOW() WHERE id = $1;

-- name: DeleteWebhookEventsBefore :execrows
DELETE FROM webhook_event WHERE created_at < $1;
