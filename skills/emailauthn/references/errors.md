<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn errors

An error is a Connect error: an HTTP status, a `code`, a human-readable `message`, and a `google.rpc.ErrorInfo` detail whose `reason` is one of the values below and whose `domain` is `emailauthn.com`. Branch on the reason, never on the message; messages are written for a developer's eyes and may change.

One list of reasons serves three surfaces. The product API and the SDKs return them in Connect errors. The [management API](https://emailauthn.com/docs/manage/management-api.md) returns the same shape; a reason marked "management API" below comes only from it. The [OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect.md) endpoints answer in OAuth's own shape instead, and name the reason in an extra `error_reason` field beside `error` and `error_description`; a reason marked "OAuth" lists the OAuth `error` it comes with, and "error page" means the browser is shown a page instead of being sent back to the client.

## Error shape

A unary Connect call that fails answers with JSON. The `debug` object is the detail decoded for you; `value` is the same detail as base64 Protobuf.

```json
{
  "code": "invalid_argument",
  "message": "that code is not right; 4 attempts left",
  "details": [
    {
      "type": "google.rpc.ErrorInfo",
      "value": "Cg5DT0RFX0lOQ09SUkVDVBIOZW1haWxhdXRobi5jb20aMgoKcmVxdWVzdF9pZBIkMDFhMWJlMDQtOWMyZS03ZDMxLThmNGEtMmI2YzdkOGU5ZjAx",
      "debug": {
        "reason": "CODE_INCORRECT",
        "domain": "emailauthn.com",
        "metadata": {
          "request_id": "01a1be04-9c2e-7d31-8f4a-2b6c7d8e9f01"
        }
      }
    }
  ]
}
```

The reason is the `ErrorReason` value's name without its `ERROR_REASON_` prefix. Every error EmailAuthn raises on purpose carries one. A body over 1 MiB is `invalid_argument` with `INVALID_ARGUMENT`. An error raised by the protocol layer (a body that is not valid JSON) and an `internal` error carry none; treat a missing reason as `ERROR_REASON_UNSPECIFIED`.

Every response, success or error, carries an `X-Request-Id` header, and an error's `ErrorInfo` repeats it in `metadata.request_id`; an `internal` error's message names it. The same ID is the `requestId` of every [security event](https://emailauthn.com/docs/security/security-log.md) the request wrote and is on every line the server logged for it, so log it beside your own error to find the request later.

## Handling errors

Every SDK has a helper that reads the reason from an error and returns it as an `ErrorReason`: `reasonOf`, spelled the way each language spells names.

**Branch on the reason**

cURL:

```bash
curl -s https://auth.example.com/api/emailauthn.v1.FlowService/AdvanceFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    "input": { "emailCode": "000000" }
  }' | jq -r '.details[0].debug.reason'
# CODE_INCORRECT
```

Go:

```go
request := emailauthnv1.AdvanceFlowRequest_builder{
	Name:      proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"),
	FlowToken: proto.String("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."),
	Input: emailauthnv1.FlowInput_builder{
		EmailCode: proto.String("000000"),
	}.Build(),
}.Build()
_, err := client.Flows.AdvanceFlow(ctx, request)
switch emailauthn.ReasonOf(err) {
case emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT:
	return errors.New("that code is not right")
case emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED,
	emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED:
	return errors.New("ask for a new code")
case emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
	emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED:
	return errors.New("start again")
}
if err != nil {
	return err
}
```

TypeScript:

```typescript
import { ErrorReason, reasonOf } from "emailauthn";

try {
  await client.flows.advanceFlow({
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    flowToken: "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    action: {
      case: "input",
      value: { input: { case: "emailCode", value: "000000" } },
    },
  });
} catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.CODE_INCORRECT:
      console.log("That code is not right.");
      break;
    case ErrorReason.CHALLENGE_EXPIRED:
    case ErrorReason.CHALLENGE_FAILED:
      console.log("Ask for a new code.");
      break;
    case ErrorReason.FLOW_EXPIRED:
    case ErrorReason.FLOW_FAILED:
      console.log("Start again.");
      break;
    default:
      throw error;
  }
}
```

Python:

```python
from connectrpc.errors import ConnectError
from emailauthn import reason_of
from emailauthn.v1.error_reason_pb import ErrorReason
from emailauthn.v1.flow_pb import FlowInput
from emailauthn.v1.flow_service_pb import AdvanceFlowRequest
from protobuf import Oneof

try:
    client.flows.advance_flow(
        AdvanceFlowRequest(
            name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
            flow_token="ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
            action=Oneof("input", FlowInput(input=Oneof("email_code", "000000"))),
        )
    )
except ConnectError as error:
    reason = reason_of(error)
    if reason is ErrorReason.CODE_INCORRECT:
        print("wrong code, try again")
    elif reason in (ErrorReason.CHALLENGE_EXPIRED, ErrorReason.CHALLENGE_FAILED):
        print("ask for a new code")
    elif reason in (ErrorReason.FLOW_EXPIRED, ErrorReason.FLOW_FAILED):
        print("start again")
    else:
        raise
```

Kotlin:

```kotlin
import com.connectrpc.ResponseMessage
import com.emailauthn.reasonOf
import com.emailauthn.v1.ErrorReason
import com.emailauthn.v1.advanceFlowRequest
import com.emailauthn.v1.flowInput

val request = advanceFlowRequest {
    name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
    flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
    input = flowInput { emailCode = "000000" }
}
when (val response = emailAuthn.flows.advanceFlow(request)) {
    is ResponseMessage.Success -> println(response.message.result.user.name)

    is ResponseMessage.Failure -> when (reasonOf(response.cause)) {
        ErrorReason.ERROR_REASON_CODE_INCORRECT -> println("Wrong code, try again.")

        ErrorReason.ERROR_REASON_CHALLENGE_EXPIRED,
        ErrorReason.ERROR_REASON_CHALLENGE_FAILED,
        -> println("Ask for a new code.")

        ErrorReason.ERROR_REASON_FLOW_EXPIRED,
        ErrorReason.ERROR_REASON_FLOW_FAILED,
        -> println("Start again.")

        else -> throw response.cause
    }
}
```

Swift:

```swift
let response = await emailauthn.flows.advanceFlow(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        $0.flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
        $0.input = .with { $0.emailCode = "000000" }
    })
if let error = response.error {
    switch reasonOf(error) {
    case .codeIncorrect:
        print("wrong code, try again")
    case .challengeExpired, .challengeFailed:
        print("ask for a new code")
    case .flowExpired, .flowFailed:
        print("start again")
    default:
        print(error.code, error.message ?? "")
    }
}
```

Dart:

```dart
try {
  await client.flows.advanceFlow(
    AdvanceFlowRequest(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
      flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
      input: FlowInput(emailCode: '000000'),
    ),
  );
} on ConnectException catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.ERROR_REASON_CODE_INCORRECT:
      print('wrong code, try again');
    case ErrorReason.ERROR_REASON_CHALLENGE_EXPIRED ||
        ErrorReason.ERROR_REASON_CHALLENGE_FAILED:
      print('ask for a new code');
    case ErrorReason.ERROR_REASON_FLOW_EXPIRED ||
        ErrorReason.ERROR_REASON_FLOW_FAILED:
      print('start again');
    default:
      rethrow;
  }
}
```

Rust:

```rust
use emailauthn::{ErrorReason, reason_of};

let request = v1::AdvanceFlowRequest {
    name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9".into()),
    flow_token: Some("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...".into()),
    action: v1::FlowInput {
        input: Some(v1::flow_input::Input::EmailCode("000000".into())),
        ..Default::default()
    }
    .into(),
    ..Default::default()
};
match client.flows.advance_flow(request).await {
    Ok(advanced) => println!("{:?}", advanced.view().result.user.email),
    Err(err) => match reason_of(&err) {
        ErrorReason::CodeIncorrect => println!("ask again"),
        ErrorReason::ChallengeExpired | ErrorReason::ChallengeFailed => {
            println!("send a new code")
        }
        ErrorReason::FlowExpired | ErrorReason::FlowFailed => println!("start over"),
        _ => return Err(err.into()),
    },
}
```

Retry `unavailable` with backoff. A `resource_exhausted` error with the reason `RATE_LIMITED` carries a second detail, `google.rpc.RetryInfo`, whose `retryDelay` is how long to wait: until the top of the hour for an [email rate limit](https://emailauthn.com/docs/security/abuse-protection.md) or an IP address's hourly limit of failed codes and passwords, or the rest of a flow's 30-second wait between emails. `LIMIT_REACHED` is `resource_exhausted` too, with no wait: it is a count, not a rate. Every SDK waits and retries, at most twice, when `retryDelay` is 2 seconds or less, and otherwise returns the error at once; each SDK's client takes options to change both numbers or turn retries off. Do not retry the others unchanged: they will fail the same way.

```json
{
  "code": "resource_exhausted",
  "message": "too many challenges for this address this hour; the limit is 5",
  "details": [
    {
      "type": "google.rpc.ErrorInfo",
      "value": "CgxSQVRFX0xJTUlURUQSDmVtYWlsYXV0aG4uY29tGjIKCnJlcXVlc3RfaWQSJDAxYTFiZTA0LTljMmUtN2QzMS04ZjRhLTJiNmM3ZDhlOWYwMQ",
      "debug": {
        "reason": "RATE_LIMITED",
        "domain": "emailauthn.com",
        "metadata": { "request_id": "01a1be04-9c2e-7d31-8f4a-2b6c7d8e9f01" }
      }
    },
    {
      "type": "google.rpc.RetryInfo",
      "value": "CgMIqg4",
      "debug": { "retryDelay": "1834s" }
    }
  ]
}
```

## Reasons

- `API_KEY_INVALID` (unauthenticated · 401): The `Authorization` header is missing or is not `Bearer` followed by a credential, or it names an `ea_sk_…` or `ea_pk_…` key that does not exist, is revoked, or is expired.
- `SECRET_KEY_REQUIRED` (permission_denied · 403): A publishable key or a user's access token called a method it may not call; a publishable key asked `CreateFlow` or `AdvanceFlow` for `EMAIL_DELIVERY_RETURNED`, `skipSession`, `requestId`, or a named user or session, or revoked a session by `name`; or a user's access token changed a `UpdateUser` field other than `displayName`.
- `ORIGIN_NOT_ALLOWED` (permission_denied · 403): A request made with a publishable key or a user's access token carried an `Origin` header that is not one of the project's allowed origins.
- `REDIRECT_URI_NOT_ALLOWED` (failed_precondition · 400): `sendEmail.redirectUri` is not registered on the project exactly as sent, or a link-only email was asked for while the project has no redirect URI.
- `CAPTCHA_REQUIRED` (failed_precondition · 400): The project requires a CAPTCHA for publishable keys, the flow has not passed one, and the call that would send its email carried no `captchaToken`.
- `CAPTCHA_FAILED` (failed_precondition · 400): The CAPTCHA provider did not accept `captchaToken`.
- `RATE_LIMITED` (resource_exhausted · 429): An email would go over the project's hourly limit for the address or for the IP address, and `retryDelay` runs to the top of the hour; a flow was asked to send again within 30 seconds of its last email, and `retryDelay` runs to `emailChallenge.resendTime`; or the IP address passed the project's hourly limit of failed codes and passwords, and `retryDelay` runs to the top of the hour.
- `EMAIL_NOT_ALLOWED` (failed_precondition · 400): The project's abuse rules refuse the address's domain: it is not on the allowlist, it is on the blocklist, or it is a disposable domain and those are blocked.
- `EMAIL_SUPPRESSED` (failed_precondition · 400): Secret key only. The address is on the project's suppression list after a bounce, a complaint, or a manual entry. Any other caller gets an inert flow instead.
- `EMAIL_INVALID` (invalid_argument · 400): The value is not one well-formed email address with a dotted domain.
- `SIGN_UPS_DISABLED` (failed_precondition · 400): Secret key only. No user has this address and the project has sign-ups disabled. Any other caller gets an inert flow instead.
- `USER_BLOCKED` (permission_denied · 403): The user is blocked. Returned by `CreateFlow` to a secret key (any other caller gets an inert flow), by `AdvanceFlow` to any caller once the flow has passed a first factor, and when a passkey is registered for a blocked user. Blocking revokes the user's sessions, so a call with their access or refresh token fails with `SESSION_REVOKED`.
- `CHALLENGE_EXPIRED` (failed_precondition · 400): The flow's current email is past its `expireTime`, or a newer email replaced it. Send a new one with `sendEmail`.
- `CHALLENGE_ALREADY_VERIFIED` (failed_precondition · 400): The email's code or link was already used. One email's code and link are spent together.
- `CHALLENGE_FAILED` (failed_precondition · 400): Every attempt on the flow's current email was spent on wrong codes, including the attempt that spent the last one. Send a new email.
- `CODE_INCORRECT` (invalid_argument · 400): The code is wrong and attempts remain; the message says how many. Every code is wrong for an inert flow.
- `LINK_TOKEN_INVALID` (not_found · 404 or failed_precondition · 400): `not_found`: `linkToken` matches no email in the caller's project, or belongs to an inert flow. `failed_precondition`: the link of a `REAUTHENTICATE`, `VERIFY_EMAIL`, or `CHANGE_EMAIL` flow was approved from another browser; those complete only where they started.
- `REFRESH_TOKEN_INVALID` (unauthenticated · 401): The refresh token is malformed, belongs to another project, or its session no longer exists. `RefreshSession` also returns it for an OpenID Connect client's session, which only that client refreshes, at the token endpoint.
- `REFRESH_TOKEN_REUSED` (unauthenticated · 401): A refresh token that was already replaced was presented outside the 10-second grace. The session is revoked.
- `SESSION_REVOKED` (unauthenticated · 401): The session was revoked. Returned by `RefreshSession`, `AuthenticateSession`, and every call made with the session's access token.
- `SESSION_EXPIRED` (unauthenticated · 401): The session passed its lifetime, or its idle lifetime without a refresh. Returned by `RefreshSession`, `AuthenticateSession`, and every call made with the session's access token.
- `ACCESS_TOKEN_INVALID` (unauthenticated · 401): An access token sent to `AuthenticateSession`, or as a call's credential, could not be verified: it is malformed, expired, signed by an unpublished key, issued by another project, or names a session that does not exist. Also returned when the credential is an access token issued to an OpenID Connect client, which never acts as the user on the product API.
- `EMAIL_PROVIDER_NOT_CONFIGURED` (failed_precondition · 400 · management API): Management API only: the project has no email provider to check the sending domain of, or its provider credentials were sealed by an encryption key the instance no longer has. The product API never returns it: a project with no email provider captures its email instead of sending it.
- `EMAIL_SEND_FAILED` (unavailable · 503): The email provider refused the message or could not be reached. Returned to a secret key only, with the provider's own words in the message; a publishable key's call succeeds.
- `NOT_FOUND` (not_found · 404): The named flow, session, user, or address does not exist in the caller's project, or a `RESET_PASSWORD` flow started with a secret key named an address no user has. Any other caller gets an inert flow for that address.
- `ALREADY_EXISTS` (already_exists · 409): `CreateUser` or `UpdateUser` would give two users the same `externalId`, or `CreateGroup` or `UpdateGroup` would give two groups the same `displayName`.
- `INVALID_ARGUMENT` (invalid_argument · 400): A field is missing, malformed, or out of range. The message names it.
- `PERMISSION_DENIED` (permission_denied · 403): A user's access token asked `CreateFlow` for a `SIGN_IN` or `RESET_PASSWORD` flow; it starts only `REAUTHENTICATE`, `VERIFY_EMAIL`, `CHANGE_EMAIL`, and `LINK_IDENTITY`. In the dashboard, the member's role does not allow the action.
- `UNAUTHENTICATED` (unauthenticated · 401 · management API): Management API only: the request carries no valid dashboard session or token. A token that is present but not valid is `TOKEN_INVALID`. The product API returns `API_KEY_INVALID` or `ACCESS_TOKEN_INVALID`.
- `FLOW_TOKEN_INVALID` (unauthenticated · 401): The flow does not exist in the caller's project, or `flowToken` is missing or belongs to another flow. A secret key may leave the token out.
- `FLOW_EXPIRED` (failed_precondition · 400): The flow passed its `expireTime`, 30 minutes after it was created, or was cancelled. Start a new flow.
- `FLOW_COMPLETED` (failed_precondition · 400): The flow already completed, or its result was already taken with `collect`. A result is returned once.
- `FLOW_FAILED` (failed_precondition · 400): The flow failed after 10 failed submissions, such as wrong codes. Start a new flow.
- `FLOW_STEP_INVALID` (failed_precondition · 400): The input does not fit the flow's current step, or `collect` was sent to a flow that is not done. The message names the step.
- `FACTOR_NOT_ENABLED` (failed_precondition · 400): The project's sign-in policy does not enable the method the request needs, such as a `RESET_PASSWORD` flow without password sign-in. The message names the method.
- `PASSWORD_INCORRECT` (invalid_argument · 400): The password is wrong. A sign-in answers the same when the address has no user or no password, so it reveals neither.
- `PASSWORD_TOO_WEAK` (invalid_argument · 400): A new password breaks the project's password rules. `ErrorInfo.metadata.rule` names the rule: `min_length`, `max_length`, `character`, `common`, `repetitive`, or `context` (built from the project's or the user's own names).
- `PASSWORD_BREACHED` (invalid_argument · 400): A new password appears in a known breach. Only when the project turns the breach check on.
- `PASSWORD_NOT_SET` (failed_precondition · 400): The user has no password: `RequireUserPasswordChange`, or `ChangePassword` with a `currentPassword`.
- `PASSWORD_HASH_UNSUPPORTED` (invalid_argument · 400): An imported password hash is not in an accepted algorithm or encoding, or its parameters are past the accepted bounds.
- `TOO_MANY_ATTEMPTS` (resource_exhausted · 429): A failed-attempt throttle holds this factor. `RetryInfo` gives the wait, and is absent at the hard limit.
- `TOTP_INCORRECT` (invalid_argument · 400): The authenticator code is wrong.
- `TOTP_NOT_ENROLLED` (failed_precondition · 400): The user has no authenticator app.
- `TOTP_ENROLLMENT_EXPIRED` (failed_precondition · 400): The authenticator enrollment passed its ten minutes before it was confirmed. Begin again.
- `RECOVERY_CODE_INCORRECT` (invalid_argument · 400): The recovery code is wrong or was already used.
- `PASSKEY_INVALID` (invalid_argument · 400): The passkey assertion did not verify.
- `PASSKEY_REGISTRATION_INVALID` (invalid_argument · 400): The passkey registration did not verify, or its registration expired.
- `PASSKEY_ALREADY_REGISTERED` (already_exists · 409): The credential is already registered.
- `PASSKEY_ORIGIN_NOT_ALLOWED` (permission_denied · 403): The passkey ceremony ran on an origin the project does not allow.
- `PASSKEY_RP_ID_INVALID` (invalid_argument · 400 · management API): The relying party ID is not a registrable suffix of the instance's host or of an allowed origin.
- `PASSKEY_RP_ID_IN_USE` (failed_precondition · 400 · management API): Passkeys are registered under the current relying party ID, and the change would stop them working.
- `SOCIAL_PROVIDER_ERROR` (failed_precondition · 400): The social provider refused the sign-in, the person cancelled it, or the provider's answer did not verify. Metadata `provider` names the provider and `provider_error` its OAuth error code (`access_denied`), `temporarily_unavailable`, or `invalid_response`. No attempt is spent; start again with `startSocial`.
- `SOCIAL_STATE_INVALID` (not returned yet): The social sign-in's state does not match the flow.
- `SOCIAL_RESULT_INVALID` (invalid_argument · 400): `socialResult` is not the `flow_result` this flow's return URI received, or it was already used. Nothing is spent.
- `SOCIAL_EMAIL_MISSING` (failed_precondition · 400): The social provider gave no address, or one that is not an email address, for an account not yet linked.
- `SOCIAL_IDENTITY_IN_USE` (already_exists · 409 or failed_precondition · 400): A `LINK_IDENTITY` flow named a social account another user has linked, or the user already has an account linked at that provider (already_exists). On the management API's `DeleteSocialProvider`, users still have accounts linked through the provider and `force` is not set; metadata `linked_identity_count` (failed_precondition).
- `SOCIAL_ISSUER_INVALID` (invalid_argument · 400 · management API): Creating, updating, or testing an OpenID Connect or GitLab social provider: the issuer's discovery document could not be fetched or does not name the issuer, or the issuer is at a private address and `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS` is off.
- `EMAIL_ALREADY_IN_USE` (already_exists · 409): Another user already has the address, or this user already has it: `CreateUser`, `CreateUserEmail`, `ChangeUserEmail`, or a `VERIFY_EMAIL` or `CHANGE_EMAIL` flow started with a secret key. Any other caller gets an inert flow for another user's address.
- `PRIMARY_EMAIL_REQUIRED` (failed_precondition · 400): `DeleteUserEmail` named the user's primary address. Change it, or make another address primary first.
- `ONE_EMAIL_PER_USER` (failed_precondition · 400): The project's sign-in policy holds each user to one address, and the call would give one a second: `CreateUserEmail`, a `VERIFY_EMAIL` flow for a new address, or an imported user with several. Change the address instead, with a `CHANGE_EMAIL` flow or `ChangeUserEmail`. Also turning `oneEmailPerUser` on, or resetting the policy, while users have several: the metadata's `users` counts them.
- `LAST_SIGN_IN_METHOD` (failed_precondition · 400): Removing the credential would leave the user no way to sign in under the project's sign-in policy. A secret key may pass `force` to remove it anyway.
- `REAUTHENTICATION_REQUIRED` (failed_precondition · 400): The call needs a recent sign-in and the access token's session last authenticated before the project's reauthentication window. Run a `REAUTHENTICATE` flow, then retry.
- `LIMIT_REACHED` (resource_exhausted · 429): A fixed cap was reached: 10 addresses per user, 20 passkeys per user, 3 open `VERIFY_EMAIL` flows per user, 25 groups per user, or 1,000 groups per project; on the management API, 2 secrets per OpenID Connect client; in the dashboard, 20 personal access tokens per account. The message names it; except for `VERIFY_EMAIL` flows, the metadata's `limit` and `max` do too.
- `CUSTOM_CLAIM_RESERVED` (not returned yet): `customClaims` uses a key the tokens reserve.
- `GROUP_IN_USE` (failed_precondition · 400): `DeleteGroup` named a group that an OpenID Connect client lists in its allowed groups. The metadata's `oidc_clients` names those clients, comma-separated; remove the group from them first.
- `TOKEN_INVALID` (unauthenticated · 401 · management API): Management API only: the `Authorization` header names a personal access token or bootstrap token that does not exist, is revoked, or is expired, or a bootstrap token when the instance has no `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`.
- `TOKEN_READ_ONLY` (permission_denied · 403 · management API): Management API only: a read-only personal access token called a method that changes something. Create a token without read-only to make changes.
- `INVITATION_URI_NOT_ALLOWED` (invalid_argument · 400): `invitationUri` does not share an origin with a redirect URI or an allowed origin of the project, or a redirect URI of one of its OpenID Connect clients.
- `OIDC_CLIENT_UNKNOWN` (error page · 400): At `/authorize` or `/logout`, `client_id` names no OpenID Connect client of the project. The browser sees an error page with status 400 and is not redirected, since no redirect URI can be trusted.
- `OIDC_REDIRECT_URI_MISMATCH` (error page · 400 or OAuth invalid_grant): At `/authorize`, `redirect_uri` is not registered on the client exactly as sent: an error page with status 400, with no redirect. At the token endpoint, `redirect_uri` differs from the authorization request's: `invalid_grant`.
- `OIDC_RESPONSE_TYPE_UNSUPPORTED` (OAuth invalid_request or unsupported_response_type): `response_type` is missing (`invalid_request`) or is not `code` (`unsupported_response_type`).
- `OIDC_RESPONSE_MODE_UNSUPPORTED` (OAuth invalid_request): `response_mode` is neither `query` nor `form_post`.
- `OIDC_SCOPE_INVALID` (OAuth invalid_scope): `scope` does not include `openid`.
- `OIDC_PKCE_REQUIRED` (OAuth invalid_request): A public client sent no `code_challenge`, or `code_challenge_method` is not `S256`.
- `OIDC_PKCE_VERIFIER_MISMATCH` (OAuth invalid_grant): At the token endpoint, `code_verifier` does not match the authorization request's `code_challenge`, or was sent for a request that had none.
- `OIDC_CODE_INVALID` (OAuth invalid_grant): At the token endpoint, the authorization code is unknown, expired, or already used, or the user was deleted or signed out before it was exchanged. Exchanging a used code again also revokes the session it created.
- `OIDC_CLIENT_AUTH_FAILED` (OAuth invalid_client): At the token, revocation, or introspection endpoint, the client is unknown, its secret is wrong or missing, a public client sent a secret, or the request mixed HTTP Basic credentials with a `client_secret` in the body. The status is 401.
- `OIDC_GRANT_CLIENT_MISMATCH` (OAuth invalid_grant): The authorization code was issued to another client.
- `OIDC_LOGIN_REQUIRED` (OAuth login_required or interaction_required): `prompt=none` was asked for and the browser has no single sign-on session that satisfies the request, or the client always reauthenticates: `login_required`. A public client redirecting to a custom scheme or a loopback address, whose user must confirm the session on the hosted page, receives `interaction_required`.
- `OIDC_ACCESS_DENIED` (OAuth access_denied or invalid_grant): The user is not in any group the client admits. At `/authorize` the client receives `access_denied`; refreshing a token for such a user is `invalid_grant`.
- `OIDC_POST_LOGOUT_URI_MISMATCH` (error page · 400): At `/logout`, `post_logout_redirect_uri` is not registered on the client exactly as sent, or no client was named. The browser sees an error page with status 400.
- `OIDC_ID_TOKEN_HINT_INVALID` (error page · 400): At `/logout`, `client_id` names a different client from the one `id_token_hint` was issued to, or the hint is not an ID token this project issued and comes with `post_logout_redirect_uri` and no `client_id`. The browser sees an error page with status 400. Any other hint that does not verify is ignored.
- `OIDC_INTROSPECTION_NOT_ALLOWED` (OAuth unauthorized_client): At the introspection endpoint, the client is public or does not have introspection allowed. The status is 403.
- `LAST_OWNER` (failed_precondition · 400 · management API): Management API only: the change would leave a project with no owner, or deleting an account would leave the instance with no instance admin. Make another member an owner, or another account an instance admin, first. When deleting an account that is a project's only owner, the metadata's `projects` names those projects, comma-separated.
- `ETAG_MISMATCH` (aborted · 409 · management API): Management API only: the resource changed since the `etag` the request carries was read. Get it again, reapply the change, and retry.
- `CONFIRMATION_REQUIRED` (failed_precondition · 400): `collect` without `confirmed`: another browser approved this sign-in. Ask the person to continue as the flow's `email` in the browser that started it, then send `collect` with `confirmed`. The drop-in components and the hosted sign-in page ask for you.
