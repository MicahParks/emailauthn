import type { Page } from "@playwright/test";

import { admin, update } from "./api";
import { imageSlot, openPage } from "./pages";
import { createUser } from "./scratch";
import {
  expect,
  pinEmails,
  PROJECT,
  productApi,
  section,
  systemEmailsTo,
  test,
  type Scratch,
  type Stamped,
} from "./shots";
import { memberRole } from "./world";

const BRAND = "#0f766e";
const CODE = "\\b\\d{6}\\b";
const WEBHOOK_TOKEN = "(?<=/webhooks/email/)[A-Za-z0-9_-]{16,}";

async function brand(scratch: Scratch) {
  await update(scratch, "branding", {
    productName: PROJECT,
    brandColor: BRAND,
    footerText: "Acme, Inc. · 1 Market Street, San Francisco, CA",
  });
}

async function logo(page: Page, ink: string): Promise<Buffer> {
  const url = await page.evaluate(
    ({ ink, brand, name }) => {
      const canvas = document.createElement("canvas");
      canvas.width = 400;
      canvas.height = 96;
      const context = canvas.getContext("2d")!;
      context.fillStyle = brand;
      context.beginPath();
      context.roundRect(8, 12, 72, 72, 18);
      context.fill();
      context.fillStyle = "#ffffff";
      context.beginPath();
      context.moveTo(44, 26);
      context.lineTo(68, 70);
      context.lineTo(20, 70);
      context.closePath();
      context.fill();
      context.fillStyle = ink;
      context.font = "bold 60px sans-serif";
      context.textBaseline = "middle";
      context.fillText(name, 100, 50);
      return canvas.toDataURL("image/png");
    },
    { ink, brand: BRAND, name: PROJECT },
  );
  return Buffer.from(url.slice(url.indexOf(",") + 1), "base64");
}

test("the provider page with Resend connected", async ({ page, scratch, shoot }) => {
  await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
    emailProvider: {
      name: `${scratch.name}/emailProvider`,
      fromAddress: "auth@example.com",
      fromName: PROJECT,
      replyTo: "support@example.com",
      resend: {
        apiKey: "re_ExampleKeyThatIsNotReal00000000",
        webhookSecret: "whsec_ExampleSecretThatIsNotReal000",
      },
    },
  });
  await openPage(page, scratch.path("/provider"));
  await expect(page.getByRole("heading", { name: "Delivery tracking" })).toBeVisible();
  await page.setViewportSize({ width: 1280, height: 1000 });
  await shoot(section(page, "Sending account"), "manage/email-providers/provider");
  await page.setViewportSize({ width: 1280, height: 900 });
  await shoot(section(page, "Delivery tracking"), "manage/email-providers/delivery-tracking", {
    patterns: [WEBHOOK_TOKEN],
  });
});

test("the email design page: the editor, its preview, and the logos", async ({
  page,
  scratch,
  shoot,
}) => {
  await brand(scratch);
  await openPage(page, scratch.path("/design"));
  for (const [title, ink] of [
    ["Light logo", "#111827"],
    ["Dark logo", "#ffffff"],
  ]) {
    await imageSlot(page, title)
      .locator('input[type="file"]')
      .setInputFiles({ name: "acme.png", mimeType: "image/png", buffer: await logo(page, ink) });
    await expect(imageSlot(page, title).getByRole("img", { name: title })).toBeVisible();
  }
  await section(page, "Logos").evaluate((card) => card.scrollIntoView({ block: "start" }));
  await shoot(
    [
      page.getByRole("heading", { level: 2, name: "Logos", exact: true }),
      imageSlot(page, "Dark logo"),
    ],
    "manage/email-design/logos",
    { pad: 24 },
  );
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.setViewportSize({ width: 1280, height: 1100 });
  await shoot(
    [page.getByRole("heading", { level: 1 }), section(page, "Preview")],
    "manage/email-design/editor",
    { pad: 16, patterns: [CODE] },
  );
  await page.setViewportSize({ width: 1280, height: 900 });
});

test("the email log, a captured email, and System email", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  await brand(scratch);
  const api = await productApi(scratch, "Backend");
  for (const email of ["ada@example.com", "grace@example.com"])
    await createUser(scratch, { email });
  for (const email of ["ada@example.com", "grace@example.com", "alan@example.com"]) {
    await api.call("FlowService/CreateFlow", { intent: "FLOW_INTENT_SIGN_IN", email });
  }
  await api.dispose();
  const { emailMessages } = await admin<{ emailMessages: Stamped[] }>(
    scratch.admin,
    "EmailMessageService/ListEmailMessages",
    { parent: scratch.name },
  );
  expect(emailMessages).toHaveLength(3);
  pinEmails(
    rewrite,
    ["EmailMessageService/ListEmailMessages", "EmailMessageService/GetEmailMessage"],
    emailMessages,
  );

  await openPage(page, scratch.path("/emails"));
  const opened = page.getByRole("article", { name: "Email to alan@example.com" });
  await expect(opened).toBeVisible();
  const list = page.getByRole("list", { name: "Captured emails" });
  const header = page.locator("main header").first();
  await shoot([header, list], "manage/email-log/log", {
    pad: 16,
    patterns: [CODE],
  });

  await list.getByRole("button", { name: /ada@example.com/ }).click();
  const article = page.getByRole("article", { name: "Email to ada@example.com" });
  await expect(article).toBeVisible();
  await page.setViewportSize({ width: 1280, height: 1000 });
  await shoot(article, "manage/email-log/email", { pad: 0, patterns: [CODE] });
  await page.setViewportSize({ width: 1280, height: 900 });

  const invitees = ["hedy@example.com", "katherine@example.com"];
  const before = new Set<string>();
  for (const email of invitees) {
    for (const message of await systemEmailsTo(scratch.admin, email)) before.add(message.name);
  }
  for (const [email, role] of [
    [invitees[0], memberRole("developer")],
    [invitees[1], memberRole("viewer")],
  ]) {
    await admin(scratch.admin, "MemberService/CreateInvitation", {
      parent: scratch.name,
      invitation: { email, role },
    });
  }
  const ours: Stamped[] = [];
  await expect
    .poll(async () => {
      ours.length = 0;
      for (const email of invitees) {
        const listed = await systemEmailsTo(scratch.admin, email);
        ours.push(...listed.filter((message) => !before.has(message.name)));
      }
      return ours.length;
    })
    .toBe(2);
  ours.sort((a, b) => b.createTime.localeCompare(a.createTime));
  pinEmails(
    rewrite,
    ["/ListSystemEmailMessages", "/GetSystemEmailMessage"],
    ours,
    new Set(ours.map((email) => email.name)),
  );

  await openPage(page, "/dashboard/system-email");
  await expect(list.getByRole("button")).toHaveCount(2);
  await expect(page.getByRole("button", { name: "Load more" })).toHaveCount(0);
  const invitation = page.getByRole("article", { name: `Email to ${invitees[1]}` });
  await expect(invitation).toBeVisible();
  await shoot([header, list], "manage/email-log/system-email", {
    pad: 16,
  });
});
