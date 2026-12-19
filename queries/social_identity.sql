-- name: GetSocialIdentityBySubject :one
SELECT * FROM social_identity WHERE social_provider_id = $1 AND subject = $2;

-- name: GetSocialIdentityByUser :one
SELECT * FROM social_identity WHERE social_provider_id = $1 AND user_id = $2;

-- name: CreateSocialIdentity :one
INSERT INTO social_identity (project_id, user_id, social_provider_id, subject, email, email_verified, created_at, last_used_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
RETURNING *;

-- name: TouchSocialIdentity :exec
UPDATE social_identity SET email = $2, email_verified = $3, last_used_at = $4 WHERE id = $1;

-- name: ListUserSocialIdentities :many
SELECT sqlc.embed(social_identity), social_provider.slug, social_provider.kind, social_provider.display_name, social_provider.enabled
FROM social_identity
JOIN social_provider ON social_provider.id = social_identity.social_provider_id
WHERE social_identity.project_id = $1 AND social_identity.user_id = $2
ORDER BY social_identity.id;

-- name: GetUserSocialIdentity :one
SELECT sqlc.embed(social_identity), social_provider.slug, social_provider.kind, social_provider.display_name, social_provider.enabled
FROM social_identity
JOIN social_provider ON social_provider.id = social_identity.social_provider_id
WHERE social_identity.project_id = $1 AND social_identity.user_id = $2 AND social_identity.id = $3;

-- name: DeleteSocialIdentity :exec
DELETE FROM social_identity WHERE id = $1 AND user_id = $2;

-- name: CountSocialIdentitiesByProvider :one
SELECT COUNT(*) FROM social_identity WHERE social_provider_id = $1;

-- name: GetUserWaysIn :one
SELECT
    EXISTS (SELECT 1 FROM password_credential WHERE password_credential.user_id = sqlc.arg('user_id')) AS has_password,
    (SELECT COUNT(*) FROM passkey WHERE passkey.user_id = sqlc.arg('user_id'))::INT AS passkeys,
    (SELECT COUNT(*) FROM passkey WHERE passkey.user_id = sqlc.arg('user_id') AND passkey.id = sqlc.arg('removing_passkey'))::INT AS removing_passkeys,
    (
        SELECT COUNT(*)
        FROM social_identity
        JOIN social_provider ON social_provider.id = social_identity.social_provider_id
        WHERE social_identity.user_id = sqlc.arg('user_id') AND social_provider.enabled
    )::INT AS social_identities,
    (
        SELECT COUNT(*)
        FROM social_identity
        JOIN social_provider ON social_provider.id = social_identity.social_provider_id
        WHERE social_identity.user_id = sqlc.arg('user_id') AND social_provider.enabled AND social_identity.id = sqlc.arg('removing_identity')
    )::INT AS removing_identities;
