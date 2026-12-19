-- name: CreateSocialProvider :one
INSERT INTO social_provider (project_id, slug, kind, display_name, enabled, allow_sign_up, client_id, secret_sealed, settings, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
RETURNING *;

-- name: GetSocialProvider :one
SELECT * FROM social_provider WHERE project_id = $1 AND slug = $2;

-- name: GetSocialProviderForUpdate :one
SELECT * FROM social_provider WHERE id = $1 FOR UPDATE;

-- name: GetSocialProviderByID :one
SELECT * FROM social_provider WHERE project_id = $1 AND id = $2;

-- name: ListSocialProviders :many
SELECT * FROM social_provider WHERE project_id = $1 ORDER BY created_at, slug;

-- name: ListEnabledSocialProviders :many
SELECT * FROM social_provider WHERE project_id = $1 AND enabled ORDER BY created_at, slug;

-- name: UpdateSocialProvider :one
UPDATE social_provider
SET
    display_name = sqlc.arg('display_name'),
    enabled = sqlc.arg('enabled'),
    allow_sign_up = sqlc.arg('allow_sign_up'),
    client_id = sqlc.arg('client_id'),
    secret_sealed = sqlc.narg('secret_sealed'),
    settings = sqlc.arg('settings'),
    updated_at = GREATEST(sqlc.arg('updated_at')::TIMESTAMPTZ, updated_at + INTERVAL '1 microsecond')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: RefreshSocialProviderSettings :execrows
UPDATE social_provider
SET settings = sqlc.arg('settings'), updated_at = updated_at + INTERVAL '1 microsecond'
WHERE id = sqlc.arg('id') AND updated_at = sqlc.arg('read_updated_at');

-- name: DeleteSocialProvider :execrows
DELETE FROM social_provider WHERE id = $1;

-- name: CountOtherEnabledSocialProviders :one
SELECT COUNT(*) FROM social_provider WHERE project_id = $1 AND enabled AND id <> $2;

-- name: StartFlowUpstream :exec
UPDATE flow
SET
    social_provider_id = sqlc.arg('social_provider_id'),
    upstream_state_hash = sqlc.arg('upstream_state_hash'),
    upstream_secret_sealed = sqlc.arg('upstream_secret_sealed'),
    upstream_return_uri = sqlc.arg('upstream_return_uri'),
    upstream_result_hash = NULL,
    upstream_identity = NULL
WHERE id = sqlc.arg('id');

-- name: ClaimFlowByUpstreamState :one
UPDATE flow SET upstream_state_hash = NULL WHERE upstream_state_hash = $1 RETURNING *;

-- name: StoreFlowUpstreamResult :execrows
UPDATE flow
SET upstream_identity = sqlc.arg('upstream_identity'), upstream_result_hash = sqlc.arg('upstream_result_hash'), upstream_secret_sealed = NULL
WHERE id = sqlc.arg('id') AND upstream_secret_sealed = sqlc.arg('previous') AND state = 'active';

-- name: SpendFlowUpstreamResult :exec
UPDATE flow SET upstream_result_hash = NULL WHERE id = $1;

-- name: ClearFlowUpstream :exec
UPDATE flow
SET upstream_state_hash = NULL, upstream_secret_sealed = NULL, upstream_result_hash = NULL, upstream_identity = NULL
WHERE id = $1;

-- name: CreateSocialProviderTest :one
INSERT INTO flow (
    id, project_id, intent, surface, step, browser_hash, social_provider_id, upstream_state_hash, upstream_secret_sealed,
    upstream_return_uri, created_at, expires_at
)
VALUES ($1, $2, 'link_identity', 'dashboard', 'first_factor', $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetSocialProviderTest :one
SELECT * FROM flow
WHERE project_id = $1 AND id = $2 AND social_provider_id = $3 AND intent = 'link_identity' AND user_id IS NULL;

-- name: StoreSocialProviderTestResult :execrows
UPDATE flow
SET upstream_identity = sqlc.arg('upstream_identity'), upstream_secret_sealed = NULL, state = 'completed', step = 'done', completed_at = sqlc.arg('completed_at'), expires_at = sqlc.arg('expires_at')
WHERE id = sqlc.arg('id') AND upstream_secret_sealed = sqlc.arg('previous');
