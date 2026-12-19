import type { EventType } from "~/gen/emailauthn/v1/event_pb";

export type Tone = "success" | "warning" | "danger" | "neutral";

type EventName = Exclude<keyof typeof EventType, "UNSPECIFIED">;

type EventKind = { name: EventName; label: string; tone: Tone };

export type EventGroup = { heading: string; instance?: boolean; kinds: EventKind[] };

export const EVENT_GROUPS: EventGroup[] = [
  {
    heading: "Sign-ins",
    kinds: [
      { name: "SIGN_IN_SUCCEEDED", label: "Sign-in succeeded", tone: "success" },
      { name: "SIGN_IN_FAILED", label: "Sign-in failed", tone: "warning" },
      { name: "SIGN_IN_BLOCKED", label: "Sign-in blocked", tone: "warning" },
      { name: "SIGN_IN_LOCKED", label: "Sign-in locked", tone: "danger" },
    ],
  },
  {
    heading: "Challenges",
    kinds: [
      { name: "CHALLENGE_CREATED", label: "Challenge created", tone: "success" },
      { name: "CHALLENGE_VERIFIED", label: "Challenge verified", tone: "success" },
      { name: "CHALLENGE_FAILED", label: "Challenge out of attempts", tone: "danger" },
    ],
  },
  {
    heading: "Sessions",
    kinds: [
      { name: "SESSION_CREATED", label: "Session created", tone: "success" },
      { name: "SESSION_REVOKED", label: "Session revoked", tone: "neutral" },
      {
        name: "SESSION_REUSE_DETECTED",
        label: "Refresh token reuse detected",
        tone: "danger",
      },
      { name: "SESSION_REAUTHENTICATED", label: "Session reauthenticated", tone: "success" },
    ],
  },
  {
    heading: "Users",
    kinds: [
      { name: "USER_CREATED", label: "User created", tone: "success" },
      { name: "USER_UPDATED", label: "User updated", tone: "neutral" },
      { name: "USER_DELETED", label: "User deleted", tone: "neutral" },
      { name: "USER_BLOCKED", label: "User blocked", tone: "warning" },
      { name: "USER_UNBLOCKED", label: "User unblocked", tone: "neutral" },
      { name: "USER_EVENTS_REDACTED", label: "User's events redacted", tone: "neutral" },
      { name: "USER_EMAIL_ADDED", label: "Address added", tone: "neutral" },
      { name: "USER_EMAIL_VERIFIED", label: "Address verified", tone: "success" },
      { name: "USER_EMAIL_REMOVED", label: "Address removed", tone: "neutral" },
      { name: "USER_PRIMARY_EMAIL_CHANGED", label: "Primary address changed", tone: "neutral" },
    ],
  },
  {
    heading: "Passwords",
    kinds: [
      { name: "PASSWORD_SET", label: "Password set", tone: "neutral" },
      { name: "PASSWORD_CHANGED", label: "Password changed", tone: "neutral" },
      { name: "PASSWORD_RESET", label: "Password reset", tone: "neutral" },
      { name: "PASSWORD_REMOVED", label: "Password removed", tone: "neutral" },
      { name: "PASSWORD_CHANGE_REQUIRED", label: "Password change required", tone: "warning" },
    ],
  },
  {
    heading: "Second factors and passkeys",
    kinds: [
      { name: "MFA_TOTP_ENROLLED", label: "Authenticator app added", tone: "success" },
      { name: "MFA_TOTP_REMOVED", label: "Authenticator app removed", tone: "neutral" },
      {
        name: "MFA_RECOVERY_CODES_GENERATED",
        label: "Recovery codes generated",
        tone: "neutral",
      },
      { name: "MFA_RECOVERY_CODE_USED", label: "Recovery code used", tone: "warning" },
      { name: "MFA_RECOVERY_CODES_REMOVED", label: "Recovery codes removed", tone: "neutral" },
      { name: "PASSKEY_REGISTERED", label: "Passkey added", tone: "success" },
      { name: "PASSKEY_REMOVED", label: "Passkey removed", tone: "neutral" },
      {
        name: "PASSKEY_SIGN_COUNT_REGRESSED",
        label: "Passkey may be cloned",
        tone: "danger",
      },
    ],
  },
  {
    heading: "Social accounts",
    kinds: [
      { name: "SOCIAL_LINKED", label: "Social account linked", tone: "success" },
      { name: "SOCIAL_UNLINKED", label: "Social account unlinked", tone: "neutral" },
    ],
  },
  {
    heading: "Groups",
    kinds: [
      { name: "GROUP_CREATED", label: "Group created", tone: "neutral" },
      { name: "GROUP_UPDATED", label: "Group updated", tone: "neutral" },
      { name: "GROUP_DELETED", label: "Group deleted", tone: "neutral" },
      { name: "GROUP_MEMBER_ADDED", label: "Group member added", tone: "neutral" },
      { name: "GROUP_MEMBER_REMOVED", label: "Group member removed", tone: "neutral" },
    ],
  },
  {
    heading: "OpenID Connect",
    kinds: [
      { name: "OIDC_AUTHORIZE_FAILED", label: "Authorization failed", tone: "warning" },
      { name: "OIDC_TOKEN_FAILED", label: "Token request failed", tone: "warning" },
      { name: "OIDC_ACCESS_DENIED", label: "Access denied by group", tone: "warning" },
      { name: "OIDC_LOGOUT", label: "Logged out", tone: "neutral" },
    ],
  },
  {
    heading: "Emails",
    kinds: [
      { name: "EMAIL_SENT", label: "Email sent", tone: "neutral" },
      { name: "EMAIL_DELIVERED", label: "Email delivered", tone: "success" },
      { name: "EMAIL_BOUNCED", label: "Email bounced", tone: "warning" },
      { name: "EMAIL_COMPLAINED", label: "Spam complaint", tone: "danger" },
      { name: "EMAIL_FAILED", label: "Email failed to send", tone: "danger" },
    ],
  },
  {
    heading: "Team",
    kinds: [
      { name: "MEMBER_ADDED", label: "Member added", tone: "neutral" },
      { name: "MEMBER_UPDATED", label: "Member's role changed", tone: "neutral" },
      { name: "MEMBER_REMOVED", label: "Member removed", tone: "neutral" },
      { name: "INVITATION_CREATED", label: "Invitation sent", tone: "neutral" },
      { name: "INVITATION_ACCEPTED", label: "Invitation accepted", tone: "success" },
      { name: "INVITATION_DELETED", label: "Invitation withdrawn", tone: "neutral" },
    ],
  },
  {
    heading: "Project settings",
    kinds: [
      { name: "PROJECT_CREATED", label: "Project created", tone: "neutral" },
      { name: "PROJECT_UPDATED", label: "Project updated", tone: "neutral" },
      { name: "PROJECT_DELETED", label: "Project deleted", tone: "warning" },
      { name: "SIGN_IN_POLICY_UPDATED", label: "Sign-in methods changed", tone: "neutral" },
      { name: "SOCIAL_PROVIDER_CREATED", label: "Social provider added", tone: "neutral" },
      { name: "SOCIAL_PROVIDER_UPDATED", label: "Social provider changed", tone: "neutral" },
      { name: "SOCIAL_PROVIDER_DELETED", label: "Social provider deleted", tone: "neutral" },
      { name: "API_KEY_CREATED", label: "API key created", tone: "neutral" },
      { name: "API_KEY_UPDATED", label: "API key renamed", tone: "neutral" },
      { name: "API_KEY_REVOKED", label: "API key revoked", tone: "neutral" },
      { name: "OIDC_CLIENT_CREATED", label: "OIDC client created", tone: "neutral" },
      { name: "OIDC_CLIENT_UPDATED", label: "OIDC client changed", tone: "neutral" },
      { name: "OIDC_CLIENT_DELETED", label: "OIDC client deleted", tone: "neutral" },
      { name: "OIDC_CLIENT_SECRET_CREATED", label: "OIDC client secret created", tone: "neutral" },
      { name: "OIDC_CLIENT_SECRET_DELETED", label: "OIDC client secret deleted", tone: "neutral" },
      { name: "WEBHOOK_ENDPOINT_CREATED", label: "Webhook endpoint created", tone: "neutral" },
      { name: "WEBHOOK_ENDPOINT_UPDATED", label: "Webhook endpoint changed", tone: "neutral" },
      { name: "WEBHOOK_ENDPOINT_DELETED", label: "Webhook endpoint deleted", tone: "neutral" },
      {
        name: "WEBHOOK_ENDPOINT_SECRET_ROTATED",
        label: "Webhook secret rotated",
        tone: "neutral",
      },
      { name: "SIGNING_KEY_ROTATED", label: "Signing key rotated", tone: "neutral" },
      { name: "EMAIL_PROVIDER_UPDATED", label: "Email provider changed", tone: "neutral" },
      { name: "EMAIL_PROVIDER_DELETED", label: "Email provider removed", tone: "neutral" },
      { name: "EMAIL_PROVIDER_TESTED", label: "Email provider tested", tone: "neutral" },
      { name: "BRANDING_UPDATED", label: "Email design changed", tone: "neutral" },
      { name: "ABUSE_RULES_UPDATED", label: "Abuse rules changed", tone: "neutral" },
      { name: "SUPPRESSION_CREATED", label: "Address suppressed", tone: "neutral" },
      { name: "SUPPRESSION_DELETED", label: "Suppression removed", tone: "neutral" },
    ],
  },
  {
    heading: "Data access",
    kinds: [
      { name: "USERS_EXPORTED", label: "Users exported", tone: "neutral" },
      { name: "EMAIL_MESSAGE_VIEWED", label: "Stored email opened", tone: "neutral" },
      { name: "SECURITY_EVENTS_EXPORTED", label: "Security events exported", tone: "neutral" },
    ],
  },
  {
    heading: "Instance",
    instance: true,
    kinds: [
      { name: "ACCOUNT_CREATED", label: "Account created", tone: "neutral" },
      { name: "ACCOUNT_UPDATED", label: "Account updated", tone: "neutral" },
      { name: "ACCOUNT_DELETED", label: "Account deleted", tone: "neutral" },
      { name: "PERSONAL_TOKEN_CREATED", label: "Access token created", tone: "neutral" },
      { name: "PERSONAL_TOKEN_REVOKED", label: "Access token revoked", tone: "neutral" },
      { name: "MCP_CONNECTION_APPROVED", label: "Agent connected", tone: "neutral" },
      { name: "MCP_CONNECTION_DELETED", label: "Agent disconnected", tone: "neutral" },
      { name: "INSTANCE_STARTED", label: "Instance started", tone: "neutral" },
      { name: "INSTANCE_CONFIG_CHANGED", label: "Configuration changed", tone: "warning" },
      { name: "LICENSE_CHANGED", label: "License changed", tone: "neutral" },
      { name: "ENCRYPTION_KEY_FORGOTTEN", label: "Encryption key forgotten", tone: "danger" },
    ],
  },
];

const multiWordResources = [
  "sign_in_policy",
  "sign_in",
  "api_key",
  "email_provider",
  "abuse_rules",
  "social_provider",
  "oidc_client",
  "webhook_endpoint",
  "signing_key",
  "email_message",
  "security_events",
  "personal_token",
  "mcp_connection",
  "encryption_key",
];

export function wireName(name: string): string {
  const text = name.toLowerCase();
  const resource =
    multiWordResources.find((candidate) => text.startsWith(`${candidate}_`)) ?? text.split("_")[0];
  return text.length > resource.length ? `${resource}.${text.slice(resource.length + 1)}` : text;
}
