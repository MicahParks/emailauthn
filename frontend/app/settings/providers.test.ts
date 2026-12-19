import { create } from "@bufbuild/protobuf";
import { expect, test } from "vitest";
import { EmailProviderSchema } from "~/gen/emailauthn/admin/v1/email_provider_pb";
import {
  fieldRequired,
  providers,
  providerSpec,
  providerValues,
  secretMoved,
  type ProviderKind,
} from "./providers";

function requiredFields(kind: ProviderKind, values: Record<string, string>): string[] {
  const { fields, events } = providerSpec(kind);
  return [...fields, ...(events?.fields ?? [])]
    .filter((field) => fieldRequired(field, values))
    .map((field) => field.key);
}

test.each<[string, ProviderKind, Record<string, string>, string[]]>([
  ["SMTP without sign-in", "smtp", {}, ["host", "port"]],
  ["an SMTP password", "smtp", { password: "secret" }, ["host", "port", "username"]],
  ["an SMTP username alone", "smtp", { username: "mailer" }, ["host", "port"]],
  ["no Postmark credentials", "postmark", {}, ["serverToken"]],
  [
    "a Postmark webhook password",
    "postmark",
    { webhookPassword: "secret" },
    ["serverToken", "webhookUsername"],
  ],
  [
    "a Postmark webhook username",
    "postmark",
    { webhookUsername: "hooks" },
    ["serverToken", "webhookPassword"],
  ],
])("%s requires its fields", (_, kind, values, want) => {
  expect(requiredFields(kind, values)).toEqual(want);
});

test.each(providers)("$kind names only its own fields", ({ fields, events }) => {
  const all = [...fields, ...(events?.fields ?? [])];
  const named = all.flatMap(({ requiredWith, storedWith, sentTo }) => [
    requiredWith,
    storedWith,
    sentTo?.with,
    ...(sentTo?.fields ?? []),
  ]);
  const keys: (string | undefined)[] = all.map((field) => field.key);
  expect(named.filter((key) => key !== undefined && !keys.includes(key))).toEqual([]);
});

test.each<[string, Record<string, string>, boolean]>([
  ["nothing changed", {}, false],
  ["the host in capitals", { host: "SMTP.example.com" }, false],
  ["another host", { host: "smtp.example.net" }, true],
  ["another port", { port: "465" }, true],
  ["another username", { username: "postmaster" }, false],
  ["another host without sign-in", { host: "relay.example.net", username: "" }, false],
])("%s moves the stored SMTP password: %s", (_, change, want) => {
  const provider = create(EmailProviderSchema, {
    config: {
      case: "smtp",
      value: { host: "smtp.example.com", port: 587, username: "mailer", passwordSet: true },
    },
  });
  const password = providerSpec("smtp").fields.find((field) => field.key === "password")!;
  const values = { ...providerValues(provider, "smtp"), ...change };
  expect(secretMoved(provider, "smtp", password, values)).toBe(want);
});
