-- name: GetSystemProject :one
SELECT * FROM project WHERE system;

-- name: CreateProject :one
INSERT INTO project (display_name, system) VALUES ($1, $2) RETURNING *;

-- name: GetProject :one
SELECT * FROM project WHERE id = $1;

-- name: ListProjects :many
SELECT * FROM project WHERE NOT system ORDER BY id;

-- name: ListProjectsForAccount :many
SELECT sqlc.embed(project), project_member.role
FROM project
JOIN project_member ON project_member.project_id = project.id
WHERE project_member.account_id = $1
ORDER BY project.id;

-- name: UpdateProject :one
UPDATE project
SET
    display_name = COALESCE(sqlc.narg('display_name'), display_name),
    redirect_uris = COALESCE(sqlc.narg('redirect_uris'), redirect_uris),
    allowed_origins = COALESCE(sqlc.narg('allowed_origins'), allowed_origins),
    challenge_lifetime = COALESCE(sqlc.narg('challenge_lifetime'), challenge_lifetime),
    code_length = COALESCE(sqlc.narg('code_length'), code_length),
    max_attempts = COALESCE(sqlc.narg('max_attempts'), max_attempts),
    access_token_lifetime = COALESCE(sqlc.narg('access_token_lifetime'), access_token_lifetime),
    session_lifetime = COALESCE(sqlc.narg('session_lifetime'), session_lifetime),
    session_idle_lifetime = COALESCE(sqlc.narg('session_idle_lifetime'), session_idle_lifetime),
    updated_at = NOW()
WHERE
    id = sqlc.arg('id')
RETURNING *;

-- name: DeleteProject :exec
DELETE FROM project WHERE id = $1;

-- name: AuthenticateApiKey :one
SELECT
    api_key.id AS api_key_id,
    api_key.kind,
    api_key.display_name AS api_key_display_name,
    api_key.prefix AS api_key_prefix,
    api_key.last_used_at,
    sqlc.embed(project)
FROM
    api_key
    JOIN project ON project.id = api_key.project_id
WHERE
    api_key.secret_hash = $1
    AND api_key.revoked_at IS NULL
    AND (api_key.expires_at IS NULL OR api_key.expires_at > NOW());

-- name: TouchApiKey :exec
UPDATE api_key SET last_used_at = date_trunc('hour', NOW()) WHERE id = $1;

-- name: CreateApiKey :one
INSERT INTO api_key (project_id, kind, display_name, prefix, secret_hash, publishable_secret, creator_account_id, creator, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListApiKeys :many
SELECT
    *
FROM
    api_key
WHERE
    project_id = $1
    AND (sqlc.arg('show_revoked')::BOOLEAN OR revoked_at IS NULL)
ORDER BY
    id DESC;

-- name: UpdateApiKeyDisplayName :one
UPDATE api_key SET display_name = $3 WHERE id = $1 AND project_id = $2 RETURNING *;

-- name: RevokeApiKey :one
UPDATE api_key SET revoked_at = COALESCE(revoked_at, NOW()) WHERE id = $1 AND project_id = $2 RETURNING *;
