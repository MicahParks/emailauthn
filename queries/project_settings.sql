-- name: GetBranding :one
SELECT * FROM branding WHERE project_id = $1;

-- name: GetBrandingForUpdate :one
SELECT * FROM branding WHERE project_id = $1 FOR UPDATE;

-- name: CreateBranding :one
INSERT INTO branding (project_id, product_name) VALUES ($1, $2) RETURNING *;

-- name: UpdateBranding :one
UPDATE branding
SET
    product_name = COALESCE(sqlc.narg('product_name'), product_name),
    brand_color = COALESCE(sqlc.narg('brand_color'), brand_color),
    logo_link_uri = COALESCE(sqlc.narg('logo_link_uri'), logo_link_uri),
    footer_text = COALESCE(sqlc.narg('footer_text'), footer_text),
    terms_uri = COALESCE(sqlc.narg('terms_uri'), terms_uri),
    privacy_uri = COALESCE(sqlc.narg('privacy_uri'), privacy_uri),
    support_uri = COALESCE(sqlc.narg('support_uri'), support_uri),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')
RETURNING *;

-- name: ResetBranding :one
UPDATE branding
SET
    product_name = sqlc.arg('product_name'),
    brand_color = DEFAULT,
    logo_link_uri = DEFAULT,
    footer_text = DEFAULT,
    terms_uri = DEFAULT,
    privacy_uri = DEFAULT,
    support_uri = DEFAULT,
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')
RETURNING *;

-- name: ListLogoVersions :many
SELECT variant, version, sha256 FROM logo WHERE project_id = $1;

-- name: GetLogo :one
SELECT * FROM logo WHERE project_id = $1 AND variant = $2;

-- name: UpsertLogo :exec
INSERT INTO logo (project_id, variant, content, content_type, width, height)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (project_id, variant)
DO UPDATE SET content = EXCLUDED.content, content_type = EXCLUDED.content_type, width = EXCLUDED.width, height = EXCLUDED.height, version = uuidv7();

-- name: DeleteLogo :exec
DELETE FROM logo WHERE project_id = $1 AND variant = $2;

-- name: DeleteLogos :execrows
DELETE FROM logo WHERE project_id = $1;

-- name: GetTemplateCopy :one
SELECT * FROM template_copy WHERE project_id = $1 AND locale = $2 AND purpose = $3;

-- name: ListTemplateCopies :many
SELECT * FROM template_copy WHERE project_id = $1 AND locale = $2;

-- name: UpsertTemplateCopy :one
INSERT INTO template_copy (project_id, locale, purpose, strings)
VALUES ($1, $2, $3, $4)
ON CONFLICT (project_id, locale, purpose)
DO UPDATE SET strings = EXCLUDED.strings, updated_at = NOW()
RETURNING *;

-- name: DeleteTemplateCopy :exec
DELETE FROM template_copy WHERE project_id = $1 AND locale = $2 AND purpose = $3;

-- name: GetAbuseRules :one
SELECT * FROM abuse_rules WHERE project_id = $1;

-- name: GetAbuseRulesForUpdate :one
SELECT * FROM abuse_rules WHERE project_id = $1 FOR UPDATE;

-- name: CreateAbuseRules :one
INSERT INTO abuse_rules (project_id) VALUES ($1) RETURNING *;

-- name: UpdateAbuseRules :one
UPDATE abuse_rules
SET
    challenges_per_email_per_hour = COALESCE(sqlc.narg('challenges_per_email_per_hour'), challenges_per_email_per_hour),
    challenges_per_ip_per_hour = COALESCE(sqlc.narg('challenges_per_ip_per_hour'), challenges_per_ip_per_hour),
    allowed_email_domains = COALESCE(sqlc.narg('allowed_email_domains'), allowed_email_domains),
    blocked_email_domains = COALESCE(sqlc.narg('blocked_email_domains'), blocked_email_domains),
    block_disposable_emails = COALESCE(sqlc.narg('block_disposable_emails'), block_disposable_emails),
    captcha_provider = COALESCE(sqlc.narg('captcha_provider'), captcha_provider),
    captcha_secret_encrypted = CASE WHEN sqlc.arg('set_captcha_secret')::BOOLEAN THEN sqlc.narg('captcha_secret_encrypted') ELSE captcha_secret_encrypted END,
    captcha_site_key = COALESCE(sqlc.narg('captcha_site_key'), captcha_site_key),
    failed_sign_ins_per_ip_per_hour = COALESCE(sqlc.narg('failed_sign_ins_per_ip_per_hour'), failed_sign_ins_per_ip_per_hour),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')
RETURNING *;

-- name: ResetAbuseRules :one
UPDATE abuse_rules
SET
    challenges_per_email_per_hour = DEFAULT,
    challenges_per_ip_per_hour = DEFAULT,
    allowed_email_domains = DEFAULT,
    blocked_email_domains = DEFAULT,
    block_disposable_emails = DEFAULT,
    captcha_provider = DEFAULT,
    captcha_secret_encrypted = DEFAULT,
    captcha_site_key = DEFAULT,
    failed_sign_ins_per_ip_per_hour = DEFAULT,
    updated_at = NOW()
WHERE project_id = $1
RETURNING *;

-- name: GetEmailProvider :one
SELECT * FROM email_provider WHERE project_id = $1;

-- name: GetEmailProviderForUpdate :one
SELECT * FROM email_provider WHERE project_id = $1 FOR UPDATE;

-- name: ListProjectsWithEmailProvider :many
SELECT project_id FROM email_provider WHERE project_id = ANY(sqlc.arg('project_ids')::UUID[]);

-- name: GetEmailProviderByWebhookToken :one
SELECT * FROM email_provider WHERE webhook_token = $1;

-- name: UpsertEmailProvider :one
INSERT INTO email_provider (project_id, kind, from_address, from_name, reply_to, config_encrypted, webhook_token)
VALUES (@project_id, @kind, @from_address, @from_name, @reply_to, @config_encrypted, @webhook_token)
ON CONFLICT (project_id)
DO UPDATE SET
    kind = EXCLUDED.kind,
    from_address = EXCLUDED.from_address,
    from_name = EXCLUDED.from_name,
    reply_to = EXCLUDED.reply_to,
    config_encrypted = EXCLUDED.config_encrypted,
    verified_at = CASE WHEN @keep_verified::BOOLEAN THEN email_provider.verified_at ELSE NULL END,
    updated_at = NOW()
RETURNING *;

-- name: CreateEmailProvider :one
INSERT INTO email_provider (project_id, kind, from_address, from_name, reply_to, config_encrypted, webhook_token)
VALUES (@project_id, @kind, @from_address, @from_name, @reply_to, @config_encrypted, @webhook_token)
ON CONFLICT (project_id) DO NOTHING
RETURNING *;

-- name: RotateEmailProviderWebhookToken :one
UPDATE email_provider SET webhook_token = $2, updated_at = NOW() WHERE project_id = $1 RETURNING *;

-- name: MarkEmailProviderVerified :one
UPDATE email_provider SET verified_at = NOW() WHERE project_id = $1 RETURNING *;

-- name: DeleteEmailProvider :exec
DELETE FROM email_provider WHERE project_id = $1;

-- name: IsSuppressed :one
SELECT EXISTS (SELECT 1 FROM suppression WHERE project_id = $1 AND email = $2);

-- name: ListSuppressions :many
SELECT *
FROM suppression
WHERE
    project_id = sqlc.arg('project_id')
    AND (sqlc.narg('before')::UUID IS NULL OR id < sqlc.narg('before'))
    AND (sqlc.arg('email_contains')::TEXT = '' OR POSITION(sqlc.arg('email_contains') IN email) > 0)
ORDER BY id DESC
LIMIT sqlc.arg('row_limit');

-- name: UpsertSuppression :one
INSERT INTO suppression (project_id, email, reason)
VALUES ($1, $2, $3)
ON CONFLICT (project_id, email) DO UPDATE SET reason = suppression.reason
RETURNING *;

-- name: DeleteSuppression :one
DELETE FROM suppression WHERE project_id = $1 AND id = $2 RETURNING *;

-- name: GetDomainCheck :one
SELECT * FROM domain_check WHERE project_id = $1;

-- name: UpsertDomainCheck :one
INSERT INTO domain_check (project_id, domain, provider_kind, findings, dkim_selectors)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id)
DO UPDATE SET domain = EXCLUDED.domain, provider_kind = EXCLUDED.provider_kind, findings = EXCLUDED.findings, dkim_selectors = EXCLUDED.dkim_selectors, checked_at = NOW()
RETURNING *;
