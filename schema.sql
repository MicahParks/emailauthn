CREATE TABLE schema_version (
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    version INT NOT NULL,
    updated TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO schema_version (version) VALUES (0);

CREATE TABLE project (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    system BOOLEAN NOT NULL DEFAULT FALSE,
    display_name TEXT NOT NULL,
    redirect_uris TEXT[] NOT NULL DEFAULT '{}',
    allowed_origins TEXT[] NOT NULL DEFAULT '{}',
    challenge_lifetime INTERVAL NOT NULL DEFAULT '10 minutes',
    code_length INT NOT NULL DEFAULT 6 CHECK (code_length BETWEEN 6 AND 10),
    max_attempts INT NOT NULL DEFAULT 5 CHECK (max_attempts BETWEEN 3 AND 10),
    access_token_lifetime INTERVAL NOT NULL DEFAULT '10 minutes',
    session_lifetime INTERVAL NOT NULL DEFAULT '30 days',
    session_idle_lifetime INTERVAL NOT NULL DEFAULT '0',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX project_system ON project (system) WHERE system;

CREATE TABLE end_user (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    display_name TEXT NOT NULL DEFAULT '' CHECK (char_length(display_name) <= 200),
    external_id TEXT,
    metadata JSONB NOT NULL DEFAULT '{}',
    custom_claims JSONB NOT NULL DEFAULT '{}',
    blocked_at TIMESTAMPTZ,
    -- The user declined the optional passkey offer at the end of a sign-in.
    enroll_prompt_dismissed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_sign_in_at TIMESTAMPTZ,
    UNIQUE (project_id, external_id),
    UNIQUE (project_id, id)
);
CREATE INDEX end_user_project_created ON end_user (project_id, id DESC);

-- Every address signs in and is unique per project. Only the primary may be unverified. Every user has
-- exactly one primary (enforced in code: a primary flip clears the old row first, then sets the new one,
-- in one transaction).
CREATE TABLE user_email (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL,
    user_id UUID NOT NULL,
    address TEXT NOT NULL CHECK (address = LOWER(address) AND char_length(address) <= 254),
    verified_at TIMESTAMPTZ,
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    source TEXT NOT NULL CHECK (source IN ('sign_in', 'api', 'import', 'self', 'social')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (project_id, user_id) REFERENCES end_user (project_id, id) ON DELETE CASCADE,
    UNIQUE (project_id, address),
    CHECK (verified_at IS NOT NULL OR is_primary)
);
CREATE INDEX user_email_user ON user_email (user_id);
CREATE UNIQUE INDEX user_email_primary ON user_email (user_id) WHERE is_primary;
-- Users with more than one address.
CREATE INDEX user_email_other ON user_email (project_id, user_id) WHERE NOT is_primary;

-- An end user with their primary address, the one `email` claim and `User.email`.
CREATE VIEW end_user_with_email AS
SELECT
    end_user.id, end_user.project_id, end_user.display_name, end_user.external_id, end_user.metadata,
    end_user.custom_claims, end_user.blocked_at, end_user.enroll_prompt_dismissed_at, end_user.created_at,
    end_user.updated_at, end_user.last_sign_in_at, user_email.address AS email, user_email.verified_at AS email_verified_at
FROM end_user JOIN user_email ON user_email.user_id = end_user.id AND user_email.is_primary;

CREATE TABLE account (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    end_user_id UUID NOT NULL UNIQUE REFERENCES end_user (id) ON DELETE CASCADE,
    display_name TEXT NOT NULL DEFAULT '',
    instance_admin BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE project_member (
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'developer', 'viewer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, account_id)
);
CREATE INDEX project_member_account ON project_member (account_id);

CREATE TABLE invitation (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    email TEXT NOT NULL CHECK (email = LOWER(email)),
    role TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'developer', 'viewer')),
    inviter_account_id UUID REFERENCES account (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    UNIQUE (project_id, email)
);
CREATE INDEX invitation_email ON invitation (email);

CREATE TABLE api_key (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('secret', 'publishable')),
    display_name TEXT NOT NULL,
    prefix TEXT NOT NULL,
    secret_hash BYTEA NOT NULL UNIQUE,
    publishable_secret TEXT,
    creator_account_id UUID REFERENCES account (id) ON DELETE SET NULL,
    -- Who created it, captured: an address, a personal access token's name, or `bootstrap`.
    creator TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    CHECK ((kind = 'publishable') = (publishable_secret IS NOT NULL))
);
CREATE INDEX api_key_project ON api_key (project_id);

CREATE TABLE signing_key (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    algorithm TEXT NOT NULL CHECK (algorithm IN ('RS256', 'ES256', 'EdDSA')),
    public_jwk JSONB NOT NULL,
    private_key_encrypted BYTEA NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending', 'active', 'retiring', 'retired')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    activate_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    retire_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX signing_key_active ON signing_key (project_id) WHERE state = 'active';
CREATE UNIQUE INDEX signing_key_pending ON signing_key (project_id) WHERE state = 'pending';
CREATE INDEX signing_key_project ON signing_key (project_id);

CREATE TABLE email_provider (
    project_id UUID PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('resend', 'ses', 'mailgun', 'sendgrid', 'postmark', 'smtp')),
    from_address TEXT NOT NULL,
    from_name TEXT NOT NULL DEFAULT '',
    reply_to TEXT NOT NULL DEFAULT '',
    config_encrypted BYTEA NOT NULL,
    webhook_token TEXT NOT NULL UNIQUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    verified_at TIMESTAMPTZ
);

CREATE TABLE branding (
    project_id UUID PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    product_name TEXT NOT NULL DEFAULT '',
    brand_color TEXT NOT NULL DEFAULT '#4f46e5' CHECK (brand_color ~ '^#[0-9a-f]{6}$'),
    logo_link_uri TEXT NOT NULL DEFAULT '',
    footer_text TEXT NOT NULL DEFAULT '',
    terms_uri TEXT NOT NULL DEFAULT '',
    privacy_uri TEXT NOT NULL DEFAULT '',
    support_uri TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE logo (
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    variant TEXT NOT NULL CHECK (variant IN ('light', 'dark', 'icon')),
    content BYTEA NOT NULL,
    content_type TEXT NOT NULL,
    width INT NOT NULL,
    height INT NOT NULL,
    version UUID NOT NULL DEFAULT uuidv7(),
    sha256 BYTEA NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED,
    PRIMARY KEY (project_id, variant)
);

CREATE TABLE template_copy (
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    locale TEXT NOT NULL,
    purpose TEXT NOT NULL,
    strings JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, locale, purpose)
);

CREATE TABLE abuse_rules (
    project_id UUID PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    challenges_per_email_per_hour INT NOT NULL DEFAULT 5 CHECK (challenges_per_email_per_hour >= 0),
    challenges_per_ip_per_hour INT NOT NULL DEFAULT 30 CHECK (challenges_per_ip_per_hour >= 0),
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    blocked_email_domains TEXT[] NOT NULL DEFAULT '{}',
    block_disposable_emails BOOLEAN NOT NULL DEFAULT FALSE,
    captcha_provider TEXT NOT NULL DEFAULT 'none' CHECK (captcha_provider IN ('none', 'turnstile', 'recaptcha', 'hcaptcha')),
    captcha_secret_encrypted BYTEA,
    captcha_site_key TEXT NOT NULL DEFAULT '',
    failed_sign_ins_per_ip_per_hour INT NOT NULL DEFAULT 100 CHECK (failed_sign_ins_per_ip_per_hour >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sign_in_policy (
    project_id UUID PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    email_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    email_preset TEXT NOT NULL DEFAULT 'code_and_link' CHECK (email_preset IN ('code_and_link', 'code_only', 'link_only')),
    password_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    password_min_length INT NOT NULL DEFAULT 15 CHECK (password_min_length BETWEEN 8 AND 64),
    password_breach_check BOOLEAN NOT NULL DEFAULT FALSE,
    password_at_sign_up TEXT NOT NULL DEFAULT 'off' CHECK (password_at_sign_up IN ('off', 'optional', 'required')),
    passkey_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    -- Set at provisioning to the registrable domain of the instance's public host.
    passkey_rp_id TEXT NOT NULL,
    passkey_satisfies_mfa BOOLEAN NOT NULL DEFAULT TRUE,
    passkey_enrollment_prompt BOOLEAN NOT NULL DEFAULT TRUE,
    mfa TEXT NOT NULL DEFAULT 'off' CHECK (mfa IN ('off', 'optional', 'required')),
    mfa_totp BOOLEAN NOT NULL DEFAULT TRUE,
    mfa_passkey BOOLEAN NOT NULL DEFAULT TRUE,
    sign_ups_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    auto_link_social BOOLEAN NOT NULL DEFAULT TRUE,
    reauthentication_window INTERVAL NOT NULL DEFAULT '10 minutes'
        CHECK (reauthentication_window BETWEEN INTERVAL '1 minute' AND INTERVAL '24 hours'),
    security_notices BOOLEAN NOT NULL DEFAULT TRUE,
    new_device_notices BOOLEAN NOT NULL DEFAULT FALSE,
    one_email_per_user BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (mfa = 'off' OR mfa_totp OR mfa_passkey)
);

CREATE TABLE social_provider (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    slug TEXT NOT NULL CHECK (slug ~ '^[a-z]([a-z0-9-]{0,30}[a-z0-9])?$'),
    kind TEXT NOT NULL CHECK (kind IN ('google', 'apple', 'github', 'microsoft', 'gitlab', 'discord', 'oidc')),
    display_name TEXT NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 64),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    allow_sign_up BOOLEAN NOT NULL DEFAULT TRUE,
    client_id TEXT NOT NULL,
    -- The client secret, or Apple's .p8 private key (`social-provider-secret`). NULL after forget-key.
    secret_sealed BYTEA,
    -- Non-secret settings by kind: apple {team_id, key_id}, microsoft {tenant}, gitlab {base_uri}, oidc {issuer}.
    settings JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, slug)
);

CREATE TABLE user_group (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    display_name TEXT NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 100),
    description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    auto_join TEXT NOT NULL DEFAULT 'off' CHECK (auto_join IN ('off', 'everyone', 'domains')),
    auto_join_domains TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, id),
    CHECK ((auto_join = 'domains') = (cardinality(auto_join_domains) > 0))
);
CREATE UNIQUE INDEX user_group_name ON user_group (project_id, LOWER(display_name));

CREATE TABLE group_member (
    project_id UUID NOT NULL,
    group_id UUID NOT NULL,
    user_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, user_id),
    FOREIGN KEY (project_id, group_id) REFERENCES user_group (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, user_id) REFERENCES end_user (project_id, id) ON DELETE CASCADE
);
CREATE INDEX group_member_user ON group_member (user_id);

CREATE TABLE oidc_client (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    display_name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('confidential', 'public')),
    redirect_uris TEXT[] NOT NULL DEFAULT '{}',
    post_logout_redirect_uris TEXT[] NOT NULL DEFAULT '{}',
    always_reauthenticate BOOLEAN NOT NULL DEFAULT FALSE,
    introspection_allowed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (kind = 'confidential' OR NOT introspection_allowed)
);
CREATE INDEX oidc_client_project ON oidc_client (project_id);

CREATE TABLE oidc_client_secret (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    oidc_client_id UUID NOT NULL REFERENCES oidc_client (id) ON DELETE CASCADE,
    secret_hash BYTEA NOT NULL UNIQUE,
    hint TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);
CREATE INDEX oidc_client_secret_client ON oidc_client_secret (oidc_client_id);

-- Not CASCADE: deleting a group a client admits would empty the list, and an empty list admits everyone.
-- Deferred to commit, because deleting the project reaches user_group before it reaches these rows.
CREATE TABLE oidc_client_allowed_group (
    oidc_client_id UUID NOT NULL REFERENCES oidc_client (id) ON DELETE CASCADE,
    group_id UUID NOT NULL REFERENCES user_group (id) ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (oidc_client_id, group_id)
);
CREATE INDEX oidc_client_allowed_group_group ON oidc_client_allowed_group (group_id);

CREATE TABLE oidc_client_logo (
    oidc_client_id UUID PRIMARY KEY REFERENCES oidc_client (id) ON DELETE CASCADE,
    content BYTEA NOT NULL,
    content_type TEXT NOT NULL,
    width INT NOT NULL,
    height INT NOT NULL,
    version UUID NOT NULL DEFAULT uuidv7(),
    sha256 BYTEA NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED
);

CREATE TABLE browser_session (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    end_user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    amr TEXT[] NOT NULL,
    aal SMALLINT NOT NULL CHECK (aal IN (1, 2)),
    auth_time TIMESTAMPTZ NOT NULL,
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX browser_session_end_user ON browser_session (end_user_id, id DESC);
CREATE INDEX browser_session_expires ON browser_session (expires_at);

CREATE TABLE session (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    end_user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    oidc_client_id UUID REFERENCES oidc_client (id) ON DELETE CASCADE,
    browser_session_id UUID REFERENCES browser_session (id) ON DELETE SET NULL,
    scope TEXT NOT NULL DEFAULT '',
    amr TEXT[] NOT NULL DEFAULT '{}',
    aal SMALLINT NOT NULL DEFAULT 1 CHECK (aal IN (1, 2)),
    auth_time TIMESTAMPTZ NOT NULL,
    refresh_seed_encrypted BYTEA NOT NULL,
    refresh_counter INT NOT NULL DEFAULT 0,
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    refreshed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoke_cause TEXT CHECK (revoke_cause IN ('sign_out', 'user', 'admin', 'password_changed', 'user_blocked', 'logout', 'reuse_detected', 'key_forgotten', 'secret_key')),
    CHECK ((revoked_at IS NULL) = (revoke_cause IS NULL))
);
CREATE INDEX session_end_user ON session (end_user_id, id DESC);
CREATE INDEX session_browser ON session (browser_session_id) WHERE browser_session_id IS NOT NULL;
CREATE INDEX session_expires ON session (expires_at);

CREATE TABLE flow (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    intent TEXT NOT NULL CHECK (intent IN ('sign_in', 'reauthenticate', 'verify_email', 'reset_password', 'link_identity', 'change_email')),
    surface TEXT NOT NULL CHECK (surface IN ('api', 'hosted', 'dashboard')),
    state TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'completed', 'failed', 'expired', 'cancelled')),
    step TEXT NOT NULL CHECK (step IN ('identify', 'first_factor', 'confirm_email', 'second_factor', 'enroll', 'new_password', 'done')),
    -- SHA-256 of the HttpOnly binding cookie for the hosted and dashboard surfaces. NULL for api,
    -- whose flow token is a keyring MAC over the ID.
    browser_hash BYTEA,
    api_key_id UUID REFERENCES api_key (id) ON DELETE SET NULL,
    email TEXT NOT NULL DEFAULT '',
    user_id UUID REFERENCES end_user (id) ON DELETE CASCADE,
    session_id UUID REFERENCES session (id) ON DELETE CASCADE,
    browser_session_id UUID REFERENCES browser_session (id) ON DELETE CASCADE,
    -- Identification failed silently: every proof fails as a wrong one would.
    inert BOOLEAN NOT NULL DEFAULT FALSE,
    user_created BOOLEAN NOT NULL DEFAULT FALSE,
    required_aal SMALLINT NOT NULL DEFAULT 1 CHECK (required_aal IN (1, 2)),
    amr TEXT[] NOT NULL DEFAULT '{}',
    aal SMALLINT NOT NULL DEFAULT 0 CHECK (aal IN (0, 1, 2)),
    first_factor TEXT CHECK (first_factor IN ('email_code', 'email_link', 'password', 'passkey', 'social')),
    second_factor TEXT CHECK (second_factor IN ('totp', 'recovery_code', 'passkey')),
    password_change_reason TEXT CHECK (password_change_reason IN ('reset', 'sign_up', 'required', 'breached')),
    skip_session BOOLEAN NOT NULL DEFAULT FALSE,
    -- The client renders the optional ENROLL offer (CreateFlowRequest.offer_enrollment).
    offer_enrollment BOOLEAN NOT NULL DEFAULT FALSE,
    -- The open WebAuthn challenge, single use, cleared when an assertion or registration is checked.
    passkey_challenge BYTEA,
    passkey_ceremony TEXT CHECK (passkey_ceremony IN ('get', 'create')),
    social_provider_id UUID REFERENCES social_provider (id) ON DELETE CASCADE,
    upstream_state_hash BYTEA UNIQUE,
    -- The PKCE verifier and nonce for the provider (`upstream-flow`).
    upstream_secret_sealed BYTEA,
    upstream_return_uri TEXT NOT NULL DEFAULT '',
    -- SHA-256 of the one-time `flow_result` the callback put in the return URI.
    upstream_result_hash BYTEA,
    -- {provider_id, subject, email, email_verified}: held from the callback until applied.
    upstream_identity JSONB,
    redirect_uri TEXT NOT NULL DEFAULT '',
    locale TEXT NOT NULL DEFAULT 'en',
    captcha_passed_at TIMESTAMPTZ,
    -- An emailed link approved this flow from another browser, which must confirm before it continues.
    approved_elsewhere BOOLEAN NOT NULL DEFAULT FALSE,
    failed_attempts INT NOT NULL DEFAULT 0,
    max_failed_attempts INT NOT NULL DEFAULT 10,
    request_id TEXT,
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    -- When the browser that started the flow took its result: at DONE, or later by `collect`.
    collected_at TIMESTAMPTZ,
    CHECK ((surface = 'api') = (browser_hash IS NULL)),
    UNIQUE (project_id, request_id)
);
CREATE INDEX flow_expires ON flow (expires_at);
-- One open change of address per user.
CREATE UNIQUE INDEX flow_change_email ON flow (user_id) WHERE intent = 'change_email' AND state = 'active';

-- The email factor: one proof of an address within a flow. A resend supersedes the previous one.
CREATE TABLE challenge (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    flow_id UUID NOT NULL REFERENCES flow (id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('sign_in', 'sign_up', 'verify_email', 'reset_password', 'reauthenticate', 'confirm_link')),
    preset TEXT NOT NULL CHECK (preset IN ('code_and_link', 'code_only', 'link_only')),
    delivery TEXT NOT NULL CHECK (delivery IN ('email', 'returned')),
    code_hash BYTEA,
    link_token_hash BYTEA UNIQUE,
    redirect_uri TEXT NOT NULL DEFAULT '',
    locale TEXT NOT NULL DEFAULT 'en',
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL,
    inert BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    superseded_at TIMESTAMPTZ,
    verified_at TIMESTAMPTZ,
    verified_by TEXT CHECK (verified_by IN ('code', 'link')),
    failed_at TIMESTAMPTZ
);
CREATE INDEX challenge_flow ON challenge (flow_id, id DESC);
CREATE INDEX challenge_project_email ON challenge (project_id, email, created_at DESC);
CREATE INDEX challenge_expires ON challenge (expires_at);

CREATE TABLE oidc_login (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    oidc_client_id UUID NOT NULL REFERENCES oidc_client (id) ON DELETE CASCADE,
    redirect_uri TEXT NOT NULL,
    scope TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT '',
    nonce TEXT NOT NULL DEFAULT '',
    code_challenge TEXT NOT NULL DEFAULT '',
    response_mode TEXT NOT NULL DEFAULT 'query' CHECK (response_mode IN ('query', 'form_post')),
    prompt TEXT NOT NULL DEFAULT '',
    max_age INT,
    acr_values TEXT NOT NULL DEFAULT '',
    login_hint TEXT NOT NULL DEFAULT '',
    ui_locales TEXT NOT NULL DEFAULT '',
    browser_hash BYTEA NOT NULL,
    -- NULL when a live browser session satisfied the request without the hosted page.
    flow_id UUID REFERENCES flow (id) ON DELETE SET NULL,
    browser_session_id UUID REFERENCES browser_session (id) ON DELETE CASCADE,
    end_user_id UUID REFERENCES end_user (id) ON DELETE CASCADE,
    -- The session the code was exchanged for, revoked if the code is presented again.
    session_id UUID REFERENCES session (id) ON DELETE SET NULL,
    denied_reason TEXT NOT NULL DEFAULT '',
    code_hash BYTEA UNIQUE,
    code_expires_at TIMESTAMPTZ,
    code_consumed_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX oidc_login_expires ON oidc_login (expires_at);
CREATE INDEX oidc_login_flow ON oidc_login (flow_id) WHERE flow_id IS NOT NULL;

-- An RP-initiated logout awaiting confirmation (no valid id_token_hint), 10 minutes.
CREATE TABLE oidc_logout (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    oidc_client_id UUID REFERENCES oidc_client (id) ON DELETE CASCADE,
    post_logout_redirect_uri TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT '',
    ui_locales TEXT NOT NULL DEFAULT '',
    browser_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ
);
CREATE INDEX oidc_logout_expires ON oidc_logout (expires_at);

CREATE TABLE password_credential (
    user_id UUID PRIMARY KEY REFERENCES end_user (id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    -- The PHC or modular-crypt string (Firebase's parameters folded in), sealed (`password-hash`).
    hash_sealed BYTEA NOT NULL,
    algorithm TEXT NOT NULL CHECK (algorithm IN ('argon2id', 'argon2i', 'bcrypt', 'scrypt', 'pbkdf2_sha256', 'pbkdf2_sha512', 'firebase_scrypt')),
    -- TRUE for EmailAuthn's own hash, of the password's NFKC form; FALSE for an import, of the password as typed.
    normalized BOOLEAN NOT NULL,
    change_required BOOLEAN NOT NULL DEFAULT FALSE,
    breached_at TIMESTAMPTZ,
    breach_checked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- Failed proofs by subject: `email:{address}` for passwords (keyed by address so a lock never reveals
-- which addresses share a user), `user:{uuid}` for second factors. Deleted on success.
CREATE TABLE credential_throttle (
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    subject TEXT NOT NULL,
    factor TEXT NOT NULL CHECK (factor IN ('password', 'totp', 'recovery_code')),
    failures INT NOT NULL DEFAULT 0,
    locked_until TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (project_id, subject, factor)
);
CREATE INDEX credential_throttle_updated ON credential_throttle (updated_at);

CREATE TABLE totp_factor (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    secret_sealed BYTEA NOT NULL,
    confirmed_at TIMESTAMPTZ,
    last_used_step BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    CHECK ((confirmed_at IS NULL) = (expires_at IS NOT NULL))
);
CREATE UNIQUE INDEX totp_factor_confirmed ON totp_factor (user_id) WHERE confirmed_at IS NOT NULL;
CREATE UNIQUE INDEX totp_factor_pending ON totp_factor (user_id) WHERE confirmed_at IS NULL;
CREATE INDEX totp_factor_expires ON totp_factor (expires_at) WHERE expires_at IS NOT NULL;

CREATE TABLE recovery_code (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    -- SHA-256(user ID ‖ normalized code); each code holds 80 random bits.
    code_hash BYTEA NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (user_id, code_hash)
);

CREATE TABLE passkey (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    rp_id TEXT NOT NULL,
    credential_id BYTEA NOT NULL CHECK (octet_length(credential_id) BETWEEN 16 AND 1023),
    -- COSE_Key.
    public_key BYTEA NOT NULL,
    -- COSE algorithm: -7 ES256, -8 EdDSA, -257 RS256.
    algorithm INT NOT NULL CHECK (algorithm IN (-7, -8, -257)),
    sign_count BIGINT NOT NULL DEFAULT 0,
    aaguid UUID,
    transports TEXT[] NOT NULL DEFAULT '{}',
    backup_eligible BOOLEAN NOT NULL,
    backed_up BOOLEAN NOT NULL,
    display_name TEXT NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 64),
    created_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    UNIQUE (project_id, credential_id)
);
CREATE INDEX passkey_user ON passkey (user_id);

-- A self-service registration ceremony outside a flow, five minutes.
CREATE TABLE passkey_registration (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    challenge BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX passkey_registration_expires ON passkey_registration (expires_at);

CREATE TABLE social_identity (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    social_provider_id UUID NOT NULL REFERENCES social_provider (id) ON DELETE CASCADE,
    -- `sub`; GitHub and Discord the numeric ID; Microsoft `{tid}:{oid}`.
    subject TEXT NOT NULL,
    -- The address the provider gave at the last sign-in, and whether it said it was verified.
    email TEXT NOT NULL DEFAULT '',
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    UNIQUE (social_provider_id, subject),
    UNIQUE (social_provider_id, user_id)
);
CREATE INDEX social_identity_user ON social_identity (user_id);

CREATE TABLE known_device (
    user_id UUID NOT NULL REFERENCES end_user (id) ON DELETE CASCADE,
    -- SHA-256(project ID ‖ User-Agent).
    device_hash BYTEA NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, device_hash)
);
CREATE INDEX known_device_last_seen ON known_device (last_seen_at);

-- One log for what end users, callers, and admins did. No foreign keys: a row outlives its project,
-- user, actor, and target, which it names in text. project_id NULL is instance scope, which includes
-- every event of the system project (dashboard accounts).
CREATE TABLE security_event (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID,
    type TEXT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'failure')),
    reason TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL CHECK (source IN ('api', 'hosted', 'dashboard', 'admin_api', 'mcp', 'oidc', 'system')),
    actor_kind TEXT NOT NULL CHECK (actor_kind IN ('user', 'account', 'api_key', 'personal_token', 'bootstrap_token', 'system', 'anonymous')),
    actor_id UUID,
    actor_label TEXT NOT NULL DEFAULT '',
    agent TEXT NOT NULL DEFAULT '',
    target_type TEXT NOT NULL DEFAULT '',
    target_id UUID,
    target_label TEXT NOT NULL DEFAULT '',
    target_resource TEXT NOT NULL DEFAULT '',
    user_id UUID,
    email TEXT NOT NULL DEFAULT '',
    session_id UUID,
    flow_id UUID,
    oidc_client_id TEXT NOT NULL DEFAULT '',
    ip_address INET,
    user_agent TEXT NOT NULL DEFAULT '',
    request_id TEXT NOT NULL DEFAULT '',
    detail JSONB NOT NULL DEFAULT '{}' CHECK (octet_length(detail::TEXT) <= 8192),
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX security_event_project ON security_event (project_id, id DESC);
CREATE INDEX security_event_project_type ON security_event (project_id, type, id DESC);
CREATE INDEX security_event_user ON security_event (user_id, id DESC) WHERE user_id IS NOT NULL;
CREATE INDEX security_event_email ON security_event (project_id, email, id DESC) WHERE email <> '';
CREATE INDEX security_event_ip ON security_event (ip_address, id DESC) WHERE ip_address IS NOT NULL;
CREATE INDEX security_event_created ON security_event (created_at);

CREATE TABLE email_message (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    challenge_id UUID REFERENCES challenge (id) ON DELETE SET NULL,
    end_user_id UUID REFERENCES end_user (id) ON DELETE CASCADE,
    to_address TEXT NOT NULL,
    subject TEXT NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('sign_in', 'sign_up', 'verify_email', 'reset_password', 'reauthenticate', 'confirm_link', 'invitation', 'security_notice')),
    preset TEXT NOT NULL,
    locale TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('captured', 'pending', 'sent', 'delivered', 'bounced', 'complained', 'failed')),
    provider_kind TEXT NOT NULL DEFAULT '',
    provider_message_id TEXT NOT NULL DEFAULT '',
    status_detail TEXT NOT NULL DEFAULT '',
    html TEXT,
    text_body TEXT,
    code TEXT,
    link TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX email_message_project ON email_message (project_id, id DESC);
CREATE INDEX email_message_provider ON email_message (provider_message_id) WHERE provider_message_id <> '';
CREATE INDEX email_message_created ON email_message (created_at);

CREATE TABLE suppression (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    email TEXT NOT NULL CHECK (email = LOWER(email)),
    reason TEXT NOT NULL CHECK (reason IN ('bounce', 'complaint', 'manual')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, email)
);

CREATE TABLE domain_check (
    project_id UUID PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    provider_kind TEXT NOT NULL CHECK (provider_kind IN ('resend', 'ses', 'mailgun', 'sendgrid', 'postmark', 'smtp')),
    findings JSONB NOT NULL,
    dkim_selectors TEXT[] NOT NULL DEFAULT '{}',
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE webhook_endpoint (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID REFERENCES project (id) ON DELETE CASCADE,
    uri TEXT NOT NULL,
    event_types TEXT[] NOT NULL DEFAULT '{}',
    disabled BOOLEAN NOT NULL DEFAULT FALSE,
    secret_encrypted BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX webhook_endpoint_project ON webhook_endpoint (project_id);
CREATE UNIQUE INDEX webhook_endpoint_instance ON webhook_endpoint ((project_id IS NULL)) WHERE project_id IS NULL;

CREATE TABLE webhook_event (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    project_id UUID REFERENCES project (id) ON DELETE CASCADE,
    security_event_id UUID NOT NULL,
    type TEXT NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX webhook_event_created ON webhook_event (created_at);

CREATE TABLE webhook_delivery (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    webhook_endpoint_id UUID NOT NULL REFERENCES webhook_endpoint (id) ON DELETE CASCADE,
    webhook_event_id UUID NOT NULL REFERENCES webhook_event (id) ON DELETE CASCADE,
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'succeeded', 'retrying', 'failed')),
    attempt_count INT NOT NULL DEFAULT 0,
    response_code INT NOT NULL DEFAULT 0,
    response_excerpt TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_attempt_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ
);
CREATE INDEX webhook_delivery_endpoint ON webhook_delivery (webhook_endpoint_id, id DESC);
CREATE INDEX webhook_delivery_due ON webhook_delivery (webhook_endpoint_id, next_attempt_at) WHERE state IN ('pending', 'retrying');

CREATE TABLE rate_window (
    project_id UUID NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    window_start TIMESTAMPTZ NOT NULL,
    count INT NOT NULL,
    PRIMARY KEY (project_id, key, window_start)
);
CREATE INDEX rate_window_start ON rate_window (window_start);

CREATE TABLE oauth_authorization (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    client_id TEXT NOT NULL,
    client_name TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    scope TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT '',
    code_challenge TEXT NOT NULL,
    auth_method TEXT NOT NULL CHECK (auth_method IN ('none', 'private_key_jwt')),
    account_id UUID REFERENCES account (id) ON DELETE CASCADE,
    granted_scope TEXT NOT NULL DEFAULT '',
    code_hash BYTEA UNIQUE,
    code_expires_at TIMESTAMPTZ,
    code_consumed_at TIMESTAMPTZ,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX oauth_authorization_expires ON oauth_authorization (expires_at);

CREATE TABLE oauth_connection (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    account_id UUID NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    client_id TEXT NOT NULL,
    client_name TEXT NOT NULL,
    auth_method TEXT NOT NULL CHECK (auth_method IN ('none', 'private_key_jwt')),
    scope TEXT NOT NULL,
    seed_encrypted BYTEA NOT NULL,
    refresh_counter INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    refreshed_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX oauth_connection_account ON oauth_connection (account_id, id DESC);
CREATE INDEX oauth_connection_expires ON oauth_connection (expires_at);

CREATE TABLE oauth_assertion (
    client_id TEXT NOT NULL,
    jti TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (client_id, jti)
);
CREATE INDEX oauth_assertion_expires ON oauth_assertion (expires_at);

CREATE TABLE personal_access_token (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    account_id UUID NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    display_name TEXT NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 100),
    prefix TEXT NOT NULL,
    secret_hash BYTEA NOT NULL UNIQUE,
    read_only BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX personal_access_token_account ON personal_access_token (account_id, id DESC);

-- A management API create that carried a `request_id` (AIP-155): a retry with the same caller, method,
-- and ID gets the first response back, sealed because it may hold a secret shown once. Kept a day.
CREATE TABLE create_request (
    caller TEXT NOT NULL,
    method TEXT NOT NULL,
    request_id TEXT NOT NULL CHECK (char_length(request_id) BETWEEN 1 AND 128),
    request_hash BYTEA NOT NULL,
    response_sealed BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (caller, method, request_id)
);
CREATE INDEX create_request_created ON create_request (created_at);

-- What the last boot saw: `license_fingerprint`, `config_fingerprint`, `version`. A boot that sees a
-- different value writes license.changed, instance.config_changed, or instance.started with both versions.
CREATE TABLE instance_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
