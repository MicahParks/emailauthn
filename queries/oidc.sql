-- name: CreateOidcClient :one
INSERT INTO oidc_client (project_id, display_name, kind, redirect_uris, post_logout_redirect_uris, always_reauthenticate, introspection_allowed)
VALUES (@project_id, @display_name, @kind, @redirect_uris, COALESCE(@post_logout_redirect_uris::TEXT[], '{}'), @always_reauthenticate, @introspection_allowed)
RETURNING *;

-- name: GetOidcClient :one
SELECT * FROM oidc_client WHERE project_id = $1 AND id = $2;

-- name: GetOidcClientForUpdate :one
SELECT * FROM oidc_client WHERE project_id = $1 AND id = $2 FOR UPDATE;

-- name: ListOidcClients :many
SELECT * FROM oidc_client WHERE project_id = $1 ORDER BY id;

-- name: UpdateOidcClient :one
UPDATE oidc_client
SET
    display_name = COALESCE(sqlc.narg('display_name'), display_name),
    redirect_uris = COALESCE(sqlc.narg('redirect_uris'), redirect_uris),
    post_logout_redirect_uris = COALESCE(sqlc.narg('post_logout_redirect_uris'), post_logout_redirect_uris),
    always_reauthenticate = COALESCE(sqlc.narg('always_reauthenticate'), always_reauthenticate),
    introspection_allowed = COALESCE(sqlc.narg('introspection_allowed'), introspection_allowed),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id')
RETURNING *;

-- name: DeleteOidcClient :execrows
DELETE FROM oidc_client WHERE project_id = $1 AND id = $2;

-- name: CreateOidcClientSecret :one
INSERT INTO oidc_client_secret (oidc_client_id, secret_hash, hint) VALUES ($1, $2, $3) RETURNING *;

-- name: ListOidcClientSecrets :many
SELECT * FROM oidc_client_secret WHERE oidc_client_id = ANY (sqlc.arg('oidc_client_ids')::UUID[]) ORDER BY id;

-- name: DeleteOidcClientSecret :execrows
DELETE FROM oidc_client_secret WHERE oidc_client_id = $1 AND id = $2;

-- name: DeleteOidcClientSecrets :exec
DELETE FROM oidc_client_secret WHERE oidc_client_id = $1;

-- name: GetOidcClientSecretByHash :one
SELECT * FROM oidc_client_secret WHERE oidc_client_id = $1 AND secret_hash = $2;

-- name: TouchOidcClientSecret :exec
UPDATE oidc_client_secret SET last_used_at = sqlc.arg('used_at') WHERE id = sqlc.arg('id');

-- name: ListOidcClientAllowedGroups :many
SELECT * FROM oidc_client_allowed_group WHERE oidc_client_id = ANY (sqlc.arg('oidc_client_ids')::UUID[]) ORDER BY group_id;

-- name: DeleteOidcClientAllowedGroups :exec
DELETE FROM oidc_client_allowed_group WHERE oidc_client_id = $1;

-- name: AddOidcClientAllowedGroups :execrows
INSERT INTO oidc_client_allowed_group (oidc_client_id, group_id)
SELECT sqlc.arg('oidc_client_id'), user_group.id
FROM user_group
WHERE user_group.project_id = sqlc.arg('project_id') AND user_group.id = ANY (sqlc.arg('group_ids')::UUID[]);

-- name: OidcClientAdmitsUser :one
SELECT COALESCE(
    NOT EXISTS (SELECT 1 FROM oidc_client_allowed_group a WHERE a.oidc_client_id = sqlc.arg('oidc_client_id'))
    OR EXISTS (
        SELECT 1
        FROM oidc_client_allowed_group a
        JOIN group_member m ON m.group_id = a.group_id
        WHERE a.oidc_client_id = sqlc.arg('oidc_client_id') AND m.user_id = sqlc.arg('user_id')
    ),
    FALSE
)::BOOLEAN AS admitted;

-- name: GetOidcClientLogo :one
SELECT oidc_client_logo.*
FROM oidc_client_logo
JOIN oidc_client ON oidc_client.id = oidc_client_logo.oidc_client_id
WHERE oidc_client.project_id = $1 AND oidc_client_logo.oidc_client_id = $2;

-- name: ListOidcClientLogoVersions :many
SELECT oidc_client_id, version, sha256 FROM oidc_client_logo WHERE oidc_client_id = ANY (sqlc.arg('oidc_client_ids')::UUID[]);

-- name: UpsertOidcClientLogo :exec
INSERT INTO oidc_client_logo (oidc_client_id, content, content_type, width, height, version)
VALUES ($1, $2, $3, $4, $5, uuidv7())
ON CONFLICT (oidc_client_id) DO UPDATE
SET content = EXCLUDED.content, content_type = EXCLUDED.content_type, width = EXCLUDED.width, height = EXCLUDED.height, version = EXCLUDED.version;

-- name: DeleteOidcClientLogo :execrows
DELETE FROM oidc_client_logo WHERE oidc_client_id = $1;

-- name: CreateOidcLogin :one
INSERT INTO oidc_login (
    id, project_id, oidc_client_id, redirect_uri, scope, state, nonce, code_challenge, response_mode, prompt, max_age,
    acr_values, login_hint, ui_locales, browser_hash, flow_id, browser_session_id, end_user_id, code_hash, code_expires_at,
    completed_at, created_at, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)
RETURNING *;

-- name: GetOidcLogin :one
SELECT sqlc.embed(oidc_login), sqlc.embed(oidc_client)
FROM oidc_login
JOIN oidc_client ON oidc_client.id = oidc_login.oidc_client_id
WHERE oidc_login.id = $1;

-- name: GetOidcLoginByFlow :one
SELECT * FROM oidc_login WHERE flow_id = $1;

-- name: CompleteOidcLogin :execrows
UPDATE oidc_login
SET end_user_id = $2, browser_session_id = $3, denied_reason = $4, completed_at = $5
WHERE id = $1 AND completed_at IS NULL;

-- name: ClaimOidcLoginRedirect :execrows
UPDATE oidc_login
SET code_hash = $2, code_expires_at = $3
WHERE id = $1 AND completed_at IS NOT NULL AND denied_reason = '' AND code_hash IS NULL;

-- name: ConsumeOidcCode :one
UPDATE oidc_login
SET code_consumed_at = sqlc.arg('now')
WHERE code_hash = sqlc.arg('code_hash') AND code_consumed_at IS NULL AND code_expires_at > sqlc.arg('now')
RETURNING *;

-- name: GetSpentOidcCode :one
SELECT * FROM oidc_login WHERE code_hash = $1 AND code_consumed_at IS NOT NULL;

-- name: SetOidcLoginSession :exec
UPDATE oidc_login SET session_id = $2 WHERE id = $1;

-- name: DeleteExpiredOidcLogins :execrows
DELETE FROM oidc_login WHERE expires_at < $1;

-- name: CreateOidcLogout :one
INSERT INTO oidc_logout (id, project_id, oidc_client_id, post_logout_redirect_uri, state, ui_locales, browser_hash, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetOidcLogout :one
SELECT sqlc.embed(oidc_logout), COALESCE(oidc_client.display_name, '')::TEXT AS client_display_name
FROM oidc_logout
LEFT JOIN oidc_client ON oidc_client.id = oidc_logout.oidc_client_id
WHERE oidc_logout.id = $1;

-- name: CompleteOidcLogout :execrows
UPDATE oidc_logout SET completed_at = $2 WHERE id = $1 AND completed_at IS NULL;

-- name: DeleteExpiredOidcLogouts :execrows
DELETE FROM oidc_logout WHERE expires_at < $1;
