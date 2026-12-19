-- name: GetSignInPolicy :one
SELECT * FROM sign_in_policy WHERE project_id = $1;

-- name: GetSignInPolicyForUpdate :one
SELECT * FROM sign_in_policy WHERE project_id = $1 FOR UPDATE;

-- name: GetOneEmailPerUserForShare :one
SELECT one_email_per_user FROM sign_in_policy WHERE project_id = $1 FOR SHARE;

-- name: CreateSignInPolicy :one
INSERT INTO sign_in_policy (project_id, passkey_rp_id) VALUES ($1, $2) RETURNING *;

-- name: UpdateSignInPolicy :one
UPDATE sign_in_policy
SET
    email_enabled = sqlc.arg('email_enabled'),
    email_preset = sqlc.arg('email_preset'),
    password_enabled = sqlc.arg('password_enabled'),
    password_min_length = sqlc.arg('password_min_length'),
    password_breach_check = sqlc.arg('password_breach_check'),
    password_at_sign_up = sqlc.arg('password_at_sign_up'),
    passkey_enabled = sqlc.arg('passkey_enabled'),
    passkey_rp_id = sqlc.arg('passkey_rp_id'),
    passkey_satisfies_mfa = sqlc.arg('passkey_satisfies_mfa'),
    passkey_enrollment_prompt = sqlc.arg('passkey_enrollment_prompt'),
    mfa = sqlc.arg('mfa'),
    mfa_totp = sqlc.arg('mfa_totp'),
    mfa_passkey = sqlc.arg('mfa_passkey'),
    sign_ups_enabled = sqlc.arg('sign_ups_enabled'),
    auto_link_social = sqlc.arg('auto_link_social'),
    reauthentication_window = sqlc.arg('reauthentication_window'),
    security_notices = sqlc.arg('security_notices'),
    new_device_notices = sqlc.arg('new_device_notices'),
    one_email_per_user = sqlc.arg('one_email_per_user'),
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')
RETURNING *;

-- name: ResetSignInPolicy :one
UPDATE sign_in_policy
SET
    email_enabled = DEFAULT,
    email_preset = DEFAULT,
    password_enabled = DEFAULT,
    password_min_length = DEFAULT,
    password_breach_check = DEFAULT,
    password_at_sign_up = DEFAULT,
    passkey_enabled = DEFAULT,
    passkey_rp_id = sqlc.arg('passkey_rp_id'),
    passkey_satisfies_mfa = DEFAULT,
    passkey_enrollment_prompt = DEFAULT,
    mfa = DEFAULT,
    mfa_totp = DEFAULT,
    mfa_passkey = DEFAULT,
    sign_ups_enabled = DEFAULT,
    auto_link_social = DEFAULT,
    reauthentication_window = DEFAULT,
    security_notices = DEFAULT,
    new_device_notices = DEFAULT,
    one_email_per_user = DEFAULT,
    updated_at = NOW()
WHERE project_id = sqlc.arg('project_id')
RETURNING *;

-- name: UpdateSignInPolicySignUps :one
UPDATE sign_in_policy SET sign_ups_enabled = $2, updated_at = NOW() WHERE project_id = $1 RETURNING *;

-- name: UpdateSignInPolicyEmailPreset :one
UPDATE sign_in_policy SET email_preset = $2, updated_at = NOW() WHERE project_id = $1 RETURNING *;

-- name: CountPasskeysOutsideRPID :one
SELECT COUNT(*) FROM passkey WHERE project_id = $1 AND rp_id <> $2;

-- name: CountEnabledSocialProviders :one
SELECT COUNT(*) FROM social_provider WHERE project_id = $1 AND enabled;

-- name: ApplySystemSignInPolicy :execrows
UPDATE sign_in_policy
SET mfa = sqlc.arg('mfa'), password_enabled = sqlc.arg('password_enabled'), updated_at = NOW()
WHERE project_id = (SELECT id FROM project WHERE system)
    AND (mfa <> sqlc.arg('mfa') OR password_enabled <> sqlc.arg('password_enabled'));
