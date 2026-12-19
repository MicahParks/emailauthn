import { PasswordAtSignUp, type SignInPolicy } from "~/gen/emailauthn/admin/v1/sign_in_policy_pb";
import { EmailPreset } from "~/gen/emailauthn/v1/email_pb";
import { MfaMode } from "~/gen/emailauthn/v1/project_config_pb";
import { durationUnits, unitsDuration } from "~/ui/DurationInput";

export type PolicyFields = {
  emailEnabled: boolean;
  emailPreset: EmailPreset;
  passwordEnabled: boolean;
  passwordMinLength: string;
  passwordBreachCheck: boolean;
  passwordAtSignUp: PasswordAtSignUp;
  passkeyEnabled: boolean;
  passkeyRpId: string;
  passkeySatisfiesMfa: boolean;
  passkeyEnrollmentPrompt: boolean;
  mfa: MfaMode;
  mfaTotp: boolean;
  mfaPasskey: boolean;
  signUpsEnabled: boolean;
  autoLinkSocial: boolean;
  reauthenticationWindow: string;
  securityNotices: boolean;
  newDeviceNotices: boolean;
  oneEmailPerUser: boolean;
};

export type PolicyErrors = Partial<
  Record<
    "passwordMinLength" | "passkeyRpId" | "mfa" | "reauthenticationWindow" | "firstFactor",
    string
  >
>;

export const PASSWORD_MIN_LENGTH = { low: 8, high: 64 };
export const REAUTHENTICATION_MINUTES = { low: 1, high: 1440 };

export function policyFields(policy: SignInPolicy): PolicyFields {
  return {
    emailEnabled: policy.emailEnabled,
    emailPreset: policy.emailPreset || EmailPreset.CODE_AND_LINK,
    passwordEnabled: policy.passwordEnabled,
    passwordMinLength: String(policy.passwordMinLength),
    passwordBreachCheck: policy.passwordBreachCheck,
    passwordAtSignUp: policy.passwordAtSignUp || PasswordAtSignUp.OFF,
    passkeyEnabled: policy.passkeyEnabled,
    passkeyRpId: policy.passkeyRpId,
    passkeySatisfiesMfa: policy.passkeySatisfiesMfa,
    passkeyEnrollmentPrompt: policy.passkeyEnrollmentPrompt,
    mfa: policy.mfa || MfaMode.OFF,
    mfaTotp: policy.mfaTotp,
    mfaPasskey: policy.mfaPasskey,
    signUpsEnabled: policy.signUpsEnabled,
    autoLinkSocial: policy.autoLinkSocial,
    reauthenticationWindow: durationUnits(policy.reauthenticationWindow, "minutes"),
    securityNotices: policy.securityNotices,
    newDeviceNotices: policy.newDeviceNotices,
    oneEmailPerUser: policy.oneEmailPerUser,
  };
}

export function firstFactors(fields: PolicyFields, socialProviders: string[]): string[] {
  const factors: string[] = [];
  if (fields.emailEnabled) {
    if (fields.emailPreset !== EmailPreset.LINK_ONLY) factors.push("Email code");
    if (fields.emailPreset !== EmailPreset.CODE_ONLY) factors.push("Email link");
  }
  if (fields.passwordEnabled) factors.push("Password");
  if (fields.passkeyEnabled) factors.push("Passkey");
  return [...factors, ...socialProviders];
}

export function secondFactors(fields: PolicyFields): string[] {
  if (fields.mfa === MfaMode.OFF) return [];
  const factors: string[] = [];
  if (fields.mfaTotp) factors.push("Authenticator app");
  if (fields.mfaPasskey && fields.passkeyEnabled) factors.push("Passkey");
  return factors.length > 0 ? [...factors, "Recovery code"] : [];
}

function wholeNumber(text: string, low: number, high: number): boolean {
  if (!/^\d+$/.test(text.trim())) return false;
  const value = Number(text);
  return value >= low && value <= high;
}

const ipv4 = /^\d{1,3}(\.\d{1,3}){3}$/;
const ipv6 = /^(?=.*:)[0-9a-f:.]+$/;

export function normalizeRpId(text: string): string {
  return text.trim().toLowerCase().replace(/\.$/, "");
}

function isAddress(host: string): boolean {
  return ipv4.test(host) || ipv6.test(host);
}

function validHostname(host: string): boolean {
  if (host === "" || host.length > 253) return false;
  if (isAddress(host)) return true;
  return host.split(".").every((label) => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(label));
}

export function originHost(origin: string): string {
  try {
    return new URL(origin).hostname.replace(/^\[|\]$/g, "");
  } catch {
    return "";
  }
}

export function sameSite(origin: string, rpId: string): boolean {
  const host = originHost(origin);
  return host === rpId || (!isAddress(host) && host.endsWith(`.${rpId}`));
}

function rpIdProblem(rpId: string, origins: string[]): string | undefined {
  if (!validHostname(rpId)) {
    return "Enter a host name such as example.com: no https://, no port, and no path.";
  }
  if (!isAddress(rpId) && !rpId.includes(".") && !origins.some((o) => originHost(o) === rpId)) {
    return "A browser refuses a top-level name. Enter a domain you own.";
  }
  if (origins.length > 0 && !origins.some((origin) => sameSite(origin, rpId))) {
    return "No page of this project is on this domain. Use this instance's host, an allowed origin's host, or a parent domain of one.";
  }
}

export function hiddenBy(switched: keyof PolicyFields, saved: PolicyFields): Partial<PolicyFields> {
  if (switched === "passkeyEnabled") return { passkeyRpId: saved.passkeyRpId };
  if (switched === "passwordEnabled") return { passwordMinLength: saved.passwordMinLength };
  return {};
}

export function policyErrors(
  fields: PolicyFields,
  origins: string[],
  socialProviders: string[],
): PolicyErrors {
  const errors: PolicyErrors = {};
  if (
    fields.passwordEnabled &&
    !wholeNumber(fields.passwordMinLength, PASSWORD_MIN_LENGTH.low, PASSWORD_MIN_LENGTH.high)
  ) {
    errors.passwordMinLength = `Enter a whole number from ${PASSWORD_MIN_LENGTH.low} to ${PASSWORD_MIN_LENGTH.high}.`;
  }
  if (
    !wholeNumber(
      fields.reauthenticationWindow,
      REAUTHENTICATION_MINUTES.low,
      REAUTHENTICATION_MINUTES.high,
    )
  ) {
    errors.reauthenticationWindow = `Enter a whole number of minutes from ${REAUTHENTICATION_MINUTES.low} to ${REAUTHENTICATION_MINUTES.high} (24 hours).`;
  }
  const rpIdError =
    fields.passkeyEnabled && rpIdProblem(normalizeRpId(fields.passkeyRpId), origins);
  if (rpIdError) errors.passkeyRpId = rpIdError;
  if (fields.mfa !== MfaMode.OFF && secondFactors(fields).length === 0) {
    errors.mfa = fields.mfaPasskey
      ? "Passkeys count only while passkeys are on. Turn passkeys on, or let the authenticator app count."
      : "Choose at least one second factor that counts.";
  }
  if (firstFactors(fields, socialProviders).length === 0) {
    errors.firstFactor =
      "This would leave no way to sign in. Keep email, passwords, passkeys, or a social provider on.";
  }
  return errors;
}

export function policyMessage(fields: PolicyFields) {
  return {
    emailEnabled: fields.emailEnabled,
    emailPreset: fields.emailPreset,
    passwordEnabled: fields.passwordEnabled,
    passwordMinLength: Number(fields.passwordMinLength),
    passwordBreachCheck: fields.passwordBreachCheck,
    passwordAtSignUp: fields.passwordAtSignUp,
    passkeyEnabled: fields.passkeyEnabled,
    passkeyRpId: normalizeRpId(fields.passkeyRpId),
    passkeySatisfiesMfa: fields.passkeySatisfiesMfa,
    passkeyEnrollmentPrompt: fields.passkeyEnrollmentPrompt,
    mfa: fields.mfa,
    mfaTotp: fields.mfaTotp,
    mfaPasskey: fields.mfaPasskey,
    signUpsEnabled: fields.signUpsEnabled,
    autoLinkSocial: fields.autoLinkSocial,
    reauthenticationWindow: unitsDuration(fields.reauthenticationWindow, "minutes"),
    securityNotices: fields.securityNotices,
    newDeviceNotices: fields.newDeviceNotices,
    oneEmailPerUser: fields.oneEmailPerUser,
  };
}

export const PASSWORD_AT_SIGN_UP: [PasswordAtSignUp, string, string][] = [
  [PasswordAtSignUp.OFF, "Not asked", "New users sign up by email and may set a password later."],
  [PasswordAtSignUp.OPTIONAL, "Offered", "Asked once the address is proven. The user may skip it."],
  [
    PasswordAtSignUp.REQUIRED,
    "Required",
    "Every new user sets a password before the sign-up finishes.",
  ],
];

export const MFA_MODES = [
  {
    value: MfaMode.OFF,
    title: "Off",
    description:
      "No one is asked for a second factor at sign-in, and no one can set up an authenticator app.",
  },
  {
    value: MfaMode.OPTIONAL,
    title: "Optional",
    description: "A user may add a second factor. Those who have one are asked for it.",
  },
  {
    value: MfaMode.REQUIRED,
    title: "Required",
    description: "Every user is asked. A user with none sets one up at their next sign-in.",
  },
];
