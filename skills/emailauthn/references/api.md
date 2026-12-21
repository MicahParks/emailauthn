<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn API summary

The SDKs (Go, TypeScript, Python, Kotlin, Swift, Dart, Rust) wrap these methods; use one where the language has one. Over HTTP, the API is Connect RPC: call `POST {base}/emailauthn.v1.{Service}/{Method}` with `Content-Type: application/json` and `Authorization: Bearer <API key>`; `{base}` is the instance's public URL plus `/api`. JSON field names are lowerCamelCase, enum values are their names, timestamps are RFC 3339 strings, and a FieldMask is a comma-separated string of lowerCamelCase paths. Full reference: https://emailauthn.com/docs/reference.md. OpenAPI 3.1, for tools that import it: `{base}/openapi.json`.

## FlowService

Signs users in, steps them up, verifies addresses, resets passwords, and links identities, one step at a time. Every sign-in method is a factor of this one flow.

### CreateFlow

`POST /emailauthn.v1.FlowService/CreateFlow`. Accepts a secret key, a publishable key, or a user's access token. Starts a flow. Secret or publishable key; a user's access token for REAUTHENTICATE, VERIFY_EMAIL, CHANGE_EMAIL, and LINK_IDENTITY. With a publishable key the response is the same whatever the address. AIP-133.

Request:

- `intent` (FlowIntent, required)
- `email` (string): Identifies at once, as `identify` would. Required for VERIFY_EMAIL, CHANGE_EMAIL (the new address), and RESET_PASSWORD; refused for REAUTHENTICATE and LINK_IDENTITY.
- `sendEmail` (SendEmailInput): Sends the email at once with these options. Without it an email goes at once only when email is the only first factor the policy enables, and always for VERIFY_EMAIL, CHANGE_EMAIL, and RESET_PASSWORD.
- `user` (string): `projects/{project}/users/{user}` for REAUTHENTICATE, VERIFY_EMAIL, CHANGE_EMAIL, and LINK_IDENTITY. Secret key only; an access token implies its own.
- `session` (string): `projects/{project}/users/{user}/sessions/{session}` that REAUTHENTICATE refreshes. Secret key only; an access token implies its own.
- `minAal` (int32): REAUTHENTICATE: 1 or 2. Defaults to the user's highest: 2 when they have a second factor.
- `locale` (string): BCP 47 for emails. Defaults to `en`.
- `captchaToken` (string): The CAPTCHA response when the project requires one. May instead ride on the first AdvanceFlow that sends an email or checks a password.
- `skipSession` (bool): Complete without a session; the result carries only the user. Secret key only.
- `endUserIpAddress` (string): The end user's IP address (a port, as in Go's `r.RemoteAddr`, is ignored) and agent. Secret key only; other callers use the connection's. Without them nothing is recorded or counted per IP.
- `endUserAgent` (string)
- `requestId` (string): A repeated ID returns the first call's flow and token and sends nothing. Secret key only. AIP-155.
- `offerEnrollment` (bool): The client can render an optional ENROLL offer (a passkey after an email sign-in). The components set it; without it the flow offers nothing optional, though a required enrollment still comes.

Response:

- `flow` (Flow)
- `flowToken` (string): Present on every later call for this flow.
- `code` (string): Set only for EMAIL_DELIVERY_RETURNED.
- `link` (string)

### GetFlow

`POST /emailauthn.v1.FlowService/GetFlow`. Accepts a secret key, a publishable key, or a user's access token. Needs the flow token unless the caller has the secret key; never returns tokens. Not NO_SIDE_EFFECTS because the request carries the token. AIP-131.

Request:

- `name` (string, required): `projects/{project}/flows/{flow}`.
- `flowToken` (string)

Response:

- `flow` (Flow)

### AdvanceFlow

`POST /emailauthn.v1.FlowService/AdvanceFlow`. Accepts a secret key, a publishable key, or a user's access token. Submits one input for the current step. AIP-136.

Request:

- `name` (string, required): `projects/{project}/flows/{flow}`.
- `flowToken` (string): Required unless the caller has the secret key.
- `input` (FlowInput, one of action)
- `collect` (CollectInput, one of action)
- `captchaToken` (string)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Response:

- `flow` (Flow)
- `result` (SignInResult): Set when the flow reaches DONE, and on `collect`. Returned once.
- `totpEnrollment` (TotpEnrollment): Set after `begin_totp_enrollment`.
- `recoveryCodes` (list of string): Set once, when the user's first second factor is confirmed. Show them now; they are never returned again.
- `authorizationUri` (string): Set after `start_social`: send the browser here.
- `code` (string): Set only for EMAIL_DELIVERY_RETURNED.
- `link` (string)

### VerifyEmailLink

`POST /emailauthn.v1.FlowService/VerifyEmailLink`. Accepts a secret key, a publishable key, or a user's access token. Verifies a magic link's token. In the browser that started the flow it completes the email factor. In another it spends nothing and returns `approval`, which a second call decides; an approved flow's own browser then takes its result with `collect`. AIP-136.

Request:

- `linkToken` (string, required): The `token` query parameter of the magic link.
- `flowToken` (string): The token of a flow this browser holds, when it holds one. Publishable key.
- `flow` (string): `projects/{project}/flows/{flow}` the backend tracks for this browser. Secret key, instead of `flow_token`.
- `decision` (LinkDecision)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Response:

- `flow` (Flow): This browser's flow, when the link was its own.
- `result` (SignInResult): Set when this browser's flow reached DONE.
- `approval` (LinkApproval): Set when the link belongs to another browser's flow and no decision was given.
- `decided` (bool): The decision was applied to the other browser's flow.

## GroupService

Groups and their group members. Secret key only. Group members are listed with `ListUsers(group)`.

### CreateGroup

`POST /emailauthn.v1.GroupService/CreateGroup`. Accepts a secret key only. AIP-133.

Request:

- `group` (Group, required)
- `requestId` (string): AIP-155.

Response:

- `group` (Group)

### GetGroup

`POST /emailauthn.v1.GroupService/GetGroup`. Accepts a secret key only. AIP-131.

Request:

- `name` (string, required): `projects/{project}/groups/{group}`.

Response:

- `group` (Group)

### ListGroups

`POST /emailauthn.v1.GroupService/ListGroups`. Accepts a secret key only. Ordered by display name. AIP-132.

Request:

- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)

Response:

- `groups` (list of Group)
- `nextPageToken` (string)

### UpdateGroup

`POST /emailauthn.v1.GroupService/UpdateGroup`. Accepts a secret key only. AIP-134.

Request:

- `group` (Group, required)
- `updateMask` (FieldMask, required): Paths among `display_name`, `description`, `auto_join`, `auto_join_domains`.

Response:

- `group` (Group)

### DeleteGroup

`POST /emailauthn.v1.GroupService/DeleteGroup`. Accepts a secret key only. Refused while an OIDC client admits only listed groups and this is one of them. AIP-135.

Request:

- `name` (string, required): `projects/{project}/groups/{group}`.

Response:

- no fields

### AddGroupMembers

`POST /emailauthn.v1.GroupService/AddGroupMembers`. Accepts a secret key only. Adds up to 100 users; already a group member is not an error. AIP-136.

Request:

- `group` (string, required): `projects/{project}/groups/{group}`.
- `users` (list of string, required): `projects/{project}/users/{user}`, 1 to 100.

Response:

- `group` (Group)

### RemoveGroupMembers

`POST /emailauthn.v1.GroupService/RemoveGroupMembers`. Accepts a secret key only. Removes up to 100 users; not a group member is not an error. AIP-136.

Request:

- `group` (string, required): `projects/{project}/groups/{group}`.
- `users` (list of string, required): `projects/{project}/users/{user}`, 1 to 100.

Response:

- `group` (Group)

## PasskeyService

Registers and manages passkeys outside a sign-in. Secret key, or a user's access token for its own.

### BeginPasskeyRegistration

`POST /emailauthn.v1.PasskeyService/BeginPasskeyRegistration`. Accepts a secret key or a user's access token. Creation options for `navigator.credentials.create()`. Registering needs a recent sign-in. AIP-136.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `registration` (string): `projects/{project}/users/{user}/passkeyRegistrations/{passkey_registration}`, five minutes.
- `creationOptions` (string): `PublicKeyCredentialCreationOptionsJSON`.

### FinishPasskeyRegistration

`POST /emailauthn.v1.PasskeyService/FinishPasskeyRegistration`. Accepts a secret key or a user's access token. AIP-136.

Request:

- `registration` (string, required)
- `credential` (string, required): `PublicKeyCredential.toJSON()`.
- `displayName` (string)

Response:

- `passkey` (Passkey)
- `recoveryCodes` (list of string): Set when this passkey is the user's first second factor. Shown once.

### ListPasskeys

`POST /emailauthn.v1.PasskeyService/ListPasskeys`. Accepts a secret key or a user's access token. AIP-132.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `passkeys` (list of Passkey)

### UpdatePasskey

`POST /emailauthn.v1.PasskeyService/UpdatePasskey`. Accepts a secret key or a user's access token. AIP-134.

Request:

- `passkey` (Passkey, required)
- `updateMask` (FieldMask, required): Paths: `display_name`.

Response:

- `passkey` (Passkey)

### DeletePasskey

`POST /emailauthn.v1.PasskeyService/DeletePasskey`. Accepts a secret key or a user's access token. Needs a recent sign-in (assurance 2). AIP-135.

Request:

- `name` (string, required): `projects/{project}/users/{user}/passkeys/{passkey}`.
- `force` (bool): Remove it even when it is the user's last way in. Secret key only.

Response:

- no fields

## PasswordService

Sets, changes, and removes passwords. A forgotten password is reset with a RESET_PASSWORD flow.

### SetUserPassword

`POST /emailauthn.v1.PasswordService/SetUserPassword`. Accepts a secret key only. Sets a password or imports a hash. Secret key only. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`.
- `password` (string, one of secret): Checked against the project's password rules.
- `passwordHash` (PasswordHash, one of secret): Accepted as is: imported hashes skip the rules.
- `requireChange` (bool)
- `revokeSessions` (bool): Revoke every session of the user.

Response:

- `user` (User)

### ChangePassword

`POST /emailauthn.v1.PasswordService/ChangePassword`. Accepts a user's access token only. A user changes their own password. A user's access token only. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`: the token's own.
- `currentPassword` (string): Required when a password is set, unless the session authenticated within the reauthentication window.
- `newPassword` (string, required)
- `revokeOtherSessions` (bool): Revoke the user's other sessions. Recommended.

Response:

- `user` (User)

### DeleteUserPassword

`POST /emailauthn.v1.PasswordService/DeleteUserPassword`. Accepts a secret key or a user's access token. Secret key, or a user's own after a recent sign-in. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`.
- `force` (bool): Remove it even when it is the user's last way in. Secret key only.

Response:

- `user` (User)

### RequireUserPasswordChange

`POST /emailauthn.v1.PasswordService/RequireUserPasswordChange`. Accepts a secret key only. The next sign-in asks for a new password before it completes. Secret key only. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`.

Response:

- `user` (User)

## ProjectConfigService

What a sign-in page renders for a project: its factors, branding, and CAPTCHA. Publishable key, secret key, or a user's access token.

### GetProjectConfig

`POST /emailauthn.v1.ProjectConfigService/GetProjectConfig`. Accepts a secret key, a publishable key, or a user's access token. Secret or publishable key, or a user's access token. AIP-131.

Request:

- no fields

Response:

- `projectConfig` (ProjectConfig)

## SessionService

Refreshes, inspects, and revokes sessions.

### RefreshSession

`POST /emailauthn.v1.SessionService/RefreshSession`. Accepts a secret key or a publishable key. Trades a refresh token for new tokens; a spent refresh token revokes the session. Secret or publishable key. AIP-136.

Request:

- `refreshToken` (string, required)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Response:

- `session` (Session)
- `accessToken` (string)
- `accessTokenExpireTime` (Timestamp)
- `refreshToken` (string)

### RevokeSession

`POST /emailauthn.v1.SessionService/RevokeSession`. Accepts a secret key, a publishable key, or a user's access token. Publishable key by refresh token; secret key by name; a user's access token for its own sessions. AIP-136.

Request:

- `name` (string, one of target): `projects/{project}/users/{user}/sessions/{session}`.
- `refreshToken` (string, one of target)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Response:

- `session` (Session)

### AuthenticateSession

`POST /emailauthn.v1.SessionService/AuthenticateSession`. Accepts a secret key only. Verifies an access token and that its session is live. Secret key only; not NO_SIDE_EFFECTS because the request carries the token. AIP-136.

Request:

- `accessToken` (string, required)

Response:

- `session` (Session)
- `user` (User)

### GetSession

`POST /emailauthn.v1.SessionService/GetSession`. Accepts a secret key or a user's access token. Secret key, or a user's access token for its own. AIP-131.

Request:

- `name` (string, required): `projects/{project}/users/{user}/sessions/{session}`.

Response:

- `session` (Session)

### ListSessions

`POST /emailauthn.v1.SessionService/ListSessions`. Accepts a secret key or a user's access token. Newest first. Secret key, or a user's access token for its own. AIP-132.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.
- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)
- `showInactive` (bool): Include revoked and expired sessions.

Response:

- `sessions` (list of Session)
- `nextPageToken` (string)

### RevokeUserSessions

`POST /emailauthn.v1.SessionService/RevokeUserSessions`. Accepts a secret key or a user's access token. Revokes every session and browser session of one user. Secret key, or a user's access token for its own. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`.
- `keepCurrent` (bool): Keep the session of the access token that made the request ("sign out other devices"). User callers only.
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Response:

- `revokedCount` (int32)

## SocialIdentityService

Lists and unlinks social identities; a LINK_IDENTITY flow links one. Secret key, or a user's access token for its own.

### ListSocialIdentities

`POST /emailauthn.v1.SocialIdentityService/ListSocialIdentities`. Accepts a secret key or a user's access token. AIP-132.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `socialIdentities` (list of SocialIdentity)

### DeleteSocialIdentity

`POST /emailauthn.v1.SocialIdentityService/DeleteSocialIdentity`. Accepts a secret key or a user's access token. Refused when it is the user's last way in. Needs a recent sign-in. AIP-135.

Request:

- `name` (string, required): `projects/{project}/users/{user}/socialIdentities/{social_identity}`.
- `force` (bool): Secret key only.

Response:

- no fields

## TotpService

Authenticator apps and recovery codes. A user's access token acts on its own user after a recent sign-in.

### BeginTotpEnrollment

`POST /emailauthn.v1.TotpService/BeginTotpEnrollment`. Accepts a secret key or a user's access token. Replaces any pending enrollment. Secret key or user. AIP-136.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `enrollment` (TotpEnrollment)

### ConfirmTotpEnrollment

`POST /emailauthn.v1.TotpService/ConfirmTotpEnrollment`. Accepts a secret key or a user's access token. Confirms with a code; replaces a confirmed factor. Secret key or user. AIP-136.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.
- `code` (string, required)

Response:

- `totpFactor` (TotpFactor)
- `recoveryCodes` (list of string): Set when this is the user's first second factor. Shown once.

### DeleteTotpFactor

`POST /emailauthn.v1.TotpService/DeleteTotpFactor`. Accepts a secret key or a user's access token. Secret key or user (assurance 2). AIP-135.

Request:

- `name` (string, required): `projects/{project}/users/{user}/totpFactor`.

Response:

- no fields

### RegenerateRecoveryCodes

`POST /emailauthn.v1.TotpService/RegenerateRecoveryCodes`. Accepts a secret key or a user's access token. Replaces all ten codes. Secret key or user (assurance 2). AIP-136.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `recoveryCodes` (list of string): Ten codes, `xxxx-xxxx-xxxx-xxxx`. Shown once.

## UserEmailService

A user's addresses. A user proves one with a VERIFY_EMAIL or CHANGE_EMAIL flow; this service lists, asserts, replaces, removes, and promotes.

### ListUserEmails

`POST /emailauthn.v1.UserEmailService/ListUserEmails`. Accepts a secret key or a user's access token. Primary first. Secret key, or a user's access token for its own. AIP-132.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.

Response:

- `userEmails` (list of UserEmail)

### CreateUserEmail

`POST /emailauthn.v1.UserEmailService/CreateUserEmail`. Accepts a secret key only. Adds an address the caller already proved, optionally as the primary. Refused when the project allows one per user. Secret key only. AIP-133.

Request:

- `parent` (string, required): `projects/{project}/users/{user}`.
- `address` (string, required): Added as verified: send only an address you proved yourself.
- `primary` (bool): Make it primary; the old primary stays as another address.

Response:

- `userEmail` (UserEmail)

### ChangeUserEmail

`POST /emailauthn.v1.UserEmailService/ChangeUserEmail`. Accepts a secret key only. Replaces the primary address, which is removed, with one the caller already proved, and notifies the old one. Secret key only. AIP-136.

Request:

- `user` (string, required): `projects/{project}/users/{user}`.
- `address` (string, required): Stored as verified: send only an address you proved yourself.

Response:

- `userEmail` (UserEmail)

### DeleteUserEmail

`POST /emailauthn.v1.UserEmailService/DeleteUserEmail`. Accepts a secret key or a user's access token. Never the primary. Secret key, or a user's own after a recent sign-in. AIP-135.

Request:

- `name` (string, required): `projects/{project}/users/{user}/emails/{user_email}`.

Response:

- no fields

### SetPrimaryUserEmail

`POST /emailauthn.v1.UserEmailService/SetPrimaryUserEmail`. Accepts a secret key or a user's access token. Makes a verified address primary and notifies the old one. Secret key, or a user's own after a recent sign-in. AIP-136.

Request:

- `name` (string, required): `projects/{project}/users/{user}/emails/{user_email}`.

Response:

- `userEmail` (UserEmail)

## UserService

Manages users.

### GetUser

`POST /emailauthn.v1.UserService/GetUser`. Accepts a secret key or a user's access token. Secret key, or a user's access token for its own (without `metadata`). AIP-131.

Request:

- `name` (string, required): `projects/{project}/users/{user}`.

Response:

- `user` (User)

### LookupUser

`POST /emailauthn.v1.UserService/LookupUser`. Accepts a secret key only. Finds one user by any of their addresses or by external ID. Secret key only; POST only, the request carries an address. AIP-136.

Request:

- `email` (string, one of key)
- `externalId` (string, one of key)

Response:

- `user` (User)

### ListUsers

`POST /emailauthn.v1.UserService/ListUsers`. Accepts a secret key only. Newest first. Secret key only; POST only, the filter may carry an address. AIP-132.

Request:

- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)
- `emailContains` (string): Case-insensitive substring of any address.
- `group` (string): `projects/{project}/groups/{group}`: only its group members.

Response:

- `users` (list of User)
- `nextPageToken` (string)

### CreateUser

`POST /emailauthn.v1.UserService/CreateUser`. Accepts a secret key only. Creates a user without a flow. Secret key only. AIP-133.

Request:

- `user` (User, required): `name`, `email`, and output-only fields are ignored.
- `email` (string, required): The primary address.
- `emailVerified` (bool): Marks it verified now. Use when the caller already verified it.
- `sendInvitation` (bool): Emails the user an invitation linking to `invitation_uri`.
- `invitationUri` (string): Must share an origin with a redirect URI or allowed origin of the project.
- `groups` (list of string): `projects/{project}/groups/{group}`, beside the auto-join groups.
- `requestId` (string): AIP-155.

Response:

- `user` (User)

### UpdateUser

`POST /emailauthn.v1.UserService/UpdateUser`. Accepts a secret key or a user's access token. Secret key; a user's access token may change only its own `display_name`. AIP-134.

Request:

- `user` (User, required): `name` selects the user.
- `updateMask` (FieldMask, required): Paths among `display_name`, `external_id`, `metadata`, `custom_claims`, `blocked`.

Response:

- `user` (User)

### DeleteUser

`POST /emailauthn.v1.UserService/DeleteUser`. Accepts a secret key only. Deletes the user and every credential and session. Secret key only. AIP-135.

Request:

- `name` (string, required): `projects/{project}/users/{user}`.
- `redactEvents` (bool): Also redact the user from the security log: their addresses and labels become `[redacted]`, and `detail`, IP addresses, and user agents are cleared on their events (a staff member's own IP address and user agent are kept).

Response:

- no fields

### ImportUsers

`POST /emailauthn.v1.UserService/ImportUsers`. Accepts a secret key only. Creates up to 500 users, with password hashes from another system. Each succeeds or fails alone. Secret key only. AIP-136.

Request:

- `users` (list of ImportedUser, required): 1 to 500.

Response:

- `results` (list of ImportUserResult): One per request entry, in order.

## Messages

### Session

A signed-in user on one device, kept alive by refreshing.

- `name` (string, output only): `projects/{project}/users/{user}/sessions/{session}`.
- `createTime` (Timestamp, output only)
- `lastRefreshTime` (Timestamp, output only)
- `expireTime` (Timestamp, output only)
- `revokeTime` (Timestamp, output only)
- `ipAddress` (string, output only)
- `userAgent` (string, output only)
- `amr` (list of string, output only): RFC 8176 method references of the last authentication: `email`, `pwd`, `otp`, `rec`, `hwk`, `swk`, `user`, `fed`, `mfa`.
- `aal` (int32, output only): Assurance of the last authentication, 1 or 2.
- `authTime` (Timestamp, output only): When the user last authenticated on this session, at sign-in or step-up.
- `oidcClientId` (string, output only): The OIDC client's ID when the token endpoint created it.
- `current` (bool, output only): True for the session of the access token that made the request.
- `revokeCause` (SessionRevokeCause, output only)

### UserEmail

One address of a user, the primary or a verified other. The user signs in with any of them.

- `name` (string, output only): `projects/{project}/users/{user}/emails/{user_email}`.
- `address` (string): Lowercased; immutable.
- `verifyTime` (Timestamp, output only): When it was proven. Unset only on a primary address the user has not proven yet.
- `primary` (bool): Output only; change with SetPrimaryUserEmail or ChangeUserEmail.
- `createTime` (Timestamp, output only)
- `source` (UserEmailSource, output only)

### User

A person in a project, reached by any of their verified addresses.

- `name` (string, output only): `projects/{project}/users/{user}`.
- `email` (string): The primary address, the `email` claim. Output only; change it with UserEmailService.
- `emailVerifyTime` (Timestamp, output only): When the primary address was last proven.
- `externalId` (string): The caller's own identifier. Unique within the project when set.
- `metadata` (Struct): Free-form data returned to secret-key callers only. At most 8 KiB as JSON.
- `customClaims` (Struct): Claims in every access token under `claims`, and top level in ID tokens. At most 2 KiB; reserved keys refused.
- `blocked` (bool): A blocked user cannot complete a flow or refresh a session.
- `createTime` (Timestamp, output only)
- `updateTime` (Timestamp, output only)
- `lastSignInTime` (Timestamp, output only)
- `displayName` (string): The `name` claim of the `profile` scope. At most 200 characters. Never asked for by the hosted page.
- `emails` (list of UserEmail, output only): Every address, the primary first.
- `groups` (list of string): `projects/{project}/groups/{group}`. Output only; change with GroupService.
- `credentials` (UserCredentials, output only)

### UserCredentials

What a user can sign in with. Never a secret.

- `passwordSet` (bool)
- `passwordChangeRequired` (bool): The password must change at the next sign-in.
- `totpEnrolled` (bool)
- `passkeyCount` (int32)
- `recoveryCodesRemaining` (int32)
- `socialProviders` (list of string): IDs of the linked social providers, such as `google`.
- `mfaEnrolled` (bool): True when the user holds a second factor the sign-in policy counts now: TOTP or a passkey, with MFA on.

### EventActor

Who acted, captured as text when the event was written.

- `kind` (EventActorKind)
- `id` (string): The user's, account's, key's, or token's UUID.
- `label` (string): An address, or a key's display name and prefix.
- `agent` (string): The MCP client that acted for an account.

### EventTarget

What was acted on, captured as text.

- `type` (string): `user`, `session`, `api_key`, `oidc_client`, and so on.
- `id` (string)
- `label` (string)
- `resource` (string): Its resource name when it was written.

### Event

One security event: a webhook body as proto3 JSON, a row of the log, a line of an export.

- `name` (string): `events/{event}`. Stable across webhook retries.
- `type` (EventType)
- `createTime` (Timestamp)
- `project` (string): `projects/{project}`; empty for an instance event.
- `outcome` (EventOutcome)
- `reason` (string): A failure's ErrorReason without its prefix, lowercased (`code_incorrect`); empty for a success.
- `actor` (EventActor)
- `target` (EventTarget)
- `email` (string): The address the event concerns.
- `endUser` (string): `projects/{project}/users/{user}` the event concerns; kept after the user is deleted.
- `user` (User): The user when the event was written, in webhook bodies only, without `emails`, `groups`, or `credentials`.
- `session` (Session): In webhook bodies for session events only.
- `ipAddress` (string)
- `userAgent` (string)
- `requestId` (string): The request ID in that request's error details and the instance's log.
- `source` (EventSource)
- `oidcClientId` (string): The OIDC client's ID.
- `detail` (Struct): Type-specific fields, such as `factor`, `amr`, `aal`, `provider`, `new_device`, `fields`, `cause`. Never a secret.

### Flow

One sign-in, step-up, address verification, password reset, or identity link in progress. 30 minutes.

- `name` (string, output only): `projects/{project}/flows/{flow}`.
- `intent` (FlowIntent, output only): SIGN_IN becomes RESET_PASSWORD after `forgot_password`.
- `state` (FlowState, output only)
- `step` (FlowStep, output only)
- `createTime` (Timestamp, output only)
- `expireTime` (Timestamp, output only)
- `email` (string, output only): The address entered at IDENTIFY or being verified, echoed. Never says whether it has a user.
- `factors` (list of AuthFactor, output only): What the client may submit now. Before a first factor this follows the project's policy alone, never the user.
- `emailChallenge` (FlowEmailChallenge, output only): The current emailed code or link, once one was sent.
- `passkeyRequestOptions` (string, output only): `PublicKeyCredentialRequestOptionsJSON` for `navigator.credentials.get()`, with conditional mediation at IDENTIFY. Set when PASSKEY is in `factors`.
- `passkeyCreationOptions` (string, output only): `PublicKeyCredentialCreationOptionsJSON`, after `begin_passkey_registration` at ENROLL.
- `enrollment` (FlowEnrollment, output only): At ENROLL: whether enrolling is required and which factors may be enrolled.
- `requiredAal` (int32, output only): The assurance the flow must reach: 2 means a second factor.
- `amr` (list of string, output only): RFC 8176 method references satisfied so far.
- `remainingAttempts` (int32, output only): Failed submissions left before the flow fails.
- `pendingSocialProvider` (string, output only): At CONFIRM_EMAIL: the social provider whose identity waits.
- `passwordChangeReason` (PasswordChangeReason, output only): At NEW_PASSWORD: why.
- `skippable` (bool, output only): At NEW_PASSWORD or ENROLL: true when `skip` is accepted.
- `captchaRequired` (bool, output only): True when the project requires a CAPTCHA and this flow has not passed one.
- `approvedElsewhere` (bool, output only): Another browser approved the emailed link. Ask the person here to continue as `email` before anything else: the flow's result comes only from a confirmed `collect`.

### FlowEmailChallenge



- `preset` (EmailPreset)
- `codeLength` (int32)
- `expireTime` (Timestamp)
- `remainingAttempts` (int32): Wrong codes left for this email.
- `resendTime` (Timestamp): The earliest a `send_email` may resend.

### FlowEnrollment



- `required` (bool)
- `factors` (list of AuthFactor)

### FlowInput

One submission to a flow. Each member's comment names the steps that accept it.

- `identify` (IdentifyInput, one of input): IDENTIFY.
- `sendEmail` (SendEmailInput, one of input): FIRST_FACTOR, CONFIRM_EMAIL: send or resend the email.
- `emailCode` (string, one of input): FIRST_FACTOR, CONFIRM_EMAIL.
- `password` (string, one of input): FIRST_FACTOR.
- `passkeyAssertion` (string, one of input): IDENTIFY (discoverable sign-in), FIRST_FACTOR, SECOND_FACTOR: `PublicKeyCredential.toJSON()`.
- `startSocial` (StartSocialInput, one of input): IDENTIFY and FIRST_FACTOR of SIGN_IN; FIRST_FACTOR of LINK_IDENTITY. The response carries `authorization_uri`.
- `socialResult` (string, one of input): Any step after `start_social`: the `flow_result` query parameter the return URI received.
- `totpCode` (string, one of input): SECOND_FACTOR.
- `recoveryCode` (string, one of input): SECOND_FACTOR.
- `newPassword` (string, one of input): NEW_PASSWORD.
- `beginTotpEnrollment` (Empty, one of input): ENROLL. The response carries `totp_enrollment`.
- `confirmTotpEnrollment` (string, one of input): ENROLL: a code from the authenticator app.
- `beginPasskeyRegistration` (Empty, one of input): ENROLL. The flow then carries `passkey_creation_options`.
- `passkeyRegistration` (PasskeyRegistrationInput, one of input): ENROLL.
- `skip` (Empty, one of input): NEW_PASSWORD or ENROLL when `skippable`.
- `restart` (Empty, one of input): IDENTIFY or FIRST_FACTOR before any proof: back to IDENTIFY with another address.
- `cancel` (Empty, one of input): Any step before DONE.
- `forgotPassword` (Empty, one of input): FIRST_FACTOR of SIGN_IN when PASSWORD is a factor: the flow becomes RESET_PASSWORD in place, keeping its token, and emails the identified address (nothing for an unknown one).

### CollectInput

Takes a DONE flow's result in the browser that started it, when the flow is `approved_elsewhere`. Returned once; a second collect is FAILED_PRECONDITION FLOW_COMPLETED.

- `confirmed` (bool, required): The person confirmed in this browser that the flow's `email` is theirs. Without it, FAILED_PRECONDITION CONFIRMATION_REQUIRED.

### IdentifyInput



- `email` (string, required)

### SendEmailInput



- `preset` (EmailPreset)
- `delivery` (EmailDelivery)
- `redirectUri` (string): Where the magic link points: a registered redirect URI, defaulting to the project's first. The link is this URI with a `token` query parameter. Ignored by the hosted page and dashboard.
- `locale` (string): BCP 47. Defaults to the flow's locale.

### StartSocialInput



- `provider` (string, required): The provider's ID, such as `google`.
- `returnUri` (string): Where the instance returns the browser, with `flow_result` added: a registered redirect URI. Required for the product API; ignored by the hosted page.

### PasskeyRegistrationInput



- `credential` (string, required): `PublicKeyCredential.toJSON()` from `navigator.credentials.create()`.
- `displayName` (string): Defaults to the authenticator's provider name, such as "iCloud Keychain".

### SignInResult

A completed sign-in: the user, the session, and its tokens.

- `user` (User)
- `userCreated` (bool): True when this flow created the user.
- `session` (Session)
- `accessToken` (string): A signed JWT, RFC 9068.
- `accessTokenExpireTime` (Timestamp)
- `refreshToken` (string): Opaque and single use. Empty after REAUTHENTICATE, which keeps the session's refresh token.

### TotpFactor

A user's confirmed authenticator app. One per user.

- `name` (string, output only): `projects/{project}/users/{user}/totpFactor`.
- `confirmTime` (Timestamp, output only)
- `lastUseTime` (Timestamp, output only)

### TotpEnrollment

An enrollment awaiting its first code. Ten minutes.

- `secret` (string): Base32 without padding, for manual entry.
- `otpauthUri` (string): `otpauth://totp/{issuer}:{email}?secret=…&issuer={issuer}&algorithm=SHA1&digits=6&period=30`, the issuer being the project's product name. Render as a QR code.
- `expireTime` (Timestamp)

### LinkApproval

A flow another browser started, shown to the person who opened its link.

- `intent` (FlowIntent)
- `ipAddress` (string): The browser that started the flow.
- `userAgent` (string)
- `createTime` (Timestamp)
- `approvable` (bool): False for REAUTHENTICATE, VERIFY_EMAIL, and CHANGE_EMAIL, which complete only where they started: say to open the link there or type the code.

### Group

A set of users, carried as the `groups` claim by UUID so a rename breaks nothing.

- `name` (string, output only): `projects/{project}/groups/{group}`.
- `displayName` (string, required): Unique in the project, case-insensitively. 1 to 100 characters.
- `description` (string): At most 500 characters.
- `autoJoin` (GroupAutoJoin): Applied once, when a user is created; a change leaves existing users alone.
- `autoJoinDomains` (list of string): Required for GROUP_AUTO_JOIN_DOMAINS. Subdomains match.
- `memberCount` (int32, output only)
- `createTime` (Timestamp, output only)
- `updateTime` (Timestamp, output only)
- `etag` (string): AIP-154. The management API refuses a stale one on update and delete.

### Passkey

A WebAuthn credential: a first factor, and a second factor when the policy says so.

- `name` (string, output only): `projects/{project}/users/{user}/passkeys/{passkey}`.
- `displayName` (string): 1 to 64 characters. Defaults to the authenticator's provider name.
- `credentialId` (string, output only): Base64url.
- `aaguid` (string, output only)
- `transports` (list of string, output only)
- `backupEligible` (bool, output only): A synced passkey (BE flag).
- `backedUp` (bool, output only): Backed up at its last use (BS flag).
- `createTime` (Timestamp, output only)
- `lastUseTime` (Timestamp, output only)
- `rpId` (string, output only): The relying party it is bound to.

### PasswordHash

A password hash from another system. Verified with its own algorithm at the user's first sign-in, then replaced by argon2id.

- `algorithm` (PasswordHashAlgorithm, required)
- `encoded` (string, required): The hash in its usual encoding, per algorithm.
- `firebase` (FirebaseScryptParameters): FIREBASE_SCRYPT only: the project's hash parameters from the Firebase console.

### FirebaseScryptParameters



- `signerKey` (string, required): Base64.
- `saltSeparator` (string, required): Base64.
- `rounds` (int32, required)
- `memoryCost` (int32, required)

### SocialIdentity

A user's account at a social provider, linked as a way to sign in.

- `name` (string, output only): `projects/{project}/users/{user}/socialIdentities/{social_identity}`.
- `provider` (string, output only): The provider's ID, such as `google`.
- `kind` (SocialProviderKind, output only)
- `subject` (string, output only): The provider's stable ID for the account.
- `email` (string, output only): The address the provider gave at the last sign-in.
- `createTime` (Timestamp, output only)
- `lastUseTime` (Timestamp, output only)

### ProjectConfig

What a sign-in page needs to render: methods, branding, CAPTCHA. Public; never about a user.

- `name` (string, output only): `projects/{project}/projectConfig`.
- `productName` (string)
- `brandColor` (string): `#rrggbb`.
- `brandTextColor` (string): The text color that reads on `brand_color`.
- `logoUri` (string)
- `logoDarkUri` (string)
- `iconUri` (string): A square icon for favicons; empty when none was uploaded.
- `firstFactors` (list of AuthFactor): Enabled first factors: EMAIL_CODE and EMAIL_LINK per the preset, PASSWORD, PASSKEY, SOCIAL.
- `emailPreset` (EmailPreset)
- `password` (PasswordRules)
- `passkeys` (PasskeyConfig)
- `socialProviders` (list of SocialProviderSummary)
- `mfa` (MfaMode)
- `secondFactors` (list of AuthFactor): Factors that may be a second factor: TOTP, PASSKEY, and RECOVERY_CODE.
- `signUpsEnabled` (bool)
- `captcha` (CaptchaConfig)
- `links` (ProjectLinks)
- `locales` (list of string): BCP 47 tags the hosted page and emails are written in.
- `reauthenticationWindow` (Duration): How recent a sign-in sensitive self-service needs.
- `oneEmailPerUser` (bool): A user has exactly one address, changed with a CHANGE_EMAIL flow.

### PasswordRules



- `minLength` (int32)
- `maxLength` (int32)

### PasskeyConfig



- `enabled` (bool)
- `rpId` (string)

### SocialProviderSummary



- `id` (string): Such as `google`.
- `kind` (SocialProviderKind)
- `displayName` (string): The button's label.

### CaptchaConfig



- `provider` (CaptchaProvider)
- `siteKey` (string)

### ProjectLinks



- `termsUri` (string)
- `privacyUri` (string)
- `supportUri` (string)

### ImportedUser



- `emails` (list of ImportedEmail, required): At least one, exactly one primary.
- `externalId` (string)
- `displayName` (string)
- `metadata` (Struct)
- `customClaims` (Struct)
- `passwordHash` (PasswordHash)
- `passwordChangeRequired` (bool)
- `groups` (list of string): `projects/{project}/groups/{group}`.
- `blocked` (bool)

### ImportedEmail



- `address` (string, required)
- `verified` (bool)
- `primary` (bool)

### ImportUserResult



- `user` (User): Set on success.
- `skipped` (bool): True when a user already held one of the addresses or the external ID; nothing changed.
- `reason` (ErrorReason): Set on failure, as an error's reason would be.
- `message` (string)

## Enums

### EmailPreset

Which credentials a sign-in email carries.

- `EMAIL_PRESET_UNSPECIFIED`: The project's default preset.
- `EMAIL_PRESET_CODE_AND_LINK`: A code first, with a link beneath it.
- `EMAIL_PRESET_CODE_ONLY`
- `EMAIL_PRESET_LINK_ONLY`

### EmailDelivery

Who delivers an email's code and link to the user.

- `EMAIL_DELIVERY_UNSPECIFIED`: Same as `EMAIL_DELIVERY_EMAIL`.
- `EMAIL_DELIVERY_EMAIL`: The instance sends the email through the project's provider.
- `EMAIL_DELIVERY_RETURNED`: Nothing is sent; the response carries the code and link. Secret key only.

### CaptchaProvider

The CAPTCHA a project asks of browser callers: a publishable key, a user's access token, or the hosted page.

- `CAPTCHA_PROVIDER_UNSPECIFIED`
- `CAPTCHA_PROVIDER_NONE`
- `CAPTCHA_PROVIDER_TURNSTILE`
- `CAPTCHA_PROVIDER_RECAPTCHA`
- `CAPTCHA_PROVIDER_HCAPTCHA`

### SessionRevokeCause

- `SESSION_REVOKE_CAUSE_UNSPECIFIED`
- `SESSION_REVOKE_CAUSE_SIGN_OUT`
- `SESSION_REVOKE_CAUSE_USER`: The user ended it from another session.
- `SESSION_REVOKE_CAUSE_ADMIN`: A project member, in the dashboard or the management API.
- `SESSION_REVOKE_CAUSE_PASSWORD_CHANGED`
- `SESSION_REVOKE_CAUSE_USER_BLOCKED`
- `SESSION_REVOKE_CAUSE_LOGOUT`: RP-initiated logout ended its browser session.
- `SESSION_REVOKE_CAUSE_REUSE_DETECTED`
- `SESSION_REVOKE_CAUSE_KEY_FORGOTTEN`: Not written: forgetting an encryption key deletes the sessions it sealed.
- `SESSION_REVOKE_CAUSE_SECRET_KEY`: A secret key.

### UserEmailSource

- `USER_EMAIL_SOURCE_UNSPECIFIED`
- `USER_EMAIL_SOURCE_SIGN_IN`: Proven by the flow that created the user.
- `USER_EMAIL_SOURCE_API`
- `USER_EMAIL_SOURCE_IMPORT`
- `USER_EMAIL_SOURCE_SELF`: Proven by the user through a VERIFY_EMAIL or CHANGE_EMAIL flow.
- `USER_EMAIL_SOURCE_SOCIAL`: Asserted verified by a social provider.

### EventOutcome

- `EVENT_OUTCOME_UNSPECIFIED`
- `EVENT_OUTCOME_SUCCESS`
- `EVENT_OUTCOME_FAILURE`

### EventSource

- `EVENT_SOURCE_UNSPECIFIED`
- `EVENT_SOURCE_API`: The product API.
- `EVENT_SOURCE_HOSTED`
- `EVENT_SOURCE_DASHBOARD`
- `EVENT_SOURCE_ADMIN_API`
- `EVENT_SOURCE_MCP`
- `EVENT_SOURCE_OIDC`: The OIDC endpoints.
- `EVENT_SOURCE_SYSTEM`: The instance itself: boot, the janitor, delivery events.

### EventActorKind

- `EVENT_ACTOR_KIND_UNSPECIFIED`
- `EVENT_ACTOR_KIND_USER`: An end user acting for themselves.
- `EVENT_ACTOR_KIND_ACCOUNT`: A dashboard account, through the dashboard or the MCP server.
- `EVENT_ACTOR_KIND_API_KEY`
- `EVENT_ACTOR_KIND_PERSONAL_TOKEN`
- `EVENT_ACTOR_KIND_BOOTSTRAP_TOKEN`
- `EVENT_ACTOR_KIND_SYSTEM`
- `EVENT_ACTOR_KIND_ANONYMOUS`: Someone not yet identified: a failed sign-in for an unknown address.

### FlowIntent

Why a flow exists.

- `FLOW_INTENT_UNSPECIFIED`
- `FLOW_INTENT_SIGN_IN`: Sign in, creating the user when the address is new and sign-ups are on.
- `FLOW_INTENT_REAUTHENTICATE`: Prove again who a signed-in user is; refreshes the session's `auth_time` and assurance.
- `FLOW_INTENT_VERIFY_EMAIL`: Prove control of an address to add it to an existing user, or to verify one the user has. Never creates a user.
- `FLOW_INTENT_RESET_PASSWORD`: Prove control of an address, then choose a new password. Never creates a user.
- `FLOW_INTENT_LINK_IDENTITY`: Link a social identity to a signed-in user.
- `FLOW_INTENT_CHANGE_EMAIL`: Prove control of an address, which then replaces the user's primary address. A user has one open at a time.

### FlowState

AIP-216.

- `FLOW_STATE_UNSPECIFIED`
- `FLOW_STATE_ACTIVE`
- `FLOW_STATE_COMPLETED`
- `FLOW_STATE_FAILED`: Too many failed submissions; start a new flow.
- `FLOW_STATE_EXPIRED`
- `FLOW_STATE_CANCELLED`

### FlowStep

What the flow waits for.

- `FLOW_STEP_UNSPECIFIED`
- `FLOW_STEP_IDENTIFY`: An address, a passkey, or a social provider.
- `FLOW_STEP_FIRST_FACTOR`: Proof for the identified address: an emailed code or link, a password, or a passkey.
- `FLOW_STEP_CONFIRM_EMAIL`: A social identity waits for a code emailed to its address before it links or creates a user.
- `FLOW_STEP_SECOND_FACTOR`: A second factor: an authenticator code, a recovery code, or a passkey.
- `FLOW_STEP_ENROLL`: Enroll a factor. Required when MFA is required and none is enrolled; otherwise an offer `skip` declines.
- `FLOW_STEP_NEW_PASSWORD`: A new password: for a reset, at sign-up when the policy asks, or when the stored one must change.
- `FLOW_STEP_DONE`

### AuthFactor

One way to prove identity.

- `AUTH_FACTOR_UNSPECIFIED`
- `AUTH_FACTOR_EMAIL_CODE`
- `AUTH_FACTOR_EMAIL_LINK`
- `AUTH_FACTOR_PASSWORD`
- `AUTH_FACTOR_PASSKEY`
- `AUTH_FACTOR_SOCIAL`
- `AUTH_FACTOR_TOTP`
- `AUTH_FACTOR_RECOVERY_CODE`

### PasswordChangeReason

Why the flow asks for a new password.

- `PASSWORD_CHANGE_REASON_UNSPECIFIED`
- `PASSWORD_CHANGE_REASON_RESET`
- `PASSWORD_CHANGE_REASON_SIGN_UP`: The policy collects a password at sign-up. Also asked of a user whose earlier password the first proof of their address removed.
- `PASSWORD_CHANGE_REASON_REQUIRED`: A secret-key caller or an admin required a change.
- `PASSWORD_CHANGE_REASON_BREACHED`: The stored password appeared in a known breach.

### LinkDecision

What the person holding a link decides about a flow another browser started.

- `LINK_DECISION_UNSPECIFIED`: Show the approval first.
- `LINK_DECISION_APPROVE`: Complete the email factor for the other browser's flow.
- `LINK_DECISION_DENY`: Cancel the other browser's flow.

### GroupAutoJoin

- `GROUP_AUTO_JOIN_UNSPECIFIED`: Same as OFF.
- `GROUP_AUTO_JOIN_OFF`
- `GROUP_AUTO_JOIN_EVERYONE`
- `GROUP_AUTO_JOIN_DOMAINS`: Users whose primary address is in `auto_join_domains`.

### PasswordHashAlgorithm

- `PASSWORD_HASH_ALGORITHM_UNSPECIFIED`
- `PASSWORD_HASH_ALGORITHM_ARGON2ID`: PHC: `$argon2id$v=19$m=…,t=…,p=…$salt$hash`.
- `PASSWORD_HASH_ALGORITHM_ARGON2I`: PHC: `$argon2i$…`.
- `PASSWORD_HASH_ALGORITHM_BCRYPT`: Modular crypt: `$2a$`, `$2b$`, or `$2y$`. Auth0, Supabase, and Clerk exports.
- `PASSWORD_HASH_ALGORITHM_SCRYPT`: PHC: `$scrypt$ln=…,r=…,p=…$salt$hash`.
- `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA256`: PHC `$pbkdf2-sha256$i=…$salt$hash`, or Django `pbkdf2_sha256$<iterations>$<salt>$<hash>`.
- `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA512`
- `PASSWORD_HASH_ALGORITHM_FIREBASE_SCRYPT`: Firebase's modified scrypt: `encoded` is `<base64 hash>$<base64 salt>`, with `firebase` set.

### SocialProviderKind

- `SOCIAL_PROVIDER_KIND_UNSPECIFIED`
- `SOCIAL_PROVIDER_KIND_GOOGLE`
- `SOCIAL_PROVIDER_KIND_APPLE`
- `SOCIAL_PROVIDER_KIND_GITHUB`
- `SOCIAL_PROVIDER_KIND_MICROSOFT`
- `SOCIAL_PROVIDER_KIND_GITLAB`
- `SOCIAL_PROVIDER_KIND_DISCORD`
- `SOCIAL_PROVIDER_KIND_OIDC`: Any OpenID Connect provider by issuer.

### MfaMode

- `MFA_MODE_UNSPECIFIED`
- `MFA_MODE_OFF`
- `MFA_MODE_OPTIONAL`: Users who enrolled a second factor must use it.
- `MFA_MODE_REQUIRED`: Every user must, and enrolls one at sign-in when they have none.
