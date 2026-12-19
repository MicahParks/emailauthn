import { EmailPurpose, type TemplateCopy } from "~/gen/emailauthn/admin/v1/branding_pb";
import { SecurityNoticeKind } from "~/gen/emailauthn/dashboard/v1/branding_pb";
import { EmailPreset } from "~/gen/emailauthn/v1/email_pb";

export const copyFields = [
  { key: "subject", label: "Subject", note: "Every email. The only string that takes {code}." },
  {
    key: "preheader",
    label: "Preheader",
    note: "Every email. The preview text an inbox shows after the subject.",
  },
  { key: "heading", label: "Heading", note: "Every email." },
  { key: "body", label: "Body", note: "Code and link, code only.", long: true },
  {
    key: "linkBody",
    label: "Link body",
    note: "Link only, where it takes the place of the body.",
    long: true,
  },
  {
    key: "codeCaption",
    label: "Code caption",
    note: "Code and link, code only. The line above the code.",
  },
  { key: "buttonLabel", label: "Button label", note: "Code and link, link only." },
  { key: "linkCaption", label: "Link caption", note: "Code and link. The line above the button." },
  {
    key: "linkFallback",
    label: "Link fallback",
    note: "Link only. Introduces the bare link beneath the button.",
  },
  { key: "expiryNote", label: "Expiry note", note: "Every email." },
  { key: "safetyNote", label: "Safety note", note: "Every email.", long: true },
] as const;

type CopyKey = (typeof copyFields)[number]["key"];

export type CopyStrings = Record<CopyKey, string>;

export type CopyEdits = Record<string, Partial<CopyStrings>>;

export type CopyEdit = (current: Partial<CopyStrings>) => Partial<CopyStrings>;

export function draftCopy(
  copy: TemplateCopy,
  builtIn: TemplateCopy | undefined,
  edits: Partial<CopyStrings> | undefined,
) {
  const saved = Object.fromEntries(
    copyFields.map(({ key }) => [key, builtIn && copy[key] !== builtIn[key] ? copy[key] : ""]),
  ) as CopyStrings;
  const strings = { ...saved, ...edits };
  return { strings, dirty: copyFields.some(({ key }) => strings[key] !== saved[key]) };
}

export const purposes = [
  EmailPurpose.SIGN_IN,
  EmailPurpose.SIGN_UP,
  EmailPurpose.VERIFY_EMAIL,
  EmailPurpose.RESET_PASSWORD,
  EmailPurpose.REAUTHENTICATE,
  EmailPurpose.CONFIRM_LINK,
  EmailPurpose.INVITATION,
  EmailPurpose.SECURITY_NOTICE,
];

export const notices = [
  { kind: SecurityNoticeKind.PASSWORD_CHANGED, label: "Password changed" },
  { kind: SecurityNoticeKind.PASSWORD_REMOVED, label: "Password removed" },
  { kind: SecurityNoticeKind.EMAIL_ADDED, label: "Address added" },
  { kind: SecurityNoticeKind.EMAIL_REMOVED, label: "Address removed" },
  { kind: SecurityNoticeKind.EMAIL_CHANGED, label: "Address changed" },
  { kind: SecurityNoticeKind.PRIMARY_EMAIL_CHANGED, label: "Primary address changed" },
  { kind: SecurityNoticeKind.TOTP_ENROLLED, label: "Authenticator app added" },
  { kind: SecurityNoticeKind.TOTP_REMOVED, label: "Authenticator app removed" },
  { kind: SecurityNoticeKind.RECOVERY_CODE_USED, label: "Recovery code used" },
  { kind: SecurityNoticeKind.RECOVERY_CODES_REGENERATED, label: "Recovery codes regenerated" },
  { kind: SecurityNoticeKind.PASSKEY_ADDED, label: "Passkey added" },
  { kind: SecurityNoticeKind.PASSKEY_REMOVED, label: "Passkey removed" },
  { kind: SecurityNoticeKind.SOCIAL_LINKED, label: "Social account linked" },
  { kind: SecurityNoticeKind.SOCIAL_UNLINKED, label: "Social account unlinked" },
  { kind: SecurityNoticeKind.NEW_DEVICE, label: "Sign-in from a new device" },
];

export const presets = [
  {
    value: EmailPreset.CODE_AND_LINK,
    title: "Code and link",
    short: "Code and link",
    badge: "Recommended",
    description:
      "A code to type and a link to click. It works wherever the email is opened, so choose it unless you have a reason not to.",
  },
  {
    value: EmailPreset.CODE_ONLY,
    title: "Code only",
    short: "Code",
    description:
      "For a native app, a terminal, or a kiosk, where a link would open in the wrong place.",
  },
  {
    value: EmailPreset.LINK_ONLY,
    title: "Link only",
    short: "Link",
    description:
      "One click and nothing to type, for people who read email on the device they sign in on. It needs a redirect URI under API keys.",
  },
];

const fixedPresets: Partial<Record<EmailPurpose, EmailPreset>> = {
  [EmailPurpose.CONFIRM_LINK]: EmailPreset.CODE_ONLY,
  [EmailPurpose.INVITATION]: EmailPreset.LINK_ONLY,
};

export function fixedPreset(purpose: EmailPurpose) {
  const fixed = presets.find((preset) => preset.value === fixedPresets[purpose]);
  return fixed && { value: fixed.value, always: `always ${fixed.title.toLowerCase()}` };
}

export type DesignView = {
  preset: EmailPreset;
  purpose: EmailPurpose;
  notice: SecurityNoticeKind;
  locale: string;
};

export function isNotice(view: DesignView): boolean {
  return view.purpose === EmailPurpose.SECURITY_NOTICE;
}

const languages = new Intl.DisplayNames(undefined, { type: "language" });

export function localeLabel(locale: string): string {
  return `${languages.of(locale) ?? locale} (${locale})`;
}
