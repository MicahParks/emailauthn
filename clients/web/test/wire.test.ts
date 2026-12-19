import { readFileSync } from "node:fs";
import { describe, expect, test } from "vitest";
import { type WireMessages, procedures, timestampMs } from "../src/core/wire.js";

interface OpenApi {
  paths: Record<string, unknown>;
  components: { schemas: Record<string, { properties?: Record<string, unknown> }> };
}

const openapi = JSON.parse(readFileSync(new URL("../../../docs/openapi.json", import.meta.url), "utf8")) as OpenApi;

const fields: { [Name in keyof WireMessages]: (keyof WireMessages[Name])[] } = {
  Flow: [
    "name",
    "intent",
    "state",
    "step",
    "createTime",
    "expireTime",
    "email",
    "factors",
    "emailChallenge",
    "passkeyRequestOptions",
    "passkeyCreationOptions",
    "enrollment",
    "requiredAal",
    "amr",
    "remainingAttempts",
    "pendingSocialProvider",
    "passwordChangeReason",
    "skippable",
    "captchaRequired",
  ],
  FlowEmailChallenge: ["preset", "codeLength", "expireTime", "remainingAttempts", "resendTime"],
  FlowEnrollment: ["required", "factors"],
  FlowInput: [
    "identify",
    "sendEmail",
    "emailCode",
    "password",
    "passkeyAssertion",
    "startSocial",
    "socialResult",
    "totpCode",
    "recoveryCode",
    "newPassword",
    "beginTotpEnrollment",
    "confirmTotpEnrollment",
    "beginPasskeyRegistration",
    "passkeyRegistration",
    "skip",
    "restart",
    "cancel",
    "forgotPassword",
  ],
  SendEmailInput: ["preset", "redirectUri", "locale"],
  SignInResult: ["user", "userCreated", "session", "accessToken", "accessTokenExpireTime", "refreshToken"],
  TotpEnrollment: ["secret", "otpauthUri", "expireTime"],
  CreateFlowRequest: ["intent", "email", "sendEmail", "minAal", "locale", "captchaToken", "offerEnrollment"],
  CreateFlowResponse: ["flow", "flowToken"],
  GetFlowRequest: ["name", "flowToken"],
  GetFlowResponse: ["flow"],
  AdvanceFlowRequest: ["name", "flowToken", "input", "collect", "captchaToken"],
  AdvanceFlowResponse: ["flow", "result", "totpEnrollment", "recoveryCodes", "authorizationUri"],
  LinkApproval: ["intent", "ipAddress", "userAgent", "createTime", "approvable"],
  VerifyEmailLinkRequest: ["linkToken", "flowToken", "decision"],
  VerifyEmailLinkResponse: ["flow", "result", "approval", "decided"],
  User: ["name", "email", "emailVerifyTime", "displayName", "emails", "credentials"],
  Session: ["name", "createTime", "lastRefreshTime", "expireTime", "ipAddress", "userAgent", "current"],
  RefreshSessionRequest: ["refreshToken"],
  RefreshSessionResponse: ["session", "accessToken", "accessTokenExpireTime", "refreshToken"],
  RevokeSessionRequest: ["name", "refreshToken"],
  RevokeSessionResponse: ["session"],
  SocialProviderSummary: ["id", "kind", "displayName"],
  ProjectConfig: [
    "productName",
    "brandColor",
    "brandTextColor",
    "logoUri",
    "logoDarkUri",
    "iconUri",
    "firstFactors",
    "emailPreset",
    "password",
    "passkeys",
    "socialProviders",
    "mfa",
    "secondFactors",
    "signUpsEnabled",
    "captcha",
    "links",
    "locales",
    "reauthenticationWindow",
    "oneEmailPerUser",
  ],
  GetProjectConfigResponse: ["projectConfig"],
  UserEmail: ["name", "address", "verifyTime", "primary"],
  UserCredentials: [
    "passwordSet",
    "totpEnrolled",
    "passkeyCount",
    "recoveryCodesRemaining",
    "socialProviders",
    "mfaEnrolled",
  ],
  Passkey: ["name", "displayName", "createTime", "lastUseTime"],
  SocialIdentity: ["name", "provider", "email"],
  GetUserResponse: ["user"],
  ChangePasswordRequest: ["user", "currentPassword", "newPassword", "revokeOtherSessions"],
  BeginTotpEnrollmentResponse: ["enrollment"],
  ConfirmTotpEnrollmentRequest: ["parent", "code"],
  ConfirmTotpEnrollmentResponse: ["recoveryCodes"],
  RegenerateRecoveryCodesResponse: ["recoveryCodes"],
  BeginPasskeyRegistrationResponse: ["registration", "creationOptions"],
  FinishPasskeyRegistrationRequest: ["registration", "credential", "displayName"],
  FinishPasskeyRegistrationResponse: ["recoveryCodes"],
  ListPasskeysResponse: ["passkeys"],
  UpdatePasskeyRequest: ["passkey", "updateMask"],
  ListSocialIdentitiesResponse: ["socialIdentities"],
  ListSessionsRequest: ["parent", "pageSize", "pageToken"],
  ListSessionsResponse: ["sessions", "nextPageToken"],
  RevokeUserSessionsRequest: ["user", "keepCurrent"],
};

// The identity contract's services, until `docs/openapi.json` is generated from them. A name leaves this
// list in the change that lands it in the document, and is held to the document from then on.
const awaited = new Set<string>([]);

describe("the hand-written wire types", () => {
  for (const procedure of Object.values(procedures)) {
    test(`${procedure} is a procedure of emailauthn.v1`, () => {
      const documented = `/${procedure}` in openapi.paths;
      expect(
        documented,
        awaited.has(procedure) ? "now documented: take it off the awaited list" : "not in docs/openapi.json",
      ).toBe(!awaited.has(procedure));
    });
  }

  for (const [message, names] of Object.entries(fields)) {
    test(`${message} names fields emailauthn.v1 has`, () => {
      const schema = openapi.components.schemas[message];
      if (awaited.has(message)) {
        expect(schema, "now documented: take it off the awaited list").toBeUndefined();
        return;
      }
      expect(schema, message).toBeDefined();
      for (const name of names) expect(schema!.properties, `${message}.${name}`).toHaveProperty([name]);
    });
  }
});

describe("timestampMs", () => {
  test("parses RFC 3339 and refuses the rest", () => {
    expect(timestampMs("2026-11-09T02:05:28.585872Z")).toBe(Date.UTC(2026, 10, 9, 2, 5, 28, 585));
    expect(timestampMs(undefined)).toBeNull();
    expect(timestampMs("")).toBeNull();
    expect(timestampMs("soon")).toBeNull();
  });
});
