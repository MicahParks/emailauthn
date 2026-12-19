<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn with Python

```bash
pip install emailauthn
```

Python 3.11 or later. With uv: `uv add emailauthn`. The SDK is built on Connect for Python (`connectrpc`) and `protobuf-py`.

`emailauthn.Client` is synchronous and `emailauthn.AsyncClient` has the same shape with awaitable methods; both are context managers and take `timeout_ms`, `http_client`, `interceptors`, `max_retries`, and `max_retry_delay_ms`. The client's attributes are `flows`, `users`, `user_emails`, `sessions`, `passwords`, `totp`, `passkeys`, `social_identities`, `groups`, and `project_config`. Requests and responses are the generated messages in `emailauthn.v1`, such as `emailauthn.v1.flow_service_pb`; a message field that is unset reads as `None`. The token verifier is `emailauthn.TokenVerifier`, or `emailauthn.AsyncTokenVerifier` for async code.

**Create a client**

```python
import os

import emailauthn

client = emailauthn.Client(
    api_key=os.environ["EMAILAUTHN_API_KEY"],
    base_url=os.environ["EMAILAUTHN_BASE_URL"],
)
```

## Start a sign-in

`FlowService.CreateFlow`, secret key.

```python
from emailauthn.v1.flow_pb import FlowIntent
from emailauthn.v1.flow_service_pb import CreateFlowRequest

created = client.flows.create_flow(
    CreateFlowRequest(
        intent=FlowIntent.SIGN_IN,
        email="ada@example.com",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
flow_name, flow_token = created.flow.name, created.flow_token
```

Response:

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_ACTIVE",
    "step": "FLOW_STEP_FIRST_FACTOR",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "factors": [
      "AUTH_FACTOR_EMAIL_CODE",
      "AUTH_FACTOR_EMAIL_LINK"
    ],
    "emailChallenge": {
      "preset": "EMAIL_PRESET_CODE_AND_LINK",
      "codeLength": 6,
      "expireTime": "2026-11-09T02:05:28.585907Z",
      "remainingAttempts": 5,
      "resendTime": "2026-11-09T01:55:58.585907Z"
    },
    "requiredAal": 1,
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
}
```

## Submit the emailed code

`FlowService.AdvanceFlow`, secret key.

```python
from emailauthn.v1.flow_pb import FlowInput
from emailauthn.v1.flow_service_pb import AdvanceFlowRequest
from protobuf import Oneof

advanced = client.flows.advance_flow(
    AdvanceFlowRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
        flow_token="ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
        action=Oneof("input", FlowInput(input=Oneof("email_code", "687020"))),
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
user = advanced.result.user
access_token, refresh_token = advanced.result.access_token, advanced.result.refresh_token
```

Response:

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_COMPLETED",
    "step": "FLOW_STEP_DONE",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "requiredAal": 1,
    "amr": [
      "email"
    ],
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "result": {
    "user": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
      "email": "ada@example.com",
      "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
      "externalId": "",
      "metadata": {},
      "customClaims": {},
      "blocked": false,
      "createTime": "2026-11-09T01:55:41.660963Z",
      "updateTime": "2026-11-09T01:55:41.660963Z",
      "lastSignInTime": "2026-11-09T01:55:41.660963Z",
      "displayName": "",
      "emails": [
        {
          "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be04-8115-74e4-ba7b-cc8079db2e6f",
          "address": "ada@example.com",
          "verifyTime": "2026-11-09T01:55:41.660963Z",
          "primary": true,
          "createTime": "2026-11-09T01:55:41.660963Z",
          "source": "USER_EMAIL_SOURCE_SIGN_IN"
        }
      ],
      "groups": [
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
      ],
      "credentials": {
        "passwordSet": false,
        "passwordChangeRequired": false,
        "totpEnrolled": false,
        "passkeyCount": 0,
        "recoveryCodesRemaining": 0,
        "mfaEnrolled": false
      }
    },
    "userCreated": true,
    "session": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
      "createTime": "2026-11-09T01:55:41.660963Z",
      "lastRefreshTime": "2026-11-09T01:55:41.660963Z",
      "expireTime": "2026-12-09T01:55:41.662087Z",
      "ipAddress": "203.0.113.7",
      "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
      "amr": [
        "email"
      ],
      "aal": 1,
      "authTime": "2026-11-09T01:55:41.660963Z",
      "oidcClientId": ""
    },
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    "accessTokenExpireTime": "2026-11-09T02:05:41.663519581Z",
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
  }
}
```

## Verify a magic link

`FlowService.VerifyEmailLink`, secret key.

```python
from emailauthn.v1.flow_service_pb import VerifyEmailLinkRequest

verified = client.flows.verify_email_link(
    VerifyEmailLinkRequest(
        link_token="ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
        flow="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
access_token, refresh_token = verified.result.access_token, verified.result.refresh_token
```

Response:

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_COMPLETED",
    "step": "FLOW_STEP_DONE",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "requiredAal": 1,
    "amr": [
      "email"
    ],
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "result": {
    "user": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
      "email": "ada@example.com",
      "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
      "externalId": "",
      "metadata": {},
      "customClaims": {},
      "blocked": false,
      "createTime": "2026-11-09T01:55:41.660963Z",
      "updateTime": "2026-11-09T01:55:41.660963Z",
      "lastSignInTime": "2026-11-09T01:55:41.660963Z",
      "displayName": "",
      "emails": [
        {
          "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be04-8115-74e4-ba7b-cc8079db2e6f",
          "address": "ada@example.com",
          "verifyTime": "2026-11-09T01:55:41.660963Z",
          "primary": true,
          "createTime": "2026-11-09T01:55:41.660963Z",
          "source": "USER_EMAIL_SOURCE_SIGN_IN"
        }
      ],
      "groups": [
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
      ],
      "credentials": {
        "passwordSet": false,
        "passwordChangeRequired": false,
        "totpEnrolled": false,
        "passkeyCount": 0,
        "recoveryCodesRemaining": 0,
        "mfaEnrolled": false
      }
    },
    "userCreated": true,
    "session": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
      "createTime": "2026-11-09T01:55:41.660963Z",
      "lastRefreshTime": "2026-11-09T01:55:41.660963Z",
      "expireTime": "2026-12-09T01:55:41.662087Z",
      "ipAddress": "203.0.113.7",
      "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
      "amr": [
        "email"
      ],
      "aal": 1,
      "authTime": "2026-11-09T01:55:41.660963Z",
      "oidcClientId": ""
    },
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    "accessTokenExpireTime": "2026-11-09T02:05:41.663519581Z",
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
  },
  "decided": false
}
```

## Authenticate an access token

`SessionService.AuthenticateSession`, secret key.

```python
from emailauthn.v1.session_service_pb import AuthenticateSessionRequest

authenticated = client.sessions.authenticate_session(
    AuthenticateSessionRequest(
        access_token="eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    )
)
user, session = authenticated.user, authenticated.session
```

Response:

```json
{
  "session": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    "createTime": "2026-11-09T01:55:41.660963Z",
    "lastRefreshTime": "2026-11-09T01:55:41.660963Z",
    "expireTime": "2026-12-09T01:55:41.662087Z",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "amr": [
      "email"
    ],
    "aal": 1,
    "authTime": "2026-11-09T01:55:41.660963Z",
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
  },
  "user": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "email": "ada@example.com",
    "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
    "externalId": "",
    "metadata": {},
    "customClaims": {},
    "blocked": false,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "updateTime": "2026-11-09T01:55:41.660963Z",
    "lastSignInTime": "2026-11-09T01:55:41.660963Z",
    "displayName": "",
    "emails": [
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be04-8115-74e4-ba7b-cc8079db2e6f",
        "address": "ada@example.com",
        "verifyTime": "2026-11-09T01:55:41.660963Z",
        "primary": true,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "source": "USER_EMAIL_SOURCE_SIGN_IN"
      },
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
        "address": "ada@work.example",
        "verifyTime": "2026-11-09T01:55:41.660963Z",
        "primary": false,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "source": "USER_EMAIL_SOURCE_SELF"
      }
    ],
    "groups": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    ],
    "credentials": {
      "passwordSet": false,
      "passwordChangeRequired": false,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

## Verify an access token

```python
import os

import emailauthn

verifier = emailauthn.TokenVerifier(os.environ["EMAILAUTHN_ISSUER"])


def verify_access_token(access_token: str) -> tuple[emailauthn.AccessTokenClaims, str, str]:
    claims = verifier.verify(access_token)
    user = emailauthn.user_name(verifier.project, claims.sub)
    session = emailauthn.session_name(verifier.project, claims.sub, claims.sid)
    return claims, user, session


claims, user, session = verify_access_token(access_token)
```

## Refresh a session

`SessionService.RefreshSession`, secret or publishable key.

```python
from emailauthn.v1.session_service_pb import RefreshSessionRequest

refreshed = client.sessions.refresh_session(
    RefreshSessionRequest(
        refresh_token="ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
access_token, refresh_token = refreshed.access_token, refreshed.refresh_token
```

Response:

```json
{
  "session": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    "createTime": "2026-11-09T01:55:41.660963Z",
    "lastRefreshTime": "2026-11-09T02:04:12.614210Z",
    "expireTime": "2026-12-09T01:55:41.662087Z",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "amr": [
      "email"
    ],
    "aal": 1,
    "authTime": "2026-11-09T01:55:41.660963Z",
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
  },
  "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
  "accessTokenExpireTime": "2026-11-09T02:14:12.616520378Z",
  "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
}
```

## Revoke a session

`SessionService.RevokeSession`, secret or publishable key.

```python
from emailauthn.v1.session_service_pb import RevokeSessionRequest
from protobuf import Oneof

revoked = client.sessions.revoke_session(
    RevokeSessionRequest(
        target=Oneof("refresh_token", "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...")
    )
)
session = revoked.session
```

Response:

```json
{
  "session": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    "createTime": "2026-11-09T01:55:41.660963Z",
    "lastRefreshTime": "2026-11-09T02:04:12.614210Z",
    "expireTime": "2026-12-09T01:55:41.662087Z",
    "revokeTime": "2026-11-09T03:10:10.253558Z",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "amr": [
      "email"
    ],
    "aal": 1,
    "authTime": "2026-11-09T01:55:41.660963Z",
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_SIGN_OUT"
  }
}
```

## Branch on the reason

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

## Verify a webhook

```python
import os
from http.server import BaseHTTPRequestHandler

from emailauthn import WEBHOOK_SIGNATURE_HEADER, WebhookSignatureError, verify_webhook
from emailauthn.v1.event_pb import EventType


class WebhookHandler(BaseHTTPRequestHandler):
    def do_POST(self) -> None:
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        try:
            event = verify_webhook(
                os.environ["EMAILAUTHN_WEBHOOK_SECRET"],
                self.headers[WEBHOOK_SIGNATURE_HEADER],
                body,
            )
        except WebhookSignatureError:
            self.send_error(400)
            return
        if event.type is EventType.USER_CREATED:
            print(event.end_user, event.email)
        self.send_response(204)
        self.end_headers()
```
