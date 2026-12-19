import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import type { Tone } from "~/data/event-groups";
import { EmailPurpose } from "~/gen/emailauthn/admin/v1/branding_pb";
import { EmailStatus, type EmailMessage } from "~/gen/emailauthn/admin/v1/email_message_pb";

export type LoggedEmail = Omit<EmailMessage, "$typeName" | "status" | "provider"> & {
  status: number;
  provider: number;
};

export const EMAIL_STATUSES: { status: EmailStatus; label: string; tone: Tone; meaning: string }[] =
  [
    {
      status: EmailStatus.CAPTURED,
      label: "Captured",
      tone: "neutral",
      meaning: "Kept in the log, not sent.",
    },
    {
      status: EmailStatus.PENDING,
      label: "Sending",
      tone: "neutral",
      meaning: "Handed to the provider, which has not answered.",
    },
    {
      status: EmailStatus.SENT,
      label: "Sent",
      tone: "neutral",
      meaning: "Accepted by the provider.",
    },
    {
      status: EmailStatus.DELIVERED,
      label: "Delivered",
      tone: "success",
      meaning: "The receiving server took it.",
    },
    {
      status: EmailStatus.BOUNCED,
      label: "Bounced",
      tone: "warning",
      meaning: "The receiving server rejected it.",
    },
    {
      status: EmailStatus.COMPLAINED,
      label: "Complained",
      tone: "danger",
      meaning: "The recipient marked it as spam.",
    },
    {
      status: EmailStatus.FAILED,
      label: "Failed",
      tone: "danger",
      meaning: "The provider refused it.",
    },
  ];

export function EmailStatusBadge({ status }: { status: number }) {
  const known = EMAIL_STATUSES.find((candidate) => candidate.status === status);
  return (
    <wa-badge variant={known?.tone ?? "neutral"} appearance="filled">
      {known?.label ?? "Unknown"}
    </wa-badge>
  );
}

const purposes: Record<number, string> = {
  [EmailPurpose.SIGN_IN]: "Sign in",
  [EmailPurpose.SIGN_UP]: "Sign up",
  [EmailPurpose.VERIFY_EMAIL]: "Verify email",
  [EmailPurpose.RESET_PASSWORD]: "Reset password",
  [EmailPurpose.REAUTHENTICATE]: "Reauthenticate",
  [EmailPurpose.CONFIRM_LINK]: "Link social account",
  [EmailPurpose.INVITATION]: "Invitation",
  [EmailPurpose.SECURITY_NOTICE]: "Security notice",
};

export function emailPurposeLabel(purpose: EmailPurpose): string {
  return purposes[purpose] ?? "";
}

export function isInvitation(email: Pick<LoggedEmail, "purpose">): boolean {
  return email.purpose === EmailPurpose.INVITATION;
}
