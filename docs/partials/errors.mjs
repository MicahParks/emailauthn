export const httpStatus = {
  invalid_argument: 400,
  failed_precondition: 400,
  unauthenticated: 401,
  permission_denied: 403,
  not_found: 404,
  already_exists: 409,
  resource_exhausted: 429,
  internal: 500,
  unavailable: 503,
};

export const productPackages = [
  "internal/identity",
  "internal/abuse",
  "internal/rpc/product",
  "internal/page",
  "internal/credential/password",
  "internal/credential/totp",
  "internal/credential/webauthn",
];

export const managementHttpStatus = { ...httpStatus, aborted: 409 };

export const managementPackages = ["internal/rpc/admin"];

export const oauthPackages = ["internal/oidc"];

export const hostedPackages = ["internal/oidc", "internal/rpc/hosted"];

export const oauthErrors = [
  "invalid_request",
  "invalid_client",
  "invalid_grant",
  "unauthorized_client",
  "unsupported_response_type",
  "invalid_scope",
  "login_required",
  "interaction_required",
  "access_denied",
];

export const errorNotes = {
  API_KEY_INVALID: {
    codes: ["unauthenticated"],
    when: "The `Authorization` header is missing or is not `Bearer` followed by a credential, or it names an `ea_sk_…` or `ea_pk_…` key that does not exist, is revoked, or is expired.",
  },
  SECRET_KEY_REQUIRED: {
    codes: ["permission_denied"],
    when: "A publishable key or a user's access token called a method it may not call; a publishable key asked `CreateFlow` or `AdvanceFlow` for `EMAIL_DELIVERY_RETURNED`, `skipSession`, `requestId`, or a named user or session, or revoked a session by `name`; or a user's access token changed a `UpdateUser` field other than `displayName`.",
  },
  ORIGIN_NOT_ALLOWED: {
    codes: ["permission_denied"],
    when: "A request made with a publishable key or a user's access token carried an `Origin` header that is not one of the project's allowed origins.",
  },
  REDIRECT_URI_NOT_ALLOWED: {
    codes: ["failed_precondition"],
    when: "`sendEmail.redirectUri` is not registered on the project exactly as sent, or a link-only email was asked for while the project has no redirect URI.",
  },
  CAPTCHA_REQUIRED: {
    codes: ["failed_precondition"],
    when: "The project requires a CAPTCHA for publishable keys, the flow has not passed one, and the call that would send its email carried no `captchaToken`.",
  },
  CAPTCHA_FAILED: {
    codes: ["failed_precondition"],
    when: "The CAPTCHA provider did not accept `captchaToken`.",
  },
  RATE_LIMITED: {
    codes: ["resource_exhausted"],
    when: "An email would go over the project's hourly limit for the address or for the IP address, and `retryDelay` runs to the top of the hour; a flow was asked to send again within 30 seconds of its last email, and `retryDelay` runs to `emailChallenge.resendTime`; or the IP address passed the project's hourly limit of failed codes and passwords, and `retryDelay` runs to the top of the hour.",
  },
  EMAIL_NOT_ALLOWED: {
    codes: ["failed_precondition"],
    when: "The project's abuse rules refuse the address's domain: it is not on the allowlist, it is on the blocklist, or it is a disposable domain and those are blocked.",
  },
  EMAIL_SUPPRESSED: {
    codes: ["failed_precondition"],
    when: "Secret key only. The address is on the project's suppression list after a bounce, a complaint, or a manual entry. Any other caller gets an inert flow instead.",
  },
  EMAIL_INVALID: {
    codes: ["invalid_argument"],
    when: "The value is not one well-formed email address with a dotted domain.",
  },
  SIGN_UPS_DISABLED: {
    codes: ["failed_precondition"],
    when: "Secret key only. No user has this address and the project has sign-ups disabled. Any other caller gets an inert flow instead.",
  },
  USER_BLOCKED: {
    codes: ["permission_denied"],
    when: "The user is blocked. Returned by `CreateFlow` to a secret key (any other caller gets an inert flow), by `AdvanceFlow` to any caller once the flow has passed a first factor, and when a passkey is registered for a blocked user. Blocking revokes the user's sessions, so a call with their access or refresh token fails with `SESSION_REVOKED`.",
  },
  CHALLENGE_EXPIRED: {
    codes: ["failed_precondition"],
    when: "The flow's current email is past its `expireTime`, or a newer email replaced it. Send a new one with `sendEmail`.",
  },
  CHALLENGE_ALREADY_VERIFIED: {
    codes: ["failed_precondition"],
    when: "The email's code or link was already used. One email's code and link are spent together.",
  },
  CHALLENGE_FAILED: {
    codes: ["failed_precondition"],
    when: "Every attempt on the flow's current email was spent on wrong codes, including the attempt that spent the last one. Send a new email.",
  },
  CODE_INCORRECT: {
    codes: ["invalid_argument"],
    when: "The code is wrong and attempts remain; the message says how many. Every code is wrong for an inert flow.",
  },
  LINK_TOKEN_INVALID: {
    codes: ["not_found", "failed_precondition"],
    when: "`not_found`: `linkToken` matches no email in the caller's project, or belongs to an inert flow. `failed_precondition`: the link of a `REAUTHENTICATE`, `VERIFY_EMAIL`, or `CHANGE_EMAIL` flow was approved from another browser; those complete only where they started.",
  },
  REFRESH_TOKEN_INVALID: {
    codes: ["unauthenticated"],
    when: "The refresh token is malformed, belongs to another project, or its session no longer exists. `RefreshSession` also returns it for an OpenID Connect client's session, which only that client refreshes, at the token endpoint.",
  },
  REFRESH_TOKEN_REUSED: {
    codes: ["unauthenticated"],
    when: "A refresh token that was already replaced was presented outside the 10-second grace. The session is revoked.",
  },
  SESSION_REVOKED: {
    codes: ["unauthenticated"],
    when: "The session was revoked. Returned by `RefreshSession`, `AuthenticateSession`, and every call made with the session's access token.",
  },
  SESSION_EXPIRED: {
    codes: ["unauthenticated"],
    when: "The session passed its lifetime, or its idle lifetime without a refresh. Returned by `RefreshSession`, `AuthenticateSession`, and every call made with the session's access token.",
  },
  ACCESS_TOKEN_INVALID: {
    codes: ["unauthenticated"],
    when: "An access token sent to `AuthenticateSession`, or as a call's credential, could not be verified: it is malformed, expired, signed by an unpublished key, issued by another project, or names a session that does not exist. Also returned when the credential is an access token issued to an OpenID Connect client, which never acts as the user on the product API.",
  },
  EMAIL_PROVIDER_NOT_CONFIGURED: {
    codes: ["failed_precondition"],
    managementApi: true,
    when: "Management API only: the project has no email provider to check the sending domain of, or its provider credentials were sealed by an encryption key the instance no longer has. The product API never returns it: a project with no email provider captures its email instead of sending it.",
  },
  EMAIL_SEND_FAILED: {
    codes: ["unavailable"],
    when: "The email provider refused the message or could not be reached. Returned to a secret key only, with the provider's own words in the message; a publishable key's call succeeds.",
  },
  NOT_FOUND: {
    codes: ["not_found"],
    when: "The named flow, session, user, or address does not exist in the caller's project, or a `RESET_PASSWORD` flow started with a secret key named an address no user has. Any other caller gets an inert flow for that address.",
  },
  ALREADY_EXISTS: {
    codes: ["already_exists"],
    when: "`CreateUser` or `UpdateUser` would give two users the same `externalId`, or `CreateGroup` or `UpdateGroup` would give two groups the same `displayName`.",
  },
  INVALID_ARGUMENT: {
    codes: ["invalid_argument"],
    when: "A field is missing, malformed, or out of range. The message names it.",
  },
  PERMISSION_DENIED: {
    codes: ["permission_denied"],
    when: "A user's access token asked `CreateFlow` for a `SIGN_IN` or `RESET_PASSWORD` flow; it starts only `REAUTHENTICATE`, `VERIFY_EMAIL`, `CHANGE_EMAIL`, and `LINK_IDENTITY`. In the dashboard, the member's role does not allow the action.",
  },
  UNAUTHENTICATED: {
    codes: ["unauthenticated"],
    managementApi: true,
    when: "Management API only: the request carries no valid dashboard session or token. A token that is present but not valid is `TOKEN_INVALID`. The product API returns `API_KEY_INVALID` or `ACCESS_TOKEN_INVALID`.",
  },
  FLOW_TOKEN_INVALID: {
    codes: ["unauthenticated"],
    when: "The flow does not exist in the caller's project, or `flowToken` is missing or belongs to another flow. A secret key may leave the token out.",
  },
  FLOW_EXPIRED: {
    codes: ["failed_precondition"],
    when: "The flow passed its `expireTime`, 30 minutes after it was created, or was cancelled. Start a new flow.",
  },
  FLOW_COMPLETED: {
    codes: ["failed_precondition"],
    when: "The flow already completed, or its result was already taken with `collect`. A result is returned once.",
  },
  FLOW_FAILED: {
    codes: ["failed_precondition"],
    when: "The flow failed after 10 failed submissions, such as wrong codes. Start a new flow.",
  },
  FLOW_STEP_INVALID: {
    codes: ["failed_precondition"],
    when: "The input does not fit the flow's current step, or `collect` was sent to a flow that is not done. The message names the step.",
  },
  FACTOR_NOT_ENABLED: {
    codes: ["failed_precondition"],
    when: "The project's sign-in policy does not enable the method the request needs, such as a `RESET_PASSWORD` flow without password sign-in. The message names the method.",
  },
  PASSWORD_INCORRECT: {
    codes: ["invalid_argument"],
    when: "The password is wrong. A sign-in answers the same when the address has no user or no password, so it reveals neither.",
  },
  PASSWORD_TOO_WEAK: {
    codes: ["invalid_argument"],
    when: "A new password breaks the project's password rules. `ErrorInfo.metadata.rule` names the rule: `min_length`, `max_length`, `character`, `common`, `repetitive`, or `context` (built from the project's or the user's own names).",
  },
  PASSWORD_BREACHED: {
    codes: ["invalid_argument"],
    when: "A new password appears in a known breach. Only when the project turns the breach check on.",
  },
  PASSWORD_NOT_SET: {
    codes: ["failed_precondition"],
    when: "The user has no password: `RequireUserPasswordChange`, or `ChangePassword` with a `currentPassword`.",
  },
  PASSWORD_HASH_UNSUPPORTED: {
    codes: ["invalid_argument"],
    when: "An imported password hash is not in an accepted algorithm or encoding, or its parameters are past the accepted bounds.",
  },
  TOO_MANY_ATTEMPTS: {
    codes: ["resource_exhausted"],
    when: "A failed-attempt throttle holds this factor. `RetryInfo` gives the wait, and is absent at the hard limit.",
  },
  TOTP_INCORRECT: {
    codes: ["invalid_argument"],
    when: "The authenticator code is wrong.",
  },
  TOTP_NOT_ENROLLED: {
    codes: ["failed_precondition"],
    when: "The user has no authenticator app.",
  },
  TOTP_ENROLLMENT_EXPIRED: {
    codes: ["failed_precondition"],
    when: "The authenticator enrollment passed its ten minutes before it was confirmed. Begin again.",
  },
  RECOVERY_CODE_INCORRECT: {
    codes: ["invalid_argument"],
    when: "The recovery code is wrong or was already used.",
  },
  PASSKEY_INVALID: {
    codes: ["invalid_argument"],
    when: "The passkey assertion did not verify.",
  },
  PASSKEY_REGISTRATION_INVALID: {
    codes: ["invalid_argument"],
    when: "The passkey registration did not verify, or its registration expired.",
  },
  PASSKEY_ALREADY_REGISTERED: {
    codes: ["already_exists"],
    when: "The credential is already registered.",
  },
  PASSKEY_ORIGIN_NOT_ALLOWED: {
    codes: ["permission_denied"],
    when: "The passkey ceremony ran on an origin the project does not allow.",
  },
  PASSKEY_RP_ID_INVALID: {
    codes: ["invalid_argument"],
    managementApi: true,
    when: "The relying party ID is not a registrable suffix of the instance's host or of an allowed origin.",
  },
  PASSKEY_RP_ID_IN_USE: {
    codes: ["failed_precondition"],
    managementApi: true,
    when: "Passkeys are registered under the current relying party ID, and the change would stop them working.",
  },
  SOCIAL_PROVIDER_ERROR: {
    codes: ["failed_precondition"],
    when: "The social provider refused the sign-in, the person cancelled it, or the provider's answer did not verify. Metadata `provider` names the provider and `provider_error` its OAuth error code (`access_denied`), `temporarily_unavailable`, or `invalid_response`. No attempt is spent; start again with `startSocial`.",
  },
  SOCIAL_STATE_INVALID: {
    codes: [],
    reserved: true,
    when: "The social sign-in's state does not match the flow.",
  },
  SOCIAL_RESULT_INVALID: {
    codes: ["invalid_argument"],
    when: "`socialResult` is not the `flow_result` this flow's return URI received, or it was already used. Nothing is spent.",
  },
  SOCIAL_EMAIL_MISSING: {
    codes: ["failed_precondition"],
    when: "The social provider gave no address, or one that is not an email address, for an account not yet linked.",
  },
  SOCIAL_IDENTITY_IN_USE: {
    codes: ["already_exists", "failed_precondition"],
    when: "A `LINK_IDENTITY` flow named a social account another user has linked, or the user already has an account linked at that provider (already_exists). On the management API's `DeleteSocialProvider`, users still have accounts linked through the provider and `force` is not set; metadata `linked_identity_count` (failed_precondition).",
  },
  SOCIAL_ISSUER_INVALID: {
    codes: ["invalid_argument"],
    managementApi: true,
    when: "Creating, updating, or testing an OpenID Connect or GitLab social provider: the issuer's discovery document could not be fetched or does not name the issuer, or the issuer is at a private address and `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS` is off.",
  },
  EMAIL_ALREADY_IN_USE: {
    codes: ["already_exists"],
    when: "Another user already has the address, or this user already has it: `CreateUser`, `CreateUserEmail`, `ChangeUserEmail`, or a `VERIFY_EMAIL` or `CHANGE_EMAIL` flow started with a secret key. Any other caller gets an inert flow for another user's address.",
  },
  ONE_EMAIL_PER_USER: {
    codes: ["failed_precondition"],
    when: "The project's sign-in policy holds each user to one address, and the call would give one a second: `CreateUserEmail`, a `VERIFY_EMAIL` flow for a new address, or an imported user with several. Change the address instead, with a `CHANGE_EMAIL` flow or `ChangeUserEmail`. Also turning `oneEmailPerUser` on, or resetting the policy, while users have several: the metadata's `users` counts them.",
  },
  PRIMARY_EMAIL_REQUIRED: {
    codes: ["failed_precondition"],
    when: "`DeleteUserEmail` named the user's primary address. Change it, or make another address primary first.",
  },
  LAST_SIGN_IN_METHOD: {
    codes: ["failed_precondition"],
    when: "Removing the credential would leave the user no way to sign in under the project's sign-in policy. A secret key may pass `force` to remove it anyway.",
  },
  REAUTHENTICATION_REQUIRED: {
    codes: ["failed_precondition"],
    when: "The call needs a recent sign-in and the access token's session last authenticated before the project's reauthentication window. Run a `REAUTHENTICATE` flow, then retry.",
  },
  LIMIT_REACHED: {
    codes: ["resource_exhausted"],
    when: "A fixed cap was reached: 10 addresses per user, 20 passkeys per user, 3 open `VERIFY_EMAIL` flows per user, 25 groups per user, or 1,000 groups per project; on the management API, 2 secrets per OpenID Connect client; in the dashboard, 20 personal access tokens per account. The message names it; except for `VERIFY_EMAIL` flows, the metadata's `limit` and `max` do too.",
  },
  CUSTOM_CLAIM_RESERVED: {
    codes: [],
    reserved: true,
    when: "`customClaims` uses a key the tokens reserve.",
  },
  GROUP_IN_USE: {
    codes: ["failed_precondition"],
    when: "`DeleteGroup` named a group that an OpenID Connect client lists in its allowed groups. The metadata's `oidc_clients` names those clients, comma-separated; remove the group from them first.",
  },
  TOKEN_INVALID: {
    codes: ["unauthenticated"],
    managementApi: true,
    when: "Management API only: the `Authorization` header names a personal access token or bootstrap token that does not exist, is revoked, or is expired, or a bootstrap token when the instance has no `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`.",
  },
  TOKEN_READ_ONLY: {
    codes: ["permission_denied"],
    managementApi: true,
    when: "Management API only: a read-only personal access token called a method that changes something. Create a token without read-only to make changes.",
  },
  INVITATION_URI_NOT_ALLOWED: {
    codes: ["invalid_argument"],
    when: "`invitationUri` does not share an origin with a redirect URI or an allowed origin of the project, or a redirect URI of one of its OpenID Connect clients.",
  },
  OIDC_CLIENT_UNKNOWN: {
    codes: [],
    oauth: ["error page"],
    when: "At `/authorize` or `/logout`, `client_id` names no OpenID Connect client of the project. The browser sees an error page with status 400 and is not redirected, since no redirect URI can be trusted.",
  },
  OIDC_REDIRECT_URI_MISMATCH: {
    codes: [],
    oauth: ["error page", "invalid_grant"],
    when: "At `/authorize`, `redirect_uri` is not registered on the client exactly as sent: an error page with status 400, with no redirect. At the token endpoint, `redirect_uri` differs from the authorization request's: `invalid_grant`.",
  },
  OIDC_RESPONSE_TYPE_UNSUPPORTED: {
    codes: [],
    oauth: ["invalid_request", "unsupported_response_type"],
    when: "`response_type` is missing (`invalid_request`) or is not `code` (`unsupported_response_type`).",
  },
  OIDC_RESPONSE_MODE_UNSUPPORTED: {
    codes: [],
    oauth: ["invalid_request"],
    when: "`response_mode` is neither `query` nor `form_post`.",
  },
  OIDC_SCOPE_INVALID: {
    codes: [],
    oauth: ["invalid_scope"],
    when: "`scope` does not include `openid`.",
  },
  OIDC_PKCE_REQUIRED: {
    codes: [],
    oauth: ["invalid_request"],
    when: "A public client sent no `code_challenge`, or `code_challenge_method` is not `S256`.",
  },
  OIDC_PKCE_VERIFIER_MISMATCH: {
    codes: [],
    oauth: ["invalid_grant"],
    when: "At the token endpoint, `code_verifier` does not match the authorization request's `code_challenge`, or was sent for a request that had none.",
  },
  OIDC_CODE_INVALID: {
    codes: [],
    oauth: ["invalid_grant"],
    when: "At the token endpoint, the authorization code is unknown, expired, or already used, or the user was deleted or signed out before it was exchanged. Exchanging a used code again also revokes the session it created.",
  },
  OIDC_CLIENT_AUTH_FAILED: {
    codes: [],
    oauth: ["invalid_client"],
    when: "At the token, revocation, or introspection endpoint, the client is unknown, its secret is wrong or missing, a public client sent a secret, or the request mixed HTTP Basic credentials with a `client_secret` in the body. The status is 401.",
  },
  OIDC_GRANT_CLIENT_MISMATCH: {
    codes: [],
    oauth: ["invalid_grant"],
    when: "The authorization code was issued to another client.",
  },
  OIDC_LOGIN_REQUIRED: {
    codes: [],
    oauth: ["login_required", "interaction_required"],
    when: "`prompt=none` was asked for and the browser has no single sign-on session that satisfies the request, or the client always reauthenticates: `login_required`. A public client redirecting to a custom scheme or a loopback address, whose user must confirm the session on the hosted page, receives `interaction_required`.",
  },
  OIDC_ACCESS_DENIED: {
    codes: [],
    oauth: ["access_denied", "invalid_grant"],
    when: "The user is not in any group the client admits. At `/authorize` the client receives `access_denied`; refreshing a token for such a user is `invalid_grant`.",
  },
  OIDC_POST_LOGOUT_URI_MISMATCH: {
    codes: [],
    oauth: ["error page"],
    when: "At `/logout`, `post_logout_redirect_uri` is not registered on the client exactly as sent, or no client was named. The browser sees an error page with status 400.",
  },
  OIDC_ID_TOKEN_HINT_INVALID: {
    codes: [],
    oauth: ["error page"],
    when: "At `/logout`, `client_id` names a different client from the one `id_token_hint` was issued to, or the hint is not an ID token this project issued and comes with `post_logout_redirect_uri` and no `client_id`. The browser sees an error page with status 400. Any other hint that does not verify is ignored.",
  },
  OIDC_INTROSPECTION_NOT_ALLOWED: {
    codes: [],
    oauth: ["unauthorized_client"],
    when: "At the introspection endpoint, the client is public or does not have introspection allowed. The status is 403.",
  },
  LAST_OWNER: {
    codes: ["failed_precondition"],
    managementApi: true,
    when: "Management API only: the change would leave a project with no owner, or deleting an account would leave the instance with no instance admin. Make another member an owner, or another account an instance admin, first. When deleting an account that is a project's only owner, the metadata's `projects` names those projects, comma-separated.",
  },
  ETAG_MISMATCH: {
    codes: ["aborted"],
    managementApi: true,
    when: "Management API only: the resource changed since the `etag` the request carries was read. Get it again, reapply the change, and retry.",
  },
  CONFIRMATION_REQUIRED: {
    codes: ["failed_precondition"],
    when: "`collect` without `confirmed`: another browser approved this sign-in. Ask the person to continue as the flow's `email` in the browser that started it, then send `collect` with `confirmed`. The drop-in components and the hosted sign-in page ask for you.",
  },
};
