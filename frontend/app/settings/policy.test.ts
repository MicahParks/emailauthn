import { expect, test } from "vitest";
import { PasswordAtSignUp } from "~/gen/emailauthn/admin/v1/sign_in_policy_pb";
import { EmailPreset } from "~/gen/emailauthn/v1/email_pb";
import { MfaMode } from "~/gen/emailauthn/v1/project_config_pb";
import {
  firstFactors,
  hiddenBy,
  normalizeRpId,
  policyErrors,
  sameSite,
  secondFactors,
  type PolicyFields,
} from "./policy";

const defaults: PolicyFields = {
  emailEnabled: true,
  emailPreset: EmailPreset.CODE_AND_LINK,
  passwordEnabled: false,
  passwordMinLength: "15",
  passwordBreachCheck: false,
  passwordAtSignUp: PasswordAtSignUp.OFF,
  passkeyEnabled: false,
  passkeyRpId: "example.com",
  passkeySatisfiesMfa: true,
  passkeyEnrollmentPrompt: true,
  mfa: MfaMode.OFF,
  mfaTotp: true,
  mfaPasskey: true,
  signUpsEnabled: true,
  autoLinkSocial: true,
  reauthenticationWindow: "10",
  securityNotices: true,
  newDeviceNotices: false,
  oneEmailPerUser: true,
};

const origins = ["https://auth.example.com", "https://app.example.com", "https://shop.example.net"];

test("first factors follow the preset, the methods, and the enabled providers", () => {
  const cases: Record<string, { fields: Partial<PolicyFields>; social: string[]; want: string[] }> =
    {
      defaults: { fields: {}, social: [], want: ["Email code", "Email link"] },
      "code only": {
        fields: { emailPreset: EmailPreset.CODE_ONLY },
        social: [],
        want: ["Email code"],
      },
      "link only with a password": {
        fields: { emailPreset: EmailPreset.LINK_ONLY, passwordEnabled: true },
        social: [],
        want: ["Email link", "Password"],
      },
      "email off": {
        fields: { emailEnabled: false, passkeyEnabled: true },
        social: ["Google"],
        want: ["Passkey", "Google"],
      },
      nothing: { fields: { emailEnabled: false }, social: [], want: [] },
    };
  for (const [name, { fields, social, want }] of Object.entries(cases)) {
    expect(firstFactors({ ...defaults, ...fields }, social), name).toEqual(want);
  }
});

test("second factors count only what a user can enroll", () => {
  const cases: Record<string, { fields: Partial<PolicyFields>; want: string[] }> = {
    off: { fields: {}, want: [] },
    "optional, app only while passkeys are off": {
      fields: { mfa: MfaMode.OPTIONAL },
      want: ["Authenticator app", "Recovery code"],
    },
    "required with passkeys on": {
      fields: { mfa: MfaMode.REQUIRED, passkeyEnabled: true },
      want: ["Authenticator app", "Passkey", "Recovery code"],
    },
    "passkeys counted but off": {
      fields: { mfa: MfaMode.REQUIRED, mfaTotp: false },
      want: [],
    },
  };
  for (const [name, { fields, want }] of Object.entries(cases)) {
    expect(secondFactors({ ...defaults, ...fields }), name).toEqual(want);
  }
});

test("the RP ID is normalized as the server does", () => {
  expect(normalizeRpId("  Example.COM. ")).toBe("example.com");
});

test("an origin is same-site on the RP ID or under it", () => {
  const cases: Record<string, { origin: string; rpId: string; want: boolean }> = {
    equal: { origin: "https://example.com", rpId: "example.com", want: true },
    subdomain: { origin: "https://app.example.com:8443", rpId: "example.com", want: true },
    "another site": { origin: "https://shop.example.net", rpId: "example.com", want: false },
    "a suffix that is not a label": {
      origin: "https://notexample.com",
      rpId: "example.com",
      want: false,
    },
    "an address never has a parent": { origin: "http://10.0.0.7", rpId: "0.7", want: false },
    localhost: { origin: "http://localhost:5176", rpId: "localhost", want: true },
  };
  for (const [name, { origin, rpId, want }] of Object.entries(cases)) {
    expect(sameSite(origin, rpId), name).toBe(want);
  }
});

test("errors name the field that must change", () => {
  const cases: Record<
    string,
    { fields: Partial<PolicyFields>; social?: string[]; want: string[] }
  > = {
    defaults: { fields: {}, want: [] },
    "length below the floor": {
      fields: { passwordEnabled: true, passwordMinLength: "7" },
      want: ["passwordMinLength"],
    },
    "length ignored while passwords are off": { fields: { passwordMinLength: "7" }, want: [] },
    "length not a whole number": {
      fields: { passwordEnabled: true, passwordMinLength: "12.5" },
      want: ["passwordMinLength"],
    },
    "window past a day": {
      fields: { reauthenticationWindow: "1441" },
      want: ["reauthenticationWindow"],
    },
    "RP ID with a scheme": {
      fields: { passkeyEnabled: true, passkeyRpId: "https://example.com" },
      want: ["passkeyRpId"],
    },
    "RP ID no page is on": {
      fields: { passkeyEnabled: true, passkeyRpId: "example.org" },
      want: ["passkeyRpId"],
    },
    "RP ID that is a top-level name": {
      fields: { passkeyEnabled: true, passkeyRpId: "com" },
      want: ["passkeyRpId"],
    },
    "RP ID of one origin": {
      fields: { passkeyEnabled: true, passkeyRpId: "app.example.com" },
      want: [],
    },
    "RP ID ignored while passkeys are off": { fields: { passkeyRpId: "example.org" }, want: [] },
    "MFA with nothing to enroll": {
      fields: { mfa: MfaMode.REQUIRED, mfaTotp: false },
      want: ["mfa"],
    },
    "no first factor": { fields: { emailEnabled: false }, want: ["firstFactor"] },
    "a social provider is a way in": {
      fields: { emailEnabled: false },
      social: ["Google"],
      want: [],
    },
  };
  for (const [name, { fields, social = [], want }] of Object.entries(cases)) {
    const errors = policyErrors({ ...defaults, ...fields }, origins, social);
    expect(Object.keys(errors), name).toEqual(want);
  }
});

test("an RP ID is read as a host name, an address, or neither", () => {
  const cases: Record<string, { rpId: string; want: RegExp | undefined }> = {
    "a URL": { rpId: "https://example.com/login", want: /^Enter a host name/ },
    "a host and port": { rpId: "example.com:8443", want: /^Enter a host name/ },
    "an IPv6 address no page is on": { rpId: "2001:db8::1", want: /^No page of this project/ },
    "an origin's parent domain": { rpId: "example.com", want: undefined },
  };
  for (const [name, { rpId, want }] of Object.entries(cases)) {
    const fields = { ...defaults, passkeyEnabled: true, passkeyRpId: rpId };
    const error = policyErrors(fields, origins, []).passkeyRpId;
    if (want) expect(error, name).toMatch(want);
    else expect(error, name).toBeUndefined();
  }
});

test("a method turned off puts back the saved value of the field it hides", () => {
  expect(hiddenBy("passkeyEnabled", defaults)).toEqual({ passkeyRpId: "example.com" });
  expect(hiddenBy("passwordEnabled", defaults)).toEqual({ passwordMinLength: "15" });
  expect(hiddenBy("emailEnabled", defaults)).toEqual({});
});
