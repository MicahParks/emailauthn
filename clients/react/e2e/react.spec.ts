import { type BrowserContext, type Page, expect, test } from "@playwright/test";

import { EmailauthnError } from "../../web/src/core/errors.js";
import { FakeInstance, errorInfoDetail, rightCode } from "../../web/test/helpers.js";

type Method = Parameters<FakeInstance["handle"]>[0];

/** The web package's fake instance behind `/api`. */
async function instance(context: BrowserContext): Promise<FakeInstance> {
  const fake = new FakeInstance();
  fake.issuer = "http://localhost:5196/projects/acme";
  await context.route("**/api/emailauthn.v1.*/*", async (route) => {
    const method = new URL(route.request().url()).pathname.split("/").at(-1) as Method;
    const asUser = !((await route.request().headerValue("authorization")) ?? "").startsWith("Bearer ea_pk_");
    try {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      return await route.fulfill({ json: fake.handle(method, body, asUser) });
    } catch (error) {
      if (!(error instanceof EmailauthnError)) throw error;
      const json = { code: error.code, message: error.message, details: [errorInfoDetail(error.reason)] };
      return route.fulfill({ status: 400, json });
    }
  });
  return fake;
}

/** What the browser's console complained of: React's warnings and errors arrive there. */
function complaints(page: Page): string[] {
  const seen: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error" || message.type() === "warning") seen.push(message.text());
  });
  page.on("pageerror", (error) => seen.push(String(error)));
  return seen;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Email address").fill("ada@example.com");
  await page.getByLabel("Email address").press("Enter");
  await page.getByLabel("Sign-in code").fill(rightCode);
  await expect(page.getByRole("heading", { name: "You're signed in" })).toBeVisible();
}

const log = (page: Page) => page.locator("#log li");

let fake: FakeInstance;

test.beforeEach(async ({ context }) => {
  fake = await instance(context);
});

for (const mode of ["rendered in the browser", "hydrated from a server render"]) {
  const url = mode.startsWith("hydrated") ? "/react.html?ssr" : "/react.html";

  test.describe(mode, () => {
    test("the components and hooks follow one session through a sign-in and a sign-out", async ({ page }) => {
      const seen = complaints(page);
      await page.goto(url);
      await expect(page.locator("#status")).toHaveText("signed-out nobody");
      await expect(page.locator("header strong")).toHaveText("Guests");
      await expect(page.getByRole("heading", { name: "Sign in to Acme" })).toBeVisible();
      await expect(page.locator("emailauthn-sign-in")).toContainText("Welcome. We email you a code.");
      await expect(page.locator("emailauthn-sign-in")).toContainText("Terms apply.");
      await expect(page.locator("emailauthn-sign-in")).toHaveClass("sign-in");

      await signIn(page);
      await expect(page.locator("#status")).toHaveText("signed-in ada@example.com");
      await expect(page.locator("header strong")).toHaveText("Members");
      await expect(page.locator("emailauthn-user-profile").getByRole("heading", { level: 3 })).toHaveText([
        "Email addresses",
        "This device",
      ]);
      await expect(log(page)).toHaveText(["step email", "step code", "step done", "signed in ada@example.com"]);

      await page.getByRole("button", { name: "Account menu: ada@example.com" }).click();
      await expect(page.getByRole("menuitem", { name: "Account" })).toBeVisible();
      await page.getByRole("menuitem", { name: "Sign out" }).click();
      await expect(page.locator("#status")).toHaveText("signed-out nobody");
      await expect(page.locator("header strong")).toHaveText("Guests");
      await expect(log(page)).toHaveText([
        "step email",
        "step code",
        "step done",
        "signed in ada@example.com",
        "step email",
        "signed out",
      ]);
      expect(fake.requests("GetProjectConfig")).toHaveLength(1);
      expect(seen).toEqual([]);
    });

    test("a prop that changes reaches the element, and a render that changes nothing leaves it alone", async ({
      page,
    }) => {
      const seen = complaints(page);
      await page.goto(url);
      await page.getByLabel("Email address").fill("ada@example.com");
      await page.getByRole("button", { name: "Rendered 0" }).click();
      await expect(page.getByRole("button", { name: "Rendered 1" })).toBeVisible();
      await expect(page.getByLabel("Email address")).toHaveValue("ada@example.com");

      await page.getByRole("button", { name: "Rename" }).click();
      await expect(page.getByRole("heading", { name: "Sign in to Globex" })).toBeVisible();
      await page.getByRole("button", { name: "Deutsch" }).click();
      await expect(page.getByRole("heading", { name: "Bei Globex anmelden" })).toBeVisible();
      await expect(page.locator("emailauthn-sign-in")).toHaveAttribute("locale", "de");
      await expect(page.locator("emailauthn-sign-in")).toContainText("Welcome. We email you a code.");
      await expect(log(page)).toHaveText(["step email"]);
      expect(seen).toEqual([]);
    });

    test("a change in the profile reaches onChange, and a refusal reaches onError", async ({ page }) => {
      await page.goto(url);
      await signIn(page);
      const profile = page.locator("emailauthn-user-profile");
      await profile.getByRole("button", { name: "Add an address" }).click();
      await profile.getByLabel("New email address").fill("taken@example.com");
      await profile.getByLabel("New email address").press("Enter");
      await expect(profile.getByRole("alert").first()).toHaveText("That address is already in use.");
      await expect(log(page).last()).toHaveText("refused EMAIL_ALREADY_IN_USE");

      await profile.getByLabel("New email address").fill("countess@example.org");
      await profile.getByLabel("New email address").press("Enter");
      await page.getByRole("dialog").getByLabel("Sign-in code").fill(rightCode);
      await expect(profile.getByRole("listitem")).toHaveCount(2);
      await expect(log(page).last()).toHaveText("changed email");
    });

    test("an error reaches onError", async ({ page }) => {
      await page.goto(url);
      await page.getByLabel("Email address").fill("ada@example.com");
      await page.getByLabel("Email address").press("Enter");
      await page.getByLabel("Sign-in code").fill("000000");
      await expect(log(page)).toHaveText(["step email", "step code", "error CODE_INCORRECT"]);
    });
  });
}

test("the server render carries the elements and their slots before any script runs", async ({ request }) => {
  const html = await (await request.get("/react.html?ssr")).text();
  expect(html).toContain('<p id="status">loading nobody</p>');
  expect(html).toContain(
    '<emailauthn-sign-in class="sign-in" product-name="Acme"><span slot="footer">Terms apply.</span>' +
      '<div slot="captcha"></div></emailauthn-sign-in>',
  );
  expect(html).toContain('<emailauthn-user-button show-email=""><a slot="menu" href="#account">Account</a>');
  expect(html).toContain('<emailauthn-user-profile sections="email session"><div slot="captcha"></div>');
  expect(html).not.toContain("Guests");
});

test("the CAPTCHA renders into the child React gave the element", async ({ page, context }) => {
  await context.route("https://challenges.cloudflare.com/turnstile/**", (route) =>
    route.fulfill({
      contentType: "text/javascript",
      body: `window.turnstile = { render(container, options) {
        const button = Object.assign(document.createElement("button"), { type: "button", textContent: "I am human" });
        button.addEventListener("click", () => options.callback("passed"));
        container.replaceChildren(button);
      }, reset() {} };`,
    }),
  );
  fake.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
  const seen = complaints(page);
  await page.goto("/react.html?ssr");
  await expect(page.locator("emailauthn-sign-in > div[slot=captcha]").getByRole("button")).toHaveText("I am human");
  await page.getByRole("button", { name: "Rename" }).click();
  await expect(page.getByRole("heading", { name: "Sign in to Globex" })).toBeVisible();
  await page.getByRole("button", { name: "I am human" }).click();
  await page.getByLabel("Email address").fill("ada@example.com");
  await page.getByLabel("Email address").press("Enter");
  await expect(page.getByLabel("Sign-in code")).toBeVisible();
  expect(fake.requests("CreateFlow")).toMatchObject([{ captchaToken: "passed" }]);
  expect(seen).toEqual([]);
});
