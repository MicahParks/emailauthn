import { expect, test } from "vitest";
import { EventType } from "~/gen/emailauthn/v1/event_pb";
import { EVENT_GROUPS, wireName } from "./event-groups";

test("wireName matches the dotted event names the server sends", () => {
  const cases: Record<string, string> = {
    CHALLENGE_VERIFIED: "challenge.verified",
    USER_PRIMARY_EMAIL_CHANGED: "user.primary_email_changed",
    SIGN_IN_SUCCEEDED: "sign_in.succeeded",
    SIGN_IN_POLICY_UPDATED: "sign_in_policy.updated",
    OIDC_CLIENT_SECRET_CREATED: "oidc_client.secret_created",
    OIDC_AUTHORIZE_FAILED: "oidc.authorize_failed",
    EMAIL_MESSAGE_VIEWED: "email_message.viewed",
    EMAIL_SENT: "email.sent",
    MFA_RECOVERY_CODE_USED: "mfa.recovery_code_used",
    PERSONAL_TOKEN_REVOKED: "personal_token.revoked",
    SECURITY_EVENTS_EXPORTED: "security_events.exported",
  };
  for (const [name, want] of Object.entries(cases)) expect(wireName(name), name).toBe(want);
});

test("every event type is labeled once", () => {
  const labeled = EVENT_GROUPS.flatMap((group) => group.kinds.map((kind) => kind.name)).sort();
  const types = Object.keys(EventType)
    .filter((key) => Number.isNaN(Number(key)) && key !== "UNSPECIFIED")
    .sort();
  expect(labeled).toEqual(types);
});
