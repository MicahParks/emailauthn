import { describe, expect, test } from "vitest";
import { EmailauthnError, endsSession, errorFromResponse } from "../src/core/errors.js";
import { flowError } from "../src/core/flow/machine.js";
import { errorInfoDetail, reasonError, retryInfoDetail } from "./helpers.js";

describe("errorFromResponse", () => {
  const cases: Record<string, { status: number; body: unknown; want: Partial<EmailauthnError> }> = {
    "a reason from the ErrorInfo detail": {
      status: 400,
      body: { code: "failed_precondition", message: "wrong", details: [errorInfoDetail("CODE_INCORRECT")] },
      want: { code: "failed_precondition", reason: "CODE_INCORRECT", message: "wrong", status: 400 },
    },
    "the retry delay beside the reason": {
      status: 429,
      body: { code: "resource_exhausted", details: [errorInfoDetail("RATE_LIMITED"), retryInfoDetail(1, 500_000_000)] },
      want: { code: "resource_exhausted", reason: "RATE_LIMITED", retryDelayMs: 1500 },
    },
    "what the reason comes with": {
      status: 400,
      body: {
        code: "invalid_argument",
        details: [errorInfoDetail("PASSWORD_TOO_WEAK", "emailauthn.com", { rule: "min_length", min_length: "12" })],
      },
      want: { reason: "PASSWORD_TOO_WEAK", metadata: { rule: "min_length", min_length: "12" } },
    },
    "a reason that comes with nothing": {
      status: 400,
      body: { code: "failed_precondition", details: [errorInfoDetail("CODE_INCORRECT")] },
      want: { reason: "CODE_INCORRECT", metadata: {} },
    },
    "a long retry delay": {
      status: 429,
      body: { code: "resource_exhausted", details: [retryInfoDetail(3599), errorInfoDetail("RATE_LIMITED")] },
      want: { reason: "RATE_LIMITED", retryDelayMs: 3_599_000 },
    },
    "another domain's reason is not ours": {
      status: 400,
      body: { code: "internal", details: [errorInfoDetail("CODE_INCORRECT", "example.com")] },
      want: { code: "internal", reason: "" },
    },
    "a detail that is not base64 Protobuf": {
      status: 400,
      body: { code: "internal", details: [{ type: "google.rpc.ErrorInfo", value: "!!" }, { type: 1 }, null] },
      want: { code: "internal", reason: "" },
    },
    "a truncated detail": {
      status: 400,
      body: { code: "internal", details: [{ type: "google.rpc.ErrorInfo", value: "CgX/" }] },
      want: { code: "internal", reason: "" },
    },
    "a body that is not a Connect error": {
      status: 503,
      body: "<html>",
      want: { code: "unavailable", reason: "", message: "HTTP 503", status: 503 },
    },
    "no body and an unmapped status": {
      status: 418,
      body: undefined,
      want: { code: "unknown", reason: "" },
    },
  };
  for (const [name, { status, body, want }] of Object.entries(cases)) {
    test(name, () => {
      expect(errorFromResponse(status, body)).toMatchObject(want);
    });
  }
});

describe("endsSession", () => {
  const cases: Record<string, { error: unknown; want: boolean }> = {
    REFRESH_TOKEN_INVALID: { error: reasonError("REFRESH_TOKEN_INVALID"), want: true },
    REFRESH_TOKEN_REUSED: { error: reasonError("REFRESH_TOKEN_REUSED"), want: true },
    SESSION_REVOKED: { error: reasonError("SESSION_REVOKED"), want: true },
    SESSION_EXPIRED: { error: reasonError("SESSION_EXPIRED"), want: true },
    USER_BLOCKED: { error: reasonError("USER_BLOCKED"), want: true },
    "a rate limit": { error: reasonError("RATE_LIMITED"), want: false },
    "a key the instance refuses": { error: reasonError("API_KEY_INVALID"), want: false },
    "a failed fetch": { error: new TypeError("Failed to fetch"), want: false },
  };
  for (const [name, { error, want }] of Object.entries(cases)) {
    test(name, () => {
      expect(endsSession(error)).toBe(want);
    });
  }
});

describe("flowError", () => {
  const cases: Record<string, { error: unknown; want: string }> = {
    CODE_INCORRECT: { error: reasonError("CODE_INCORRECT"), want: "errorCodeIncorrect" },
    CHALLENGE_FAILED: { error: reasonError("CHALLENGE_FAILED"), want: "errorChallengeFailed" },
    CHALLENGE_EXPIRED: { error: reasonError("CHALLENGE_EXPIRED"), want: "errorChallengeExpired" },
    CHALLENGE_ALREADY_VERIFIED: { error: reasonError("CHALLENGE_ALREADY_VERIFIED"), want: "errorChallengeUsed" },
    RATE_LIMITED: { error: reasonError("RATE_LIMITED"), want: "errorRateLimited" },
    EMAIL_INVALID: { error: reasonError("EMAIL_INVALID"), want: "errorEmailInvalid" },
    EMAIL_SEND_FAILED: { error: reasonError("EMAIL_SEND_FAILED"), want: "errorEmailSend" },
    EMAIL_PROVIDER_NOT_CONFIGURED: { error: reasonError("EMAIL_PROVIDER_NOT_CONFIGURED"), want: "errorEmailSend" },
    EMAIL_NOT_ALLOWED: { error: reasonError("EMAIL_NOT_ALLOWED"), want: "errorEmailNotAllowed" },
    CAPTCHA_REQUIRED: { error: reasonError("CAPTCHA_REQUIRED"), want: "errorCaptcha" },
    CAPTCHA_FAILED: { error: reasonError("CAPTCHA_FAILED"), want: "errorCaptcha" },
    // The instance answers these two to a browser only once the user proved who it is.
    USER_BLOCKED: { error: reasonError("USER_BLOCKED", "permission_denied"), want: "errorUserBlocked" },
    SIGN_UPS_DISABLED: { error: reasonError("SIGN_UPS_DISABLED"), want: "errorSignUpsDisabled" },
    PASSWORD_INCORRECT: { error: reasonError("PASSWORD_INCORRECT"), want: "errorPasswordIncorrect" },
    PASSWORD_BREACHED: { error: reasonError("PASSWORD_BREACHED"), want: "errorPasswordBreached" },
    "a password under the project's length": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "min_length" }),
      want: "errorPasswordShort",
    },
    "a password over the project's length": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "max_length" }),
      want: "errorPasswordLong",
    },
    "a common password": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "common" }),
      want: "errorPasswordCommon",
    },
    "a repetitive password": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "repetitive" }),
      want: "errorPasswordRepetitive",
    },
    "a password made of the address": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "context" }),
      want: "errorPasswordContext",
    },
    "a password weak by a rule a newer instance added": {
      error: reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "entropy" }),
      want: "errorPasswordWeak",
    },
    TOO_MANY_ATTEMPTS: { error: reasonError("TOO_MANY_ATTEMPTS", "resource_exhausted"), want: "errorTooManyAttempts" },
    TOTP_INCORRECT: { error: reasonError("TOTP_INCORRECT"), want: "errorTotpIncorrect" },
    TOTP_ENROLLMENT_EXPIRED: {
      error: reasonError("TOTP_ENROLLMENT_EXPIRED", "failed_precondition"),
      want: "errorTotpSetupExpired",
    },
    RECOVERY_CODE_INCORRECT: { error: reasonError("RECOVERY_CODE_INCORRECT"), want: "errorRecoveryCodeIncorrect" },
    PASSKEY_INVALID: { error: reasonError("PASSKEY_INVALID"), want: "errorPasskeyInvalid" },
    PASSKEY_ALREADY_REGISTERED: { error: reasonError("PASSKEY_ALREADY_REGISTERED"), want: "errorPasskeyExists" },
    SOCIAL_PROVIDER_ERROR: { error: reasonError("SOCIAL_PROVIDER_ERROR"), want: "errorSocialFailed" },
    SOCIAL_EMAIL_MISSING: { error: reasonError("SOCIAL_EMAIL_MISSING"), want: "errorSocialEmail" },
    SOCIAL_IDENTITY_IN_USE: { error: reasonError("SOCIAL_IDENTITY_IN_USE"), want: "errorSocialInUse" },
    EMAIL_ALREADY_IN_USE: { error: reasonError("EMAIL_ALREADY_IN_USE"), want: "errorEmailInUse" },
    PRIMARY_EMAIL_REQUIRED: { error: reasonError("PRIMARY_EMAIL_REQUIRED"), want: "errorPrimaryEmail" },
    LAST_SIGN_IN_METHOD: { error: reasonError("LAST_SIGN_IN_METHOD"), want: "errorLastSignInMethod" },
    LIMIT_REACHED: { error: reasonError("LIMIT_REACHED", "resource_exhausted"), want: "errorLimitReached" },
    "a suppressed address says nothing of it": { error: reasonError("EMAIL_SUPPRESSED"), want: "errorUnavailable" },
    "a refused origin": { error: reasonError("ORIGIN_NOT_ALLOWED", "permission_denied"), want: "errorUnavailable" },
    "a reason a newer instance added": { error: reasonError("SOMETHING_NEW"), want: "errorUnavailable" },
    "a request that never arrived": {
      error: new EmailauthnError({ code: "unavailable", message: "offline" }),
      want: "errorNetwork",
    },
    "an instance that is down": {
      error: new EmailauthnError({ code: "unavailable", message: "HTTP 503", status: 503 }),
      want: "errorUnavailable",
    },
    "anything thrown": { error: new Error("boom"), want: "errorUnavailable" },
  };
  for (const [name, { error, want }] of Object.entries(cases)) {
    test(name, () => {
      expect(flowError(error).message).toBe(want);
    });
  }

  test("keeps the server's words for the developer", () => {
    expect(flowError(reasonError("ORIGIN_NOT_ALLOWED"))).toEqual({
      reason: "ORIGIN_NOT_ALLOWED",
      code: "failed_precondition",
      message: "errorUnavailable",
      detail: "the server says ORIGIN_NOT_ALLOWED",
    });
  });
});
