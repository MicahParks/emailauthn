import type { Locator, Page } from "@playwright/test";

import { admin } from "./api";
import { changedElsewhere, expectSaveRefused, expectStaleDeleteWaits, reload } from "./changed";
import { accessibilityFailures, openDialog, openPage, toast, trackErrors } from "./pages";
import { expect, test, type Scratch } from "./scratch";
import { memberRole, world } from "./world";

type Provider = {
  emailProvider: {
    fromName?: string;
    webhookUri?: string;
    postmark?: {
      serverTokenHint?: string;
      webhookUsername?: string;
      webhookPasswordSet?: boolean;
      webhookPasswordHint?: string;
    };
    ses?: { accessKeyId?: string; snsTopicArn?: string };
    smtp?: { host?: string; port?: number; passwordSet?: boolean; username?: string };
  };
};

const REFUSED_UNTIL_SAVED = "Events are refused until one is saved.";

function tracking(page: Page): Locator {
  return page.locator("wa-card").filter({ hasText: "Your provider tells EmailAuthn when" });
}

function stored(scratch: Scratch): Promise<Provider> {
  return admin<Provider>(scratch.admin, "EmailProviderService/GetEmailProvider", {
    name: `${scratch.name}/emailProvider`,
  });
}

async function connectResend(scratch: Scratch, webhookSecret?: string): Promise<void> {
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name: `${scratch.name}/emailProvider`,
      fromAddress: "auth@example.com",
      resend: { apiKey: "re_0123456789abcdef", webhookSecret },
    },
  });
}

test("a stored secret shows its last four characters, and is kept when its field is left blank", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const name = `${scratch.name}/emailProvider`;
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name,
      fromAddress: "auth@example.com",
      postmark: { serverToken: "0123456789abcdef" },
    },
  });
  await openPage(page, scratch.path("/provider"));
  const token = page.getByRole("textbox", { name: /^Server API token/ });
  await expect(page.getByText("Stored: …cdef. Leave this blank to keep it.")).toBeVisible();
  await expect(token).toHaveValue("");
  await expect(token).toHaveJSProperty("required", false);

  await page.getByRole("textbox", { name: /^From name/ }).fill("Acme");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(toast(page, /^Provider saved\./)).toBeVisible();
  const { emailProvider } = await admin<Provider>(
    scratch.admin,
    "EmailProviderService/GetEmailProvider",
    { name },
  );
  expect(emailProvider).toMatchObject({ fromName: "Acme", postmark: { serverTokenHint: "cdef" } });
  expect(errors).toEqual([]);
});

test("a secret too short for a hint shows as stored, and is not required", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const name = `${scratch.name}/emailProvider`;
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name,
      fromAddress: "auth@example.com",
      smtp: { host: "smtp.example.com", port: 587, username: "mailer", password: "short" },
    },
  });
  await openPage(page, scratch.path("/provider"));
  const password = page.getByRole("textbox", { name: /^Password/ });
  await expect(page.getByText("One is stored. Leave this blank to keep it.")).toBeVisible();
  await expect(password).toHaveValue("");
  await expect(password).toHaveJSProperty("required", false);
  await expect(page.getByRole("textbox", { name: /^Host/ })).toHaveJSProperty("required", true);
  expect(await accessibilityFailures(page)).toEqual([]);

  await page.getByRole("textbox", { name: /^Username/ }).fill("postmaster");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(toast(page, /^Provider saved\./)).toBeVisible();
  const { emailProvider } = await admin<Provider>(
    scratch.admin,
    "EmailProviderService/GetEmailProvider",
    { name },
  );
  expect(emailProvider.smtp).toMatchObject({ username: "postmaster", passwordSet: true });
  expect(errors).toEqual([]);
});

test("a change of SMTP server needs the stored password again", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name: `${scratch.name}/emailProvider`,
      fromAddress: "auth@example.com",
      smtp: { host: "smtp.example.com", port: 587, username: "mailer", password: "short" },
    },
  });
  await openPage(page, scratch.path("/provider"));
  const host = page.getByRole("textbox", { name: /^Host/ });
  const password = page.getByRole("textbox", { name: /^Password/ });
  const kept = page.getByText("One is stored. Leave this blank to keep it.");
  const again = page.getByText("The server changed, so enter the password again.");
  await expect(kept).toBeVisible();

  await host.fill("SMTP.example.com");
  await expect(kept).toBeVisible();
  await expect(password).toHaveJSProperty("required", false);

  await host.fill("smtp.example.net");
  await expect(again).toBeVisible();
  await expect(kept).toHaveCount(0);
  await expect(password).toHaveJSProperty("required", true);
  expect(await accessibilityFailures(page)).toEqual([]);

  await host.fill("smtp.example.com");
  await page.getByRole("radio", { name: "TLS", exact: true }).click();
  await expect(again).toBeVisible();
  await page.getByRole("radio", { name: "STARTTLS" }).click();
  await expect(kept).toBeVisible();

  await page.getByRole("spinbutton", { name: /^Port/ }).fill("465");
  await expect(again).toBeVisible();
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(password).toBeFocused();
  expect((await stored(scratch)).emailProvider.smtp).toMatchObject({ port: 587 });

  await password.fill("another-password");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(toast(page, /^Provider saved\./)).toBeVisible();
  await expect(kept).toBeVisible();
  expect((await stored(scratch)).emailProvider.smtp).toMatchObject({
    host: "smtp.example.com",
    port: 465,
    passwordSet: true,
  });
  expect(errors).toEqual([]);
});

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    test("an admin copies the webhook URL and rotates it, and the old URL stops at once", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await connectResend(scratch, "whsec_0123456789abcdef");
      const before = (await stored(scratch)).emailProvider.webhookUri ?? "";
      expect(before).toContain("/api/webhooks/email/");
      await openPage(page, scratch.path("/provider"));
      const section = tracking(page);
      const copy = section.locator("wa-copy-button");
      await expect(section.getByText("Accepting events")).toBeVisible();
      await expect(section.getByText(before)).toBeVisible();
      await expect(copy).toHaveJSProperty("value", before);

      await section.getByRole("button", { name: "Rotate" }).click();
      const dialog = openDialog(page);
      await expect(page.getByRole("heading", { name: "Rotate the webhook URL?" })).toBeVisible();
      await expect(dialog).toContainText("The current URL stops working at once");
      await expect(dialog).toContainText("until you give Resend the new one");
      expect(await accessibilityFailures(page)).toEqual([]);
      await dialog.getByRole("button", { name: "Cancel" }).click();
      await expect(section.getByText(before)).toBeVisible();
      expect((await stored(scratch)).emailProvider.webhookUri).toBe(before);

      await section.getByRole("button", { name: "Rotate" }).click();
      await openDialog(page).getByRole("button", { name: "Rotate URL" }).click();
      await expect(toast(page, "Webhook URL rotated. The old URL no longer works.")).toBeVisible();
      const after = (await stored(scratch)).emailProvider.webhookUri ?? "";
      expect(after).toContain("/api/webhooks/email/");
      expect(after).not.toBe(before);
      await expect(section.getByText(after)).toBeVisible();
      await expect(section.getByText(before)).toHaveCount(0);
      await expect(copy).toHaveJSProperty("value", after);
      await expect(section.getByText("This is the new URL.")).toBeVisible();
      expect(await accessibilityFailures(page)).toEqual([]);

      const post = (uri: string) => scratch.admin.post(new URL(uri).pathname, { data: {} });
      expect((await post(before)).status()).toBe(404);
      expect((await post(after)).status()).toBe(403);

      await page.getByRole("textbox", { name: /^From name/ }).fill("Acme");
      await page.getByRole("button", { name: "Save provider" }).click();
      await expect(toast(page, /^Provider saved\./)).toBeVisible();
      expect((await stored(scratch)).emailProvider.webhookUri).toBe(after);
      expect(errors).toEqual([]);
    });

    test("below admin, the webhook URL is withheld and the page says who can see it", async ({
      browser,
      scratch,
      signedIn,
    }) => {
      await connectResend(scratch, "whsec_0123456789abcdef");
      for (const role of ["developer", "viewer"] as const) {
        const email = world().emails[role];
        await admin(scratch.admin, "MemberService/CreateMember", {
          parent: scratch.name,
          member: { email, role: memberRole(role) },
        });
        const context = await browser.newContext({
          storageState: await signedIn(email),
          colorScheme,
        });
        try {
          const page = await context.newPage();
          const errors = trackErrors(page);
          const answered = page.waitForResponse((response) =>
            response.url().endsWith("EmailProviderService/GetEmailProvider"),
          );
          await openPage(page, scratch.path("/provider"));
          const { emailProvider } = (await (await answered).json()) as Provider;
          expect(emailProvider.webhookUri ?? "", `the answer to a ${role}`).toBe("");

          const section = tracking(page);
          await expect(
            section.getByText("A project admin can see the webhook URL."),
            `as a ${role}`,
          ).toBeVisible();
          await expect(section.getByText("/api/webhooks/email/")).toHaveCount(0);
          await expect(section.getByRole("button", { name: "Rotate" })).toHaveCount(0);
          await expect(section.locator("wa-copy-button")).toHaveCount(0);
          await expect(section.getByRole("button", { name: "Save signing secret" })).toHaveCount(0);
          expect(await accessibilityFailures(page), `as a ${role}`).toEqual([]);
          expect(errors).toEqual([]);
        } finally {
          await context.close();
        }
      }
    });

    test("a signing secret's field says events are refused until one is saved", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await connectResend(scratch);
      await openPage(page, scratch.path("/provider"));
      const section = tracking(page);
      const secret = section.getByRole("textbox", { name: /^Webhook signing secret/ });
      await expect(section.getByText("Refusing events")).toBeVisible();
      await expect(section.getByText(REFUSED_UNTIL_SAVED)).toBeVisible();
      expect(await accessibilityFailures(page)).toEqual([]);

      await secret.fill("whsec_0123456789abcdef");
      await section.getByRole("button", { name: "Save signing secret" }).click();
      await expect(
        toast(page, "Signing secret saved. Events that Resend signed with it are accepted."),
      ).toBeVisible();
      await expect(section.getByText("Accepting events")).toBeVisible();
      await expect(section.getByText("Stored: …cdef. Leave this blank to keep it.")).toBeVisible();
      await expect(section.getByText(REFUSED_UNTIL_SAVED)).toHaveCount(0);
      expect(errors).toEqual([]);
    });
  });
}

test("a provider changed elsewhere gets neither a signing secret nor a new webhook URL until it is reloaded", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const name = `${scratch.name}/emailProvider`;
  const changeElsewhere = (replyTo: string) =>
    admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
      emailProvider: { name, replyTo },
      updateMask: "replyTo",
    });
  await connectResend(scratch, "whsec_0123456789abcdef");
  const before = (await stored(scratch)).emailProvider.webhookUri;
  await openPage(page, scratch.path("/provider"));
  const section = tracking(page);
  const notice = changedElsewhere(page, "This email provider");

  await section
    .getByRole("textbox", { name: /^Webhook signing secret/ })
    .fill("whsec_fedcba9876543210");
  await changeElsewhere("help@example.com");
  await expectSaveRefused(notice, section.getByRole("button", { name: "Save signing secret" }));
  await reload(notice);
  await expect(section.getByText("Stored: …cdef. Leave this blank to keep it.")).toBeVisible();

  await changeElsewhere("support@example.com");
  const rotate = async () => {
    await section.getByRole("button", { name: "Rotate" }).click();
    await openDialog(page).getByRole("button", { name: "Rotate URL" }).click();
  };
  await expectStaleDeleteWaits(notice, rotate);
  expect((await stored(scratch)).emailProvider.webhookUri).toBe(before);
  await rotate();
  await expect(toast(page, "Webhook URL rotated. The old URL no longer works.")).toBeVisible();
  expect((await stored(scratch)).emailProvider.webhookUri).not.toBe(before);
  expect(errors).toEqual([]);
});

test("an SES provider needs both access keys, and refuses events until its topic is saved", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const topic = "arn:aws:sns:us-east-1:123456789012:email-events";
  const topicOf = async () => (await stored(scratch)).emailProvider.ses?.snsTopicArn ?? "";
  await openPage(page, scratch.path("/provider"));
  await page.getByRole("radio", { name: "Amazon SES" }).click();
  const keyId = page.getByRole("textbox", { name: /^Access key ID/ });
  const secret = page.getByRole("textbox", { name: /^Secret access key/ });
  await expect(keyId).toHaveJSProperty("required", true);
  await expect(secret).toHaveJSProperty("required", true);
  await expect(
    page.getByText("A project needs the access key ID and the secret access key"),
  ).toBeVisible();

  await page.getByRole("textbox", { name: /^From address/ }).fill("auth@example.com");
  await page.getByRole("textbox", { name: /^Region/ }).fill("us-east-1");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(keyId).toBeFocused();
  await keyId.fill("AKIAIOSFODNN7EXAMPLE");
  await secret.fill("wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(toast(page, /^Provider saved\./)).toBeVisible();
  await expect(secret).toHaveJSProperty("required", false);

  const section = tracking(page);
  const arn = section.getByRole("textbox", { name: /^SNS topic ARN/ });
  const save = section.getByRole("button", { name: "Save topic" });
  await expect(section.getByText("Refusing events")).toBeVisible();
  await expect(arn).toHaveValue("");
  await expect(
    section.getByText(
      "Events from any other topic are refused, and every event while this is empty.",
    ),
  ).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);

  await arn.fill("email-events");
  await save.click();
  await expect(section.getByText(/is not a topic's ARN/)).toBeVisible();
  expect(await topicOf()).toBe("");

  await arn.fill(topic);
  await save.click();
  await expect(toast(page, "Topic saved. Its events are accepted.")).toBeVisible();
  await expect(section.getByText("Accepting events")).toBeVisible();
  await expect(arn).toHaveValue(topic);
  expect((await stored(scratch)).emailProvider.ses).toMatchObject({
    accessKeyId: "AKIAIOSFODNN7EXAMPLE",
    snsTopicArn: topic,
  });

  await page.getByRole("textbox", { name: /^From name/ }).fill("Acme");
  await page.getByRole("button", { name: "Save provider" }).click();
  await expect(toast(page, /^Provider saved\./)).toBeVisible();
  expect(await topicOf()).toBe(topic);

  await arn.fill("");
  await save.click();
  await expect(toast(page, "Topic removed. Every event is refused.")).toBeVisible();
  await expect(section.getByText("Refusing events")).toBeVisible();
  expect(await topicOf()).toBe("");
  expect(errors).toEqual([]);
});

test("Postmark refuses events until its webhook credentials are saved, keeps a blank password, and drops both with the username", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const saved = "Credentials saved. Events that carry them are accepted.";
  const postmark = async () => (await stored(scratch)).emailProvider.postmark ?? {};
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name: `${scratch.name}/emailProvider`,
      fromAddress: "auth@example.com",
      postmark: { serverToken: "0123456789abcdef" },
    },
  });
  await openPage(page, scratch.path("/provider"));
  const section = tracking(page);
  const username = section.getByRole("textbox", { name: /^Webhook username/ });
  const password = section.getByRole("textbox", { name: /^Webhook password/ });
  const save = section.getByRole("button", { name: "Save credentials" });
  await expect(section.getByText("Refusing events")).toBeVisible();
  await expect(section.getByText(`At least 16 characters. ${REFUSED_UNTIL_SAVED}`)).toBeVisible();
  await expect(save).toBeDisabled();
  expect(await accessibilityFailures(page)).toEqual([]);

  await password.fill("a-long-random-password");
  await expect(username).toHaveJSProperty("required", true);
  await save.click();
  await expect(username).toBeFocused();

  await username.fill("post:mark");
  await save.click();
  await expect(section.getByText("Postmark webhook username cannot contain a colon")).toBeVisible();

  await username.fill("postmark");
  await expect(password).toHaveJSProperty("required", true);
  await password.fill("too-short");
  await save.click();
  await expect(password).toBeFocused();
  expect((await postmark()).webhookPasswordSet ?? false).toBe(false);

  await password.fill("a-long-random-password");
  await save.click();
  await expect(toast(page, saved)).toBeVisible();
  await expect(section.getByText("Accepting events")).toBeVisible();
  await expect(section.getByText("Stored: …word. Leave this blank to keep it.")).toBeVisible();
  await expect(password).toHaveValue("");
  await expect(password).toHaveJSProperty("required", false);

  await username.fill("events");
  await save.click();
  await expect(toast(page, saved)).toHaveCount(2);
  expect(await postmark()).toMatchObject({
    serverTokenHint: "cdef",
    webhookUsername: "events",
    webhookPasswordSet: true,
    webhookPasswordHint: "word",
  });

  await username.fill("");
  await save.click();
  await expect(toast(page, "Credentials removed. Every event is refused.")).toBeVisible();
  await expect(section.getByText("Refusing events")).toBeVisible();
  const cleared = await postmark();
  expect(cleared.webhookUsername ?? "").toBe("");
  expect(cleared.webhookPasswordSet ?? false).toBe(false);
  expect(errors).toEqual([]);
});
