-- name: CreateGroup :one
INSERT INTO user_group (project_id, display_name, description, auto_join, auto_join_domains)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: CountGroups :one
SELECT COUNT(*) FROM user_group WHERE project_id = $1;

-- name: GetGroup :one
SELECT sqlc.embed(user_group), (SELECT COUNT(*) FROM group_member WHERE group_member.group_id = user_group.id)::INT AS member_count
FROM user_group
WHERE user_group.project_id = $1 AND user_group.id = $2;

-- name: GetGroupForUpdate :one
SELECT * FROM user_group WHERE project_id = $1 AND id = $2 FOR UPDATE;

-- name: ListGroups :many
SELECT sqlc.embed(user_group), (SELECT COUNT(*) FROM group_member WHERE group_member.group_id = user_group.id)::INT AS member_count
FROM user_group
WHERE
    user_group.project_id = sqlc.arg('project_id')
    AND (
        sqlc.narg('after')::UUID IS NULL
        OR (LOWER(user_group.display_name), user_group.id) > (
            SELECT LOWER(cursor_group.display_name), cursor_group.id
            FROM user_group AS cursor_group
            WHERE cursor_group.project_id = sqlc.arg('project_id') AND cursor_group.id = sqlc.narg('after')
        )
    )
ORDER BY LOWER(user_group.display_name), user_group.id
LIMIT sqlc.arg('row_limit');

-- name: UpdateGroup :one
UPDATE user_group
SET
    display_name = sqlc.arg('display_name'),
    description = sqlc.arg('description'),
    auto_join = sqlc.arg('auto_join'),
    auto_join_domains = sqlc.arg('auto_join_domains'),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id')
RETURNING *;

-- name: DeleteGroup :execrows
DELETE FROM user_group WHERE project_id = $1 AND id = $2;

-- name: ListOidcClientsAdmittingGroup :many
SELECT oidc_client.id
FROM oidc_client_allowed_group
JOIN oidc_client ON oidc_client.id = oidc_client_allowed_group.oidc_client_id
WHERE oidc_client.project_id = $1 AND oidc_client_allowed_group.group_id = $2
ORDER BY oidc_client.id;

-- name: LockGroupUsers :many
SELECT id FROM end_user WHERE project_id = $1 AND id = ANY (sqlc.arg('user_ids')::UUID[]) ORDER BY id FOR UPDATE;

-- name: CountUserGroups :many
SELECT user_id, COUNT(*)::INT AS groups
FROM group_member
WHERE project_id = $1 AND user_id = ANY (sqlc.arg('user_ids')::UUID[])
GROUP BY user_id;

-- name: AddGroupMembers :many
INSERT INTO group_member (project_id, group_id, user_id)
SELECT sqlc.arg('project_id'), sqlc.arg('group_id'), unnest(sqlc.arg('user_ids')::UUID[])
ON CONFLICT DO NOTHING
RETURNING user_id;

-- name: RemoveGroupMembers :many
DELETE FROM group_member WHERE project_id = $1 AND group_id = $2 AND user_id = ANY (sqlc.arg('user_ids')::UUID[])
RETURNING user_id;

-- name: ListGroupIDsOfUser :many
SELECT group_id FROM group_member WHERE user_id = $1 ORDER BY group_id;

-- name: ListGroupIDsOfUsers :many
SELECT user_id, group_id FROM group_member
WHERE project_id = $1 AND user_id = ANY (sqlc.arg('user_ids')::UUID[])
ORDER BY user_id, group_id;

-- name: ListAutoJoinGroups :many
SELECT id, auto_join, auto_join_domains FROM user_group WHERE project_id = $1 AND auto_join <> 'off' ORDER BY id;

-- name: ListGroupIDs :many
SELECT id FROM user_group WHERE project_id = $1 AND id = ANY (sqlc.arg('ids')::UUID[]);

-- name: ListGroupMembers :many
SELECT end_user_with_email.*
FROM end_user_with_email
JOIN group_member ON group_member.user_id = end_user_with_email.id
WHERE
    group_member.project_id = sqlc.arg('project_id')
    AND group_member.group_id = sqlc.arg('group_id')
    AND (sqlc.narg('before')::UUID IS NULL OR end_user_with_email.id < sqlc.narg('before'))
    AND (sqlc.arg('email_contains')::TEXT = '' OR EXISTS (
        SELECT 1 FROM user_email
        WHERE user_email.user_id = end_user_with_email.id AND POSITION(sqlc.arg('email_contains') IN user_email.address) > 0
    ))
    AND (NOT sqlc.arg('multiple_emails')::BOOLEAN OR EXISTS (
        SELECT 1 FROM user_email
        WHERE user_email.project_id = end_user_with_email.project_id AND user_email.user_id = end_user_with_email.id AND NOT user_email.is_primary
    ))
ORDER BY end_user_with_email.id DESC
LIMIT sqlc.arg('row_limit');
