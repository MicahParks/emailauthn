-- name: GetAccount :one
SELECT sqlc.embed(account), end_user.email
FROM account
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE account.id = $1;

-- name: GetAccountByEmail :one
SELECT sqlc.embed(account), end_user.email
FROM account
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE end_user.email = $1;

-- name: GetAccountByEndUser :one
SELECT sqlc.embed(account), end_user.email
FROM account
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE account.end_user_id = $1;

-- name: CreateAccount :one
INSERT INTO account (end_user_id, instance_admin) VALUES ($1, $2) RETURNING *;

-- name: UpdateAccount :one
UPDATE account SET display_name = $2 WHERE id = $1 RETURNING *;

-- name: GetProjectMemberRole :one
SELECT role FROM project_member WHERE project_id = $1 AND account_id = $2;

-- name: GetProjectMember :one
SELECT sqlc.embed(project_member), end_user.email, account.display_name
FROM project_member
JOIN account ON account.id = project_member.account_id
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE project_member.project_id = $1 AND project_member.account_id = $2;

-- name: IsProjectMemberEmail :one
SELECT EXISTS (
    SELECT 1
    FROM project_member
    JOIN account ON account.id = project_member.account_id
    JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
    WHERE project_member.project_id = $1 AND end_user.email = $2
);

-- name: ListProjectMembers :many
SELECT sqlc.embed(project_member), end_user.email, account.display_name
FROM project_member
JOIN account ON account.id = project_member.account_id
JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE project_member.project_id = $1
ORDER BY project_member.created_at, project_member.account_id;

-- name: CreateProjectMember :exec
INSERT INTO project_member (project_id, account_id, role) VALUES ($1, $2, $3);

-- name: UpdateProjectMemberRole :one
UPDATE project_member SET role = $3, updated_at = NOW() WHERE project_id = $1 AND account_id = $2 RETURNING *;

-- name: DeleteProjectMember :exec
DELETE FROM project_member WHERE project_id = $1 AND account_id = $2;

-- name: CreateInvitation :one
INSERT INTO invitation (project_id, email, role, inviter_account_id, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, email)
DO UPDATE SET role = EXCLUDED.role, inviter_account_id = EXCLUDED.inviter_account_id, expires_at = EXCLUDED.expires_at, created_at = NOW()
RETURNING *;

-- name: GetInvitation :one
SELECT * FROM invitation WHERE project_id = $1 AND id = $2;

-- name: ListInvitations :many
SELECT sqlc.embed(invitation), project.display_name AS project_display_name, COALESCE(end_user.email, '') AS inviter_email
FROM invitation
JOIN project ON project.id = invitation.project_id
LEFT JOIN account ON account.id = invitation.inviter_account_id
LEFT JOIN end_user_with_email AS end_user ON end_user.id = account.end_user_id
WHERE
    (sqlc.arg('show_expired')::BOOLEAN OR invitation.expires_at > sqlc.arg('now'))
    AND (sqlc.narg('project_id')::UUID IS NULL OR invitation.project_id = sqlc.narg('project_id'))
    AND (sqlc.narg('id')::UUID IS NULL OR invitation.id = sqlc.narg('id'))
    AND (sqlc.narg('email')::TEXT IS NULL OR invitation.email = sqlc.narg('email'))
ORDER BY invitation.id;

-- name: HasInvitation :one
SELECT EXISTS (SELECT 1 FROM invitation WHERE email = $1 AND expires_at > NOW());

-- name: DeleteInvitation :one
DELETE FROM invitation WHERE project_id = $1 AND id = $2 RETURNING *;

-- name: DeleteProjectInvitationsByEmail :many
DELETE FROM invitation WHERE project_id = $1 AND email = $2 RETURNING *;

-- name: DeleteExpiredInvitations :execrows
DELETE FROM invitation WHERE expires_at < $1;

-- name: ReconcileInstanceAdmins :many
UPDATE account
SET instance_admin = NOT account.instance_admin
FROM user_email
WHERE user_email.user_id = account.end_user_id
    AND user_email.is_primary
    AND account.instance_admin <> (user_email.address = ANY(sqlc.arg(admins)::TEXT[]))
RETURNING account.id, user_email.address AS email, account.instance_admin;
