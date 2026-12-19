import type { Page } from "@playwright/test";

import { admin, update } from "./api";
import {
  clientLanding,
  enterAddress,
  enterCode,
  hostedClient,
  nativeClient,
  requestCode,
} from "./hosted";
import { uniqueEmail } from "./mail";
import { authorizePath } from "./pages";
import { expect, test } from "./scratch";
import { WEB_REDIRECT } from "./world";

const NAME = /emailauthn/i;

test.use({ storageState: { cookies: [], origins: [] } });

function watchHeaders(page: Page): string[] {
  const named: string[] = [];
  page.on("response", (response) => {
    if (!["document", "fetch", "xhr"].includes(response.request().resourceType())) return;
    for (const [name, value] of Object.entries(response.headers())) {
      if (NAME.test(`${name}: ${value}`)) named.push(`${response.url()} ${name}: ${value}`);
    }
  });
  return named;
}

async function expectUnbranded(page: Page, state: string): Promise<void> {
  const found = await page.evaluate((source) => {
    const name = new RegExp(source, "i");
    const spoken = ["aria-label", "aria-description", "title", "alt", "placeholder", "content"];
    const unread = ["SCRIPT", "STYLE", "NOSCRIPT", "TEMPLATE"];
    const mentions: string[] = [];
    const visit = (root: Document | ShadowRoot) => {
      const walker = document.createTreeWalker(
        root,
        NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
      );
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        if (node instanceof Text) {
          const text = node.data.trim();
          if (!unread.includes(node.parentElement?.tagName ?? "") && name.test(text))
            mentions.push(`text: ${text}`);
          continue;
        }
        const element = node as Element;
        for (const attribute of spoken) {
          const value = element.getAttribute(attribute) ?? "";
          if (name.test(value)) mentions.push(`${element.localName}[${attribute}]: ${value}`);
        }
        if (element instanceof HTMLInputElement && name.test(element.value))
          mentions.push(`input: ${element.value}`);
        if (element.shadowRoot) visit(element.shadowRoot);
      }
    };
    visit(document);
    if (name.test(document.title)) mentions.push(`title: ${document.title}`);
    for (const link of document.querySelectorAll<HTMLLinkElement>("link[rel~=icon]")) {
      const href = link.getAttribute("href") ?? "";
      if (!/^\/sign-in\.svg$|\/api\/assets\/logo\/|\/logo$/.test(href))
        mentions.push(`icon: ${href}`);
    }
    return mentions;
  }, NAME.source);
  expect(found, state).toEqual([]);
  const cookies = await page.context().cookies();
  expect(
    cookies
      .filter((cookie) => NAME.test(cookie.name) || NAME.test(cookie.value))
      .map((c) => c.name),
    `cookies at ${state}`,
  ).toEqual([]);
}

test("the sign-in page names no vendor at any step of an emailed code", async ({
  page,
  browser,
  scratch,
}) => {
  const headers = watchHeaders(page);
  const app = await nativeClient(scratch);
  await page.goto(app.path());
  await expect(page.getByLabel("Email address")).toBeVisible();
  await expect(page).toHaveTitle("Sign in to Acme iOS");
  await expectUnbranded(page, "the address step");
  expect((await page.context().cookies()).map((cookie) => cookie.name)).toEqual([
    expect.stringMatching(/^(__Host-)?flow$/),
  ]);

  await enterAddress(page, "not an address");
  await expect(page.getByRole("alert").filter({ hasText: "not an email address" })).toBeVisible();
  await expectUnbranded(page, "a refused address");

  const email = await requestCode(page, page.url());
  await expectUnbranded(page, "the code step");
  await enterCode(page, "000000");
  await expect(
    page.getByRole("alert").filter({ hasText: "That code is not right." }),
  ).toBeVisible();
  await expectUnbranded(page, "a wrong code");

  const emailMessage = await app.email(email);
  const { code, link } = emailMessage;
  for (const part of ["subject", "html", "text"] as const) {
    const said = emailMessage[part].replaceAll(/https?:\/\/[^\s"<>]+/g, "");
    expect(said, `the email's ${part}`).not.toMatch(NAME);
  }

  const context = await browser.newContext();
  const phone = await context.newPage();
  const phoneHeaders = watchHeaders(phone);
  await phone.goto(page.url());
  await expect(phone.getByRole("heading", { level: 1 })).toBeVisible();
  await expectUnbranded(phone, "a sign-in of another browser");
  await phone.goto("/auth/login");
  await expect(phone.getByRole("heading", { level: 1 })).toBeVisible();
  await expectUnbranded(phone, "no sign-in");
  await phone.goto("/auth/verify?token=nope");
  await expect(phone.getByRole("heading", { name: "This link is not valid" })).toBeVisible();
  await expect(phone).toHaveTitle("Sign in");
  await expectUnbranded(phone, "a link that is not valid");
  await phone.goto(link);
  await expect(phone.getByRole("heading", { name: "Approve this sign-in?" })).toBeVisible();
  await expectUnbranded(phone, "a link's approval");
  await phone.getByRole("button", { name: "Deny" }).click();
  await expect(phone.getByRole("heading", { name: "Sign-in denied" })).toBeVisible();
  await expectUnbranded(phone, "a link denied");
  await expect(page.getByRole("heading", { name: "Sign-in could not finish" })).toBeVisible();
  await expectUnbranded(page, "a sign-in that ended");
  expect(phoneHeaders).toEqual([]);
  await context.close();

  const again = await requestCode(page, app.path());
  const second = await app.email(again);
  expect(second.code).not.toBe(code);
  await enterCode(page, second.code);
  await expect(page.getByText("Taking you back to Acme iOS")).toBeVisible();
  await expectUnbranded(page, "the way back to the application");
  await page.goto(second.link);
  await expect(page.getByRole("heading", { name: "This link was already used" })).toBeVisible();
  await expectUnbranded(page, "a link already used");

  await page.goto(app.path());
  await expect(
    page.getByRole("heading", { level: 1, name: `Continue to Acme iOS as ${again}?` }),
  ).toBeVisible();
  await expectUnbranded(page, "the question before a session is used");
  await page.getByRole("button", { name: "Use another account" }).click();
  const other = uniqueEmail("unbranded");
  await enterAddress(page, other);
  await expect(page.getByLabel("Sign-in code")).toBeVisible();
  const elsewhere = await browser.newContext();
  const tablet = await elsewhere.newPage();
  await tablet.goto((await app.email(other)).link);
  await tablet.getByRole("button", { name: "Approve" }).click();
  await expect(tablet.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
  await expectUnbranded(tablet, "a link approved");
  await elsewhere.close();
  await expect(
    page.getByRole("heading", { level: 1, name: `Continue as ${other}?` }),
  ).toBeVisible();
  await expectUnbranded(page, "the question after an approval elsewhere");
  expect(headers).toEqual([]);
});

test("signing out, a refusal, a password, and the provider's own error page name no vendor", async ({
  page,
  scratch,
}) => {
  const headers = watchHeaders(page);
  clientLanding(page, new URL(WEB_REDIRECT).origin, "Acme Web");
  await update(scratch, "signInPolicy", { passwordEnabled: true });
  const { group } = await admin<{ group: { name: string } }>(
    scratch.admin,
    "ProjectGroupService/CreateProjectGroup",
    { parent: scratch.name, group: { displayName: "Staff" } },
  );
  const web = await hostedClient(scratch, { allowedGroups: [group.name] });

  await page.goto(web.path());
  const email = uniqueEmail("unbranded");
  await enterAddress(page, email);
  await expect(page.getByRole("textbox", { name: "Password", exact: true })).toBeVisible();
  await expectUnbranded(page, "the password step");
  await page.getByRole("textbox", { name: "Password", exact: true }).fill("not-the-password");
  await page.getByRole("textbox", { name: "Password", exact: true }).press("Enter");
  await expect(page.getByRole("alert").filter({ hasText: "password is not right" })).toBeVisible();
  await expectUnbranded(page, "a wrong password");
  await page.getByRole("button", { name: /Email me a (code|link) instead/ }).click();
  await expect(page.getByLabel("Sign-in code")).toBeVisible();
  await enterCode(page, (await web.email(email)).code);
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/Sign in/);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expectUnbranded(page, "what follows the code");

  await page.goto(`${scratch.issuer}/logout?client_id=${web.id}`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Sign out of Acme Web?" }),
  ).toBeVisible();
  await expectUnbranded(page, "the sign-out question");
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "You're signed out" })).toBeVisible();
  await expectUnbranded(page, "signed out");
  await page.goto("/auth/logout?logout=00000000-0000-7000-8000-000000000000");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expectUnbranded(page, "no sign-out");

  const response = await page.goto(authorizePath(scratch.issuer, "no-such-client", WEB_REDIRECT));
  expect(response?.status()).toBe(400);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expectUnbranded(page, "the provider's error page");
  expect(headers).toEqual([]);
});
