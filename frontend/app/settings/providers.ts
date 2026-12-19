import type { MessageInitShape } from "@bufbuild/protobuf";
import type {
  EmailProvider,
  EmailProviderKind,
  EmailProviderSchema,
  MailgunRegion,
  SmtpSecurity,
} from "~/gen/emailauthn/admin/v1/email_provider_pb";

export type ProviderKind = NonNullable<EmailProvider["config"]["case"]>;

type ProviderInit = MessageInitShape<typeof EmailProviderSchema>;

export type ProviderField = {
  key: string;
  label: string;
  hint?: string;
  placeholder?: string;
  initial?: string;
  type?: "secret" | "number";
  required?: boolean;
  requiredWith?: string;
  minLength?: number;
  storedWith?: string;
  sentTo?: { fields: string[]; with: string; again: string };
  choices?: [string, string][];
};

type EventAuth = {
  fields: ProviderField[];
  save: string;
  saved: string;
  cleared?: string;
};

type ProviderSpec = {
  kind: ProviderKind;
  wire: EmailProviderKind;
  label: string;
  blurb: string;
  systemBlurb?: string;
  fields: ProviderField[];
  events?: EventAuth;
  tracking: string[];
};

const REFUSED_UNTIL_SAVED = "Events are refused until one is saved.";

export const SMTP_PORT = "587";

export const providers: ProviderSpec[] = [
  {
    kind: "resend",
    wire: 1 satisfies EmailProviderKind.RESEND,
    label: "Resend",
    blurb: "An API key with sending access.",
    fields: [{ key: "apiKey", label: "API key", type: "secret", required: true }],
    events: {
      fields: [
        {
          key: "webhookSecret",
          label: "Webhook signing secret",
          type: "secret",
          placeholder: "whsec_…",
          hint: REFUSED_UNTIL_SAVED,
        },
      ],
      save: "Save signing secret",
      saved: "Signing secret saved. Events that Resend signed with it are accepted.",
    },
    tracking: [
      "In Resend, open Webhooks and add an endpoint with this URL.",
      "Select the events email.delivered, email.bounced, email.complained, and email.suppressed.",
      "Copy the endpoint's signing secret and save it below. Only events that Resend signed with it are accepted.",
    ],
  },
  {
    kind: "ses",
    wire: 2 satisfies EmailProviderKind.SES,
    label: "Amazon SES",
    blurb: "An IAM user's access keys.",
    systemBlurb: "Access keys, or the instance's AWS role.",
    fields: [
      { key: "region", label: "Region", required: true, placeholder: "us-east-1" },
      {
        key: "accessKeyId",
        label: "Access key ID",
        required: true,
        hint: "Of an IAM user that may send through SES. A project needs the access key ID and the secret access key: it does not send with the instance's own AWS credentials.",
      },
      {
        key: "secretAccessKey",
        label: "Secret access key",
        type: "secret",
        required: true,
        storedWith: "accessKeyId",
      },
      {
        key: "configurationSet",
        label: "Configuration set",
        hint: "Optional. Delivery tracking needs one, and the ARN of the SNS topic it publishes to.",
      },
    ],
    events: {
      fields: [
        {
          key: "snsTopicArn",
          label: "SNS topic ARN",
          placeholder: "arn:aws:sns:us-east-1:123456789012:emailauthn",
          hint: "Events from any other topic are refused, and every event while this is empty.",
        },
      ],
      save: "Save topic",
      saved: "Topic saved. Its events are accepted.",
      cleared: "Topic removed. Every event is refused.",
    },
    tracking: [
      "Create an SNS topic and save its ARN below, before the next steps: until then every message is refused, the subscription's confirmation included.",
      "Add an HTTPS subscription to the topic with this URL. EmailAuthn confirms the subscription on its own.",
      "In the configuration set named above, add an event destination that publishes Delivery, Bounce, and Complaint events to the topic.",
      "SNS signs every message and EmailAuthn checks the signature, so there is no secret to enter.",
    ],
  },
  {
    kind: "mailgun",
    wire: 3 satisfies EmailProviderKind.MAILGUN,
    label: "Mailgun",
    blurb: "A sending API key and your domain.",
    fields: [
      { key: "apiKey", label: "API key", type: "secret", required: true },
      { key: "domain", label: "Sending domain", required: true, placeholder: "mg.example.com" },
      {
        key: "region",
        label: "Region",
        initial: String(1 satisfies MailgunRegion.US),
        choices: [
          [String(1 satisfies MailgunRegion.US), "US"],
          [String(2 satisfies MailgunRegion.EU), "EU"],
        ],
      },
    ],
    events: {
      fields: [
        {
          key: "webhookSigningKey",
          label: "Webhook signing key",
          type: "secret",
          hint: REFUSED_UNTIL_SAVED,
        },
      ],
      save: "Save signing key",
      saved: "Signing key saved. Events that Mailgun signed with it are accepted.",
    },
    tracking: [
      "In Mailgun, open Webhooks for your sending domain.",
      "Add this URL for Delivered Messages, Permanent Failure, and Spam Complaints.",
      "Copy the HTTP webhook signing key and save it below. Only events that Mailgun signed with it are accepted.",
    ],
  },
  {
    kind: "sendgrid",
    wire: 4 satisfies EmailProviderKind.SENDGRID,
    label: "SendGrid",
    blurb: "An API key with Mail Send access.",
    fields: [{ key: "apiKey", label: "API key", type: "secret", required: true }],
    events: {
      fields: [
        {
          key: "webhookPublicKey",
          label: "Webhook verification key",
          type: "secret",
          hint: REFUSED_UNTIL_SAVED,
        },
      ],
      save: "Save verification key",
      saved: "Verification key saved. Events that SendGrid signed are accepted.",
    },
    tracking: [
      "In SendGrid, open Settings, Mail Settings, Event Webhooks and add this URL.",
      "Select Delivered, Bounced, Dropped, and Spam Reports.",
      "Turn on signature verification and save its verification key below. Only events that SendGrid signed are accepted.",
    ],
  },
  {
    kind: "postmark",
    wire: 5 satisfies EmailProviderKind.POSTMARK,
    label: "Postmark",
    blurb: "A server API token.",
    fields: [
      { key: "serverToken", label: "Server API token", type: "secret", required: true },
      {
        key: "messageStream",
        label: "Message stream",
        placeholder: "outbound",
        hint: "Leave empty for the default transactional stream, outbound.",
      },
    ],
    events: {
      fields: [
        {
          key: "webhookUsername",
          label: "Webhook username",
          requiredWith: "webhookPassword",
          hint: "Postmark sends it with the password on every event. It cannot contain a colon. Clear it to remove both.",
        },
        {
          key: "webhookPassword",
          label: "Webhook password",
          type: "secret",
          requiredWith: "webhookUsername",
          minLength: 16,
          hint: `At least 16 characters. ${REFUSED_UNTIL_SAVED}`,
        },
      ],
      save: "Save credentials",
      saved: "Credentials saved. Events that carry them are accepted.",
      cleared: "Credentials removed. Every event is refused.",
    },
    tracking: [
      "In Postmark, open your server's message stream, then Webhooks, and add this URL.",
      "Select Delivery, Bounce, and Spam Complaint.",
      "Turn on the webhook's basic authentication with a username and a random password of your own, and save the same two below. Postmark does not sign webhooks, so only events that carry them are accepted.",
    ],
  },
  {
    kind: "smtp",
    wire: 6 satisfies EmailProviderKind.SMTP,
    label: "SMTP",
    blurb: "Any server that speaks SMTP.",
    fields: [
      { key: "host", label: "Host", required: true, placeholder: "smtp.example.com" },
      { key: "port", label: "Port", type: "number", required: true, initial: SMTP_PORT },
      {
        key: "username",
        label: "Username",
        requiredWith: "password",
        hint: "Leave empty for a server without sign-in.",
      },
      {
        key: "password",
        label: "Password",
        type: "secret",
        sentTo: {
          fields: ["host", "port", "security"],
          with: "username",
          again:
            "The server changed, so enter the password again. The stored one is never sent to a server it was not entered for.",
        },
      },
      {
        key: "security",
        label: "Security",
        initial: String(1 satisfies SmtpSecurity.STARTTLS),
        choices: [
          [String(1 satisfies SmtpSecurity.STARTTLS), "STARTTLS"],
          [String(2 satisfies SmtpSecurity.TLS), "TLS"],
          [String(3 satisfies SmtpSecurity.NONE), "None"],
        ],
      },
    ],
    tracking: [],
  },
];

export function providerSpec(kind: ProviderKind): ProviderSpec {
  return providers.find((spec) => spec.kind === kind) ?? providers[0];
}

export function providerLabel(kind: EmailProviderKind): string {
  return providers.find((spec) => spec.wire === kind)?.label ?? "";
}

function stored(provider: EmailProvider | undefined, kind: ProviderKind): Record<string, unknown> {
  return provider?.config.case === kind ? provider.config.value : {};
}

function everyField(spec: ProviderSpec): ProviderField[] {
  return spec.events ? [...spec.fields, ...spec.events.fields] : spec.fields;
}

export function providerValues(
  provider: EmailProvider | undefined,
  kind: ProviderKind,
): Record<string, string> {
  const saved = stored(provider, kind);
  return Object.fromEntries(
    everyField(providerSpec(kind)).map((field) => [
      field.key,
      field.type === "secret" ? "" : String(saved[field.key] || field.initial || ""),
    ]),
  );
}

export function storedSecret(
  provider: EmailProvider | undefined,
  kind: ProviderKind,
  field: ProviderField,
): string | undefined {
  if (field.type !== "secret" || provider?.config.case !== kind) return undefined;
  const saved = stored(provider, kind);
  const hint = saved[`${field.key}Hint`];
  if (typeof hint === "string" && hint !== "") return hint;
  const set = saved[`${field.key}Set`];
  if (typeof set === "boolean") return set ? "" : undefined;
  const implied = field.storedWith ? Boolean(saved[field.storedWith]) : field.required;
  return implied ? "" : undefined;
}

function comparable(value = ""): string {
  return value.trim().toLowerCase();
}

export function secretMoved(
  provider: EmailProvider | undefined,
  kind: ProviderKind,
  field: ProviderField,
  values: Record<string, string>,
): boolean {
  if (!field.sentTo || storedSecret(provider, kind, field) === undefined) return false;
  if (!values[field.sentTo.with]) return false;
  const saved = providerValues(provider, kind);
  return field.sentTo.fields.some((key) => comparable(values[key]) !== comparable(saved[key]));
}

export function fieldRequired(field: ProviderField, values: Record<string, string>): boolean {
  return field.requiredWith === undefined
    ? Boolean(field.required)
    : (values[field.requiredWith] ?? "") !== "";
}

export function acceptsEvents(provider: EmailProvider, kind: ProviderKind): boolean {
  const saved = stored(provider, kind);
  return (providerSpec(kind).events?.fields ?? []).every((field) =>
    field.type === "secret"
      ? storedSecret(provider, kind, field) !== undefined
      : Boolean(saved[field.key]),
  );
}

export function providerConfig(
  kind: ProviderKind,
  values: Record<string, string>,
): NonNullable<ProviderInit["config"]> {
  switch (kind) {
    case "resend":
      return { case: kind, value: { apiKey: values.apiKey, webhookSecret: values.webhookSecret } };
    case "ses":
      return {
        case: kind,
        value: {
          region: values.region,
          accessKeyId: values.accessKeyId,
          secretAccessKey: values.secretAccessKey,
          configurationSet: values.configurationSet,
          snsTopicArn: values.snsTopicArn,
        },
      };
    case "mailgun":
      return {
        case: kind,
        value: {
          apiKey: values.apiKey,
          domain: values.domain,
          region: Number(values.region) as MailgunRegion,
          webhookSigningKey: values.webhookSigningKey,
        },
      };
    case "sendgrid":
      return {
        case: kind,
        value: { apiKey: values.apiKey, webhookPublicKey: values.webhookPublicKey },
      };
    case "postmark":
      return {
        case: kind,
        value: {
          serverToken: values.serverToken,
          messageStream: values.messageStream,
          webhookUsername: values.webhookUsername,
          webhookPassword: values.webhookPassword,
        },
      };
    case "smtp":
      return {
        case: kind,
        value: {
          host: values.host,
          port: Number(values.port),
          username: values.username,
          password: values.password,
          security: Number(values.security) as SmtpSecurity,
        },
      };
  }
}
