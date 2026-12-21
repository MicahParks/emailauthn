-- name: ListProjectsPage :many
SELECT * FROM project
WHERE NOT system AND (sqlc.narg('before')::UUID IS NULL OR id < sqlc.narg('before'))
ORDER BY id DESC
LIMIT sqlc.arg('row_limit');

-- name: ListProjectsForAccountPage :many
SELECT sqlc.embed(project), project_member.role
FROM project_member
JOIN project ON project.id = project_member.project_id
WHERE project_member.account_id = $1 AND (sqlc.narg('before')::UUID IS NULL OR project.id < sqlc.narg('before'))
ORDER BY project.id DESC
LIMIT sqlc.arg('row_limit');

-- name: GetApiKey :one
SELECT
    *
FROM
    api_key
WHERE
    id = $1 AND project_id = $2;

-- name: GetAccountDetail :one
SELECT
    sqlc.embed(account),
    end_user.email,
    end_user.last_sign_in_at,
    (EXISTS (SELECT 1 FROM totp_factor WHERE totp_factor.user_id = end_user.id AND totp_factor.confirmed_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM passkey WHERE passkey.user_id = end_user.id))::BOOLEAN AS mfa_enrolled
FROM account
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE account.id = $1;

-- name: ListAccountDetails :many
SELECT
    sqlc.embed(account),
    end_user.email,
    end_user.last_sign_in_at,
    (EXISTS (SELECT 1 FROM totp_factor WHERE totp_factor.user_id = end_user.id AND totp_factor.confirmed_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM passkey WHERE passkey.user_id = end_user.id))::BOOLEAN AS mfa_enrolled
FROM account
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE sqlc.narg('before')::UUID IS NULL OR account.id < sqlc.narg('before')
ORDER BY account.id DESC
LIMIT sqlc.arg('row_limit');

-- name: CountInstanceAdmins :one
SELECT COUNT(*) FROM account WHERE instance_admin;

-- name: CountProjectOwners :one
SELECT COUNT(*) FROM project_member WHERE project_id = $1 AND role = 'owner';

-- name: LockOwnedProjects :exec
SELECT project.id
FROM project
JOIN project_member ON project_member.project_id = project.id
WHERE project_member.account_id = $1 AND project_member.role = 'owner'
ORDER BY project.id
FOR UPDATE OF project;

-- name: ListSoleOwnedProjects :many
SELECT project.id, project.display_name
FROM project
JOIN project_member ON project_member.project_id = project.id
WHERE
    project_member.account_id = $1
    AND project_member.role = 'owner'
    AND NOT EXISTS (
        SELECT 1 FROM project_member AS other
        WHERE other.project_id = project.id AND other.role = 'owner' AND other.account_id <> $1
    )
ORDER BY project.id;

-- name: GetCreateRequest :one
SELECT * FROM create_request WHERE caller = $1 AND method = $2 AND request_id = $3;

-- name: CreateCreateRequest :execrows
INSERT INTO create_request (caller, method, request_id, request_hash, response_sealed, created_at)
VALUES (
    sqlc.arg('caller'), sqlc.arg('method'), sqlc.arg('request_id'), sqlc.arg('request_hash'), sqlc.arg('response_sealed'),
    sqlc.arg('created_at')
)
ON CONFLICT (caller, method, request_id)
DO UPDATE SET request_hash = EXCLUDED.request_hash, response_sealed = EXCLUDED.response_sealed, created_at = EXCLUDED.created_at
WHERE create_request.created_at < sqlc.arg('expired_before');

-- name: DeleteCreateRequestsBefore :execrows
DELETE FROM create_request WHERE created_at < $1;
