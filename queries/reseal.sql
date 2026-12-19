-- name: CountSealedValuesByKey :many
SELECT 'signing_key.private_key_encrypted'::TEXT AS place, convert_from(substring(private_key_encrypted FROM 2 FOR get_byte(private_key_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM signing_key
WHERE private_key_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'email_provider.config_encrypted'::TEXT AS place, convert_from(substring(config_encrypted FROM 2 FOR get_byte(config_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM email_provider
WHERE config_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'abuse_rules.captcha_secret_encrypted'::TEXT AS place, convert_from(substring(captcha_secret_encrypted FROM 2 FOR get_byte(captcha_secret_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM abuse_rules
WHERE captcha_secret_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'session.refresh_seed_encrypted'::TEXT AS place, convert_from(substring(refresh_seed_encrypted FROM 2 FOR get_byte(refresh_seed_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM session
WHERE refresh_seed_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'webhook_endpoint.secret_encrypted'::TEXT AS place, convert_from(substring(secret_encrypted FROM 2 FOR get_byte(secret_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM webhook_endpoint
WHERE secret_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'oauth_connection.seed_encrypted'::TEXT AS place, convert_from(substring(seed_encrypted FROM 2 FOR get_byte(seed_encrypted, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM oauth_connection
WHERE seed_encrypted IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'password_credential.hash_sealed'::TEXT AS place, convert_from(substring(hash_sealed FROM 2 FOR get_byte(hash_sealed, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM password_credential
WHERE hash_sealed IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'totp_factor.secret_sealed'::TEXT AS place, convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM totp_factor
WHERE secret_sealed IS NOT NULL
GROUP BY 2
UNION ALL
SELECT 'social_provider.secret_sealed'::TEXT AS place, convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') AS key_id, COUNT(*) AS total
FROM social_provider
WHERE secret_sealed IS NOT NULL
GROUP BY 2;

-- name: ListSigningKeysSealedWithout :many
SELECT id AS id, private_key_encrypted AS sealed
FROM signing_key
WHERE private_key_encrypted IS NOT NULL AND convert_from(substring(private_key_encrypted FROM 2 FOR get_byte(private_key_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealSigningKey :execrows
UPDATE signing_key SET private_key_encrypted = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND private_key_encrypted = sqlc.arg('previous');

-- name: ListEmailProvidersSealedWithout :many
SELECT project_id AS id, config_encrypted AS sealed
FROM email_provider
WHERE config_encrypted IS NOT NULL AND convert_from(substring(config_encrypted FROM 2 FOR get_byte(config_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealEmailProvider :execrows
UPDATE email_provider SET config_encrypted = sqlc.arg('sealed') WHERE project_id = sqlc.arg('id') AND config_encrypted = sqlc.arg('previous');

-- name: ListCaptchaSecretsSealedWithout :many
SELECT project_id AS id, captcha_secret_encrypted AS sealed
FROM abuse_rules
WHERE captcha_secret_encrypted IS NOT NULL AND convert_from(substring(captcha_secret_encrypted FROM 2 FOR get_byte(captcha_secret_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealCaptchaSecret :execrows
UPDATE abuse_rules SET captcha_secret_encrypted = sqlc.arg('sealed') WHERE project_id = sqlc.arg('id') AND captcha_secret_encrypted = sqlc.arg('previous');

-- name: ListRefreshSeedsSealedWithout :many
SELECT id AS id, refresh_seed_encrypted AS sealed
FROM session
WHERE refresh_seed_encrypted IS NOT NULL AND convert_from(substring(refresh_seed_encrypted FROM 2 FOR get_byte(refresh_seed_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealRefreshSeed :execrows
UPDATE session SET refresh_seed_encrypted = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND refresh_seed_encrypted = sqlc.arg('previous');

-- name: ListWebhookSecretsSealedWithout :many
SELECT id AS id, secret_encrypted AS sealed
FROM webhook_endpoint
WHERE secret_encrypted IS NOT NULL AND convert_from(substring(secret_encrypted FROM 2 FOR get_byte(secret_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealWebhookSecret :execrows
UPDATE webhook_endpoint SET secret_encrypted = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND secret_encrypted = sqlc.arg('previous');

-- name: ListOauthSeedsSealedWithout :many
SELECT id AS id, seed_encrypted AS sealed
FROM oauth_connection
WHERE seed_encrypted IS NOT NULL AND convert_from(substring(seed_encrypted FROM 2 FOR get_byte(seed_encrypted, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealOauthSeed :execrows
UPDATE oauth_connection SET seed_encrypted = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND seed_encrypted = sqlc.arg('previous');

-- name: ListPasswordHashesSealedWithout :many
SELECT user_id AS id, hash_sealed AS sealed
FROM password_credential
WHERE convert_from(substring(hash_sealed FROM 2 FOR get_byte(hash_sealed, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealPasswordHash :execrows
UPDATE password_credential SET hash_sealed = sqlc.arg('sealed') WHERE user_id = sqlc.arg('id') AND hash_sealed = sqlc.arg('previous');

-- name: ListTotpSecretsSealedWithout :many
SELECT id AS id, secret_sealed AS sealed
FROM totp_factor
WHERE convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealTotpSecret :execrows
UPDATE totp_factor SET secret_sealed = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND secret_sealed = sqlc.arg('previous');

-- name: ListSocialProviderSecretsSealedWithout :many
SELECT id AS id, secret_sealed AS sealed
FROM social_provider
WHERE secret_sealed IS NOT NULL AND convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') <> sqlc.arg('key_id')::TEXT
LIMIT sqlc.arg('row_limit');

-- name: ResealSocialProviderSecret :execrows
UPDATE social_provider SET secret_sealed = sqlc.arg('sealed') WHERE id = sqlc.arg('id') AND secret_sealed = sqlc.arg('previous');

-- name: DeletePasswordsSealedWith :execrows
DELETE FROM password_credential WHERE convert_from(substring(hash_sealed FROM 2 FOR get_byte(hash_sealed, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT;

-- name: DeleteTotpFactorsSealedWith :execrows
DELETE FROM totp_factor WHERE convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT;

-- name: ClearSocialProviderSecretsSealedWith :many
UPDATE social_provider SET secret_sealed = NULL, enabled = FALSE
WHERE secret_sealed IS NOT NULL AND convert_from(substring(secret_sealed FROM 2 FOR get_byte(secret_sealed, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT
RETURNING id;

-- name: DeleteSessionsSealedWith :execrows
DELETE FROM session WHERE convert_from(substring(refresh_seed_encrypted FROM 2 FOR get_byte(refresh_seed_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT;

-- name: DeleteOauthConnectionsSealedWith :execrows
DELETE FROM oauth_connection WHERE convert_from(substring(seed_encrypted FROM 2 FOR get_byte(seed_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT;

-- name: DeleteEmailProvidersSealedWith :many
DELETE FROM email_provider WHERE convert_from(substring(config_encrypted FROM 2 FOR get_byte(config_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT RETURNING project_id;

-- name: ClearCaptchaSecretsSealedWith :many
UPDATE abuse_rules SET captcha_provider = 'none', captcha_secret_encrypted = NULL
WHERE captcha_secret_encrypted IS NOT NULL AND convert_from(substring(captcha_secret_encrypted FROM 2 FOR get_byte(captcha_secret_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT
RETURNING project_id;

-- name: ListWebhookSecretsSealedWith :many
SELECT id, secret_encrypted FROM webhook_endpoint WHERE convert_from(substring(secret_encrypted FROM 2 FOR get_byte(secret_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT;

-- name: DeleteSigningKeysSealedWith :many
DELETE FROM signing_key WHERE convert_from(substring(private_key_encrypted FROM 2 FOR get_byte(private_key_encrypted, 0)), 'UTF8') = sqlc.arg('key_id')::TEXT RETURNING project_id, algorithm, state;
