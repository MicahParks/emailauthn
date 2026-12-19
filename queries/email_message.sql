-- name: CreateEmailMessage :one
INSERT INTO email_message (
    id, project_id, challenge_id, end_user_id, to_address, subject, purpose, preset, locale, status, provider_kind,
    provider_message_id, status_detail, html, text_body, code, link
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING *;

-- name: GetEmailMessage :one
SELECT * FROM email_message WHERE project_id = $1 AND id = $2;

-- name: GetEmailMessageForUpdate :one
SELECT * FROM email_message WHERE project_id = $1 AND id = $2 FOR UPDATE;

-- name: GetEmailMessageByProviderIDForUpdate :one
SELECT * FROM email_message WHERE project_id = $1 AND provider_message_id = $2 ORDER BY id DESC LIMIT 1 FOR UPDATE;

-- name: SettleEmailMessage :exec
UPDATE email_message
SET
    provider_message_id = sqlc.arg('provider_message_id'),
    status = CASE WHEN status = 'pending' THEN sqlc.arg('status') ELSE status END,
    status_detail = CASE WHEN status = 'pending' THEN sqlc.arg('status_detail') ELSE status_detail END,
    updated_at = NOW()
WHERE id = sqlc.arg('id');

-- name: UpdateEmailMessageStatus :one
UPDATE email_message SET status = $2, status_detail = $3, updated_at = NOW() WHERE id = $1 RETURNING *;

-- name: CreateSuppression :one
INSERT INTO suppression (project_id, email, reason)
VALUES ($1, $2, $3)
ON CONFLICT (project_id, email) DO NOTHING
RETURNING *;

-- name: ListEmailMessages :many
SELECT
    id, project_id, challenge_id, end_user_id, to_address, subject, purpose, preset, locale, status, provider_kind,
    provider_message_id, status_detail, created_at, updated_at
FROM email_message
WHERE
    project_id = sqlc.arg('project_id')
    AND (sqlc.narg('before')::UUID IS NULL OR id < sqlc.narg('before'))
    AND (sqlc.arg('to_contains')::TEXT = '' OR POSITION(sqlc.arg('to_contains') IN to_address) > 0)
    AND (CARDINALITY(sqlc.arg('statuses')::TEXT[]) = 0 OR status = ANY (sqlc.arg('statuses')))
ORDER BY id DESC
LIMIT sqlc.arg('row_limit');

-- name: DeleteEmailMessagesBefore :execrows
DELETE FROM email_message
USING project
WHERE
    project.id = email_message.project_id
    AND project.system = sqlc.arg('system')::BOOLEAN
    AND email_message.created_at < sqlc.arg('before');
