-- name: ListUserCredentials :many
SELECT
    u.id AS user_id,
    (pc.user_id IS NOT NULL)::BOOLEAN AS password_set,
    COALESCE(pc.change_required OR pc.breached_at IS NOT NULL, FALSE)::BOOLEAN AS password_change_required,
    EXISTS (SELECT 1 FROM totp_factor t WHERE t.user_id = u.id AND t.confirmed_at IS NOT NULL)::BOOLEAN AS totp_enrolled,
    (SELECT COUNT(*) FROM passkey p WHERE p.user_id = u.id)::INT AS passkey_count,
    (SELECT COUNT(*) FROM recovery_code r WHERE r.user_id = u.id AND r.used_at IS NULL)::INT AS recovery_codes_remaining,
    ARRAY(
        SELECT sp.slug
        FROM social_identity si
        JOIN social_provider sp ON sp.id = si.social_provider_id
        WHERE si.user_id = u.id
        ORDER BY sp.slug
    )::TEXT[] AS social_providers
FROM end_user u
LEFT JOIN password_credential pc ON pc.user_id = u.id
WHERE u.project_id = sqlc.arg('project_id') AND u.id = ANY (sqlc.arg('user_ids')::UUID[]);
