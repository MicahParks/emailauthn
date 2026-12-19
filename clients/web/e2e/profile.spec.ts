import { type Page, expect, test } from "@playwright/test";

import type { Emailauthn } from "../src/core/index.js";
import {
  MockInstance,
  accessibilityFailures,
  enterPassword,
  events,
  mockCaptcha,
  open,
  openSignedIn,
  origin,
  renewedTotpKey,
  rightCode,
  rightTotp,
  totpKey,
  userName,
  virtualAuthenticator,
} from "./mock.js";

let mock: MockInstance;

test.beforeEach(async ({ context }) => {
  mock = await MockInstance.attach(context);
});

/** What the playground leaves on the page for a test to read. */
interface Playground {
  playground: Emailauthn;
}

const profile = { show: "user-profile" };
const password = "tr0ub4dor&3-horse";
const section = (page: Page, name: string) => page.getByRole("region", { name });
const dialog = (page: Page) => page.getByRole("dialog");
const saved = (page: Page, name: string, says = "Saved.") =>
  expect(section(page, name).getByRole("status").filter({ hasText: says })).toBeVisible();

function everyFactor(): void {
  mock.fake.enable("password", "passkey", "social", "totp");
  mock.fake.user.password = password;
}

test.describe("the profile's email addresses", () => {
  const emails = (page: Page) => section(page, "Email addresses");

  test("adds an address by the code sent to it, makes it primary, and removes the old one", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    await expect(emails(page).getByRole("listitem")).toHaveText(["ada@example.comPrimaryVerified"]);

    await emails(page).getByRole("button", { name: "Add an address" }).click();
    const address = page.getByLabel("New email address");
    await expect(address).toBeFocused();
    await address.fill("Countess@Example.org");
    await address.press("Enter");

    await expect(dialog(page).getByRole("heading", { name: "Verify your email address" })).toBeVisible();
    await expect(dialog(page)).toContainText("We sent a code to countess@example.org. Enter it here.");
    await expect(dialog(page).getByLabel("Sign-in code")).toBeFocused();
    await dialog(page).getByLabel("Sign-in code").fill(rightCode);
    await expect(dialog(page)).toBeHidden();
    await saved(page, "Email addresses");
    await expect(emails(page).getByRole("listitem")).toHaveCount(2);
    await expect(emails(page).getByRole("listitem").nth(1)).toContainText("countess@example.org");
    expect(mock.requests("CreateFlow").at(-1)).toEqual({
      intent: "FLOW_INTENT_VERIFY_EMAIL",
      email: "Countess@Example.org",
      locale: "en",
      sendEmail: { locale: "en" },
    });
    expect(await events(page)).toContain('emailauthn-change {"section":"email"}');

    await emails(page).getByRole("button", { name: "Make primary: countess@example.org" }).click();
    await saved(page, "Email addresses");
    await expect(
      emails(page)
        .getByRole("listitem")
        .filter({ hasText: /Primary/ }),
    ).toContainText("countess@example.org");

    await emails(page).getByRole("button", { name: "Remove: ada@example.com" }).click();
    const confirm = emails(page).getByRole("button", { name: "Confirm: Remove ada@example.com" });
    await expect(confirm).toBeFocused();
    await confirm.click();
    await saved(page, "Email addresses", "Removed.");
    await expect(emails(page).getByRole("listitem")).toHaveCount(1);
    await expect(section(page, "Email addresses").getByRole("heading")).toBeFocused();
  });

  test("with one email per user, a new address takes the old one's place", async ({ page }) => {
    mock.fake.config.oneEmailPerUser = true;
    await openSignedIn(page, mock, profile);
    const email = section(page, "Email address");
    await expect(email.getByRole("listitem")).toHaveText(["ada@example.comVerified"]);
    await expect(email.getByRole("button", { name: "Add an address" })).toHaveCount(0);

    await email.getByRole("button", { name: "Change email address" }).click();
    await page.getByLabel("New email address").fill("ada@example.com");
    await page.getByLabel("New email address").press("Enter");
    await expect(email.getByRole("alert")).toHaveText("That address is already in use.");

    await page.getByLabel("New email address").fill("Countess@Example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(dialog(page).getByRole("heading", { name: "Verify your email address" })).toBeVisible();
    await expect(dialog(page)).toContainText("We sent a code to countess@example.org. Enter it here.");
    const refreshes = mock.fake.refreshes;
    await dialog(page).getByLabel("Sign-in code").fill(rightCode);
    await expect(dialog(page)).toBeHidden();
    await saved(page, "Email address");
    await expect(email.getByRole("listitem")).toHaveText(["countess@example.orgVerified"]);
    expect(mock.fake.refreshes).toBe(refreshes + 1);
    expect(mock.requests("CreateFlow").at(-1)).toEqual({
      intent: "FLOW_INTENT_CHANGE_EMAIL",
      email: "Countess@Example.org",
      locale: "en",
      sendEmail: { locale: "en" },
    });
    expect(await accessibilityFailures(page)).toEqual([]);
  });

  test("an address refused because the project just turned one email per user on says so", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Add an address" }).click();
    mock.fake.config.oneEmailPerUser = true;
    await page.getByLabel("New email address").fill("countess@example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(emails(page).getByRole("alert")).toHaveText(
      "Your account can have one email address. Change it instead.",
    );
  });

  test("a removal asked for can be taken back", async ({ page }) => {
    mock.fake.user.emails = [
      { name: `${userName}/emails/e1`, address: "ada@example.com", verifyTime: "2026-12-01T09:00:00Z", primary: true },
      { name: `${userName}/emails/e2`, address: "countess@example.org", verifyTime: "2026-12-02T09:00:00Z" },
    ];
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Remove: countess@example.org" }).click();
    await expect(emails(page).getByRole("button", { name: "Make primary: countess@example.org" })).toBeHidden();
    await emails(page).getByRole("button", { name: "Cancel" }).click();
    await expect(emails(page).getByRole("button", { name: "Remove: countess@example.org" })).toBeFocused();
    await expect(emails(page).getByRole("button", { name: "Make primary: countess@example.org" })).toBeVisible();
    expect(mock.requests("DeleteUserEmail")).toEqual([]);
  });

  test("verifies a primary address the user has not proven", async ({ page }) => {
    mock.fake.user.emails = [{ name: `${userName}/emails/e1`, address: "ada@example.com", primary: true }];
    await openSignedIn(page, mock, profile);
    await expect(emails(page).getByRole("listitem")).toContainText("Not verified");
    await emails(page).getByRole("button", { name: "Verify: ada@example.com" }).click();
    await dialog(page).getByLabel("Sign-in code").fill(rightCode);
    await saved(page, "Email addresses");
    await expect(emails(page).getByRole("listitem")).toContainText("Verified");
  });

  test("an address someone else has is refused in words, in its section", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Add an address" }).click();
    await page.getByLabel("New email address").fill("taken@example.com");
    await page.getByLabel("New email address").press("Enter");
    await expect(emails(page).getByRole("alert")).toHaveText("That address is already in use.");
    await expect(dialog(page)).toBeHidden();
    expect(await events(page)).toContain('emailauthn-error {"reason":"EMAIL_ALREADY_IN_USE"');
    expect(await events(page)).not.toContain("emailauthn-change");
  });

  test("a verification closed before its code changes nothing and ends the flow", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Add an address" }).click();
    await page.getByLabel("New email address").fill("countess@example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(dialog(page).getByLabel("Sign-in code")).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(dialog(page)).toBeHidden();
    await expect(emails(page).getByRole("listitem")).toHaveCount(1);
    await expect(emails(page).getByRole("alert")).toHaveText("");
    await expect.poll(() => mock.requests("AdvanceFlow").at(-1)?.["input"]).toEqual({ cancel: {} });
  });

  for (const preset of ["EMAIL_PRESET_LINK_ONLY", "EMAIL_PRESET_CODE_AND_LINK"] as const) {
    test(`an address proven by its link in another tab closes the dialog: ${preset}`, async ({ page, context }) => {
      mock.fake.config.emailPreset = preset;
      await page.clock.install();
      await openSignedIn(page, mock, profile);
      await emails(page).getByRole("button", { name: "Add an address" }).click();
      await page.getByLabel("New email address").fill("countess@example.org");
      await page.getByLabel("New email address").press("Enter");
      await expect(dialog(page)).toContainText("countess@example.org");

      const landed = await context.newPage();
      await open(landed, { ...profile, token: mock.fake.last.linkToken });
      await expect(emails(landed).getByRole("listitem")).toHaveText([/^ada@/, /^countess@example.orgVerified/]);
      await saved(landed, "Email addresses");
      await expect(dialog(landed)).toBeHidden();
      expect(new URL(landed.url()).searchParams.has("token")).toBe(false);
      expect(await events(landed)).toContain('emailauthn-change {"section":"email"}');

      await page.clock.runFor(3_000);
      await expect(dialog(page)).toBeHidden();
      await saved(page, "Email addresses");
      await expect(emails(page).getByRole("listitem")).toHaveText([/^ada@/, /^countess@example.orgVerified/]);
      expect(mock.requests("AdvanceFlow")).toEqual([]);
    });
  }

  test("a new primary address proven by its link signs the session on under it", async ({ page }) => {
    mock.fake.config.oneEmailPerUser = true;
    mock.fake.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    await openSignedIn(page, mock, profile);
    const email = section(page, "Email address");
    await email.getByRole("button", { name: "Change email address" }).click();
    await page.getByLabel("New email address").fill("countess@example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(dialog(page)).toContainText("countess@example.org");

    await open(page, { ...profile, token: mock.fake.last.linkToken });
    await expect(email.getByRole("listitem")).toHaveText(["countess@example.orgVerified"]);
    await saved(page, "Email address");
    expect(
      await page.evaluate(() => (globalThis as never as Playground).playground.session.getState().user?.email),
    ).toBe("countess@example.org");
  });

  test("a link that can do nothing any more says so over the account, and reads as spent on a reload", async ({
    page,
  }) => {
    await openSignedIn(page, mock, { ...profile, token: "mistyped" });
    await expect(dialog(page).getByRole("heading", { name: "This link is not valid" })).toBeFocused();
    await expect(dialog(page).getByRole("button")).toHaveText(["Continue"]);
    expect(await accessibilityFailures(page)).toEqual([]);
    await dialog(page).getByRole("button", { name: "Continue" }).click();
    await expect(dialog(page)).toBeHidden();
    await expect(emails(page).getByRole("listitem")).toHaveCount(1);
    await expect(emails(page).getByRole("status")).toHaveText("");
    await page.reload();
    await expect(emails(page).getByRole("listitem")).toHaveCount(1);
    await expect(dialog(page)).toBeHidden();
    expect(mock.requests("VerifyEmailLink")).toHaveLength(1);
  });

  test("a verification link opened in another browser says where to open it", async ({ page, browser }) => {
    mock.fake.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Add an address" }).click();
    await page.getByLabel("New email address").fill("countess@example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(dialog(page)).toContainText("countess@example.org");

    const other = await browser.newContext();
    await mock.attach(other);
    const phone = await other.newPage();
    await openSignedIn(phone, mock, { ...profile, token: mock.fake.last.linkToken });
    await expect(dialog(phone).getByRole("heading", { name: "Open this link where you started" })).toBeVisible();
    await expect(dialog(phone).getByRole("button")).toHaveText(["Continue"]);
    expect(mock.fake.user.emails.map((email) => email.address)).not.toContain("countess@example.org");
    await other.close();
  });

  for (const [decision, title, completed] of [
    ["Approve", "Sign-in approved", true],
    ["Deny", "Sign-in denied", false],
  ] as const) {
    test(`a sign-in link for another device is answered over the account: ${decision}`, async ({ page, browser }) => {
      mock.fake.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
      await open(page, { show: "sign-in" });
      await page.getByLabel("Email address").fill("ada@example.com");
      await page.getByLabel("Email address").press("Enter");
      await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();

      const other = await browser.newContext();
      await mock.attach(other);
      const phone = await other.newPage();
      await openSignedIn(phone, mock, { ...profile, token: mock.fake.last.linkToken });
      await expect(dialog(phone).getByRole("button")).toHaveText(["Deny", "Approve", "Cancel"]);
      await dialog(phone).getByRole("button", { name: decision }).click();
      await expect(dialog(phone).getByRole("heading", { name: title })).toBeVisible();
      await expect(dialog(phone).getByRole("button")).toHaveText(["Continue"]);
      await dialog(phone).getByRole("button", { name: "Continue" }).click();
      await expect(dialog(phone)).toBeHidden();
      expect(await events(phone)).not.toContain("emailauthn-change");
      expect(mock.fake.last.flow.state === "FLOW_STATE_COMPLETED").toBe(completed);
      await other.close();
    });
  }

  test("a page with a token of its own keeps it", async ({ page }) => {
    await openSignedIn(page, mock, { ...profile, token: "mine", "no-link-landing": "" });
    await expect(emails(page).getByRole("listitem")).toHaveCount(1);
    expect(page.url()).toContain("token=mine");
    expect(mock.requests("VerifyEmailLink")).toEqual([]);
  });

  test("takes the project's CAPTCHA before it emails", async ({ page, context }) => {
    await mockCaptcha(context);
    mock.fake.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    await openSignedIn(page, mock, profile);
    await emails(page).getByRole("button", { name: "Add an address" }).click();
    await page.getByLabel("New email address").fill("countess@example.org");
    await page.getByLabel("New email address").press("Enter");
    await expect(dialog(page)).toContainText("Complete the security check to continue.");
    await page.getByRole("button", { name: "I am human" }).click();
    await dialog(page).getByLabel("Sign-in code").fill(rightCode);
    await saved(page, "Email addresses");
    expect(mock.requests("CreateFlow").at(-1)).toMatchObject({ captchaToken: "captcha-1" });
  });
});

test.describe("the profile's password", () => {
  test.beforeEach(() => {
    mock.fake.enable("password");
  });

  test("is set, changed against the current one, and removed", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    const region = section(page, "Password");
    await expect(region).toContainText("No password is set.");
    await region.getByRole("button", { name: "Set a password" }).click();
    const next = region.getByRole("textbox", { name: "New password", exact: true });
    await expect(next).toBeFocused();
    await expect(next).toHaveAttribute("autocomplete", "new-password");
    await expect(region.getByRole("textbox", { name: "Current password" })).toHaveCount(0);
    await enterPassword(region, "short", "New password");
    await expect(region.getByRole("alert")).toHaveText("That password is too short. Use at least 8 characters.");
    await enterPassword(region, password, "New password");
    await saved(page, "Password");
    await expect(region).toContainText("A password is set.");
    expect(mock.requests("ChangePassword").at(-1)).toEqual({
      user: userName,
      newPassword: password,
      revokeOtherSessions: true,
    });

    await region.getByRole("button", { name: "Change password" }).click();
    await region.getByRole("textbox", { name: "Current password" }).fill("not-the-password");
    await enterPassword(region, "a much better passphrase", "New password");
    await expect(region.getByRole("alert")).toHaveText("That password is not right. Try again.");
    await region.getByRole("textbox", { name: "Current password" }).fill(password);
    await region.getByRole("button", { name: "Save password" }).click();
    await saved(page, "Password");
    expect(mock.fake.user.password).toBe("a much better passphrase");

    await region.getByRole("button", { name: "Remove: Password" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Password" }).click();
    await saved(page, "Password", "Removed.");
    await expect(region).toContainText("No password is set.");
    expect(mock.fake.user.password).toBe("");
  });

  test("is not shown where the project takes none", async ({ page }) => {
    mock.fake.config.password = undefined as never;
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    await openSignedIn(page, mock, profile);
    await expect(section(page, "Devices")).toBeVisible();
    await expect(section(page, "Password")).toHaveCount(0);
  });
});

test.describe("the profile's passkeys", () => {
  test.beforeEach(() => {
    mock.fake.enable("passkey");
  });

  test("adds one the browser makes, renames it, and removes it", async ({ page }) => {
    const authenticator = await virtualAuthenticator(page);
    await openSignedIn(page, mock, profile);
    const region = section(page, "Passkeys");
    await expect(region).toContainText("No passkeys yet.");
    await region.getByRole("button", { name: "Add a passkey" }).click();
    await saved(page, "Passkeys");
    expect(await authenticator.credentials()).toBe(1);
    await expect(region.getByRole("listitem")).toHaveCount(1);
    await expect(region.getByRole("listitem")).toContainText("Passkey 1");
    await expect(region.getByRole("listitem")).toContainText("Added ");

    await region.getByRole("button", { name: "Rename: Passkey 1" }).click();
    const name = region.getByLabel("Passkey name");
    await expect(name).toBeFocused();
    await expect(name).toHaveValue("Passkey 1");
    await name.fill("Work laptop");
    await name.press("Enter");
    await saved(page, "Passkeys");
    await expect(region.getByRole("listitem")).toContainText("Work laptop");
    expect(mock.requests("UpdatePasskey").at(-1)).toMatchObject({
      passkey: { displayName: "Work laptop" },
      updateMask: "displayName",
    });

    await region.getByRole("button", { name: "Remove: Work laptop" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Work laptop" }).click();
    await saved(page, "Passkeys", "Removed.");
    await expect(region).toContainText("No passkeys yet.");
  });

  test("a passkey this device already has is refused in words", async ({ page }) => {
    await virtualAuthenticator(page);
    await openSignedIn(page, mock, profile);
    const region = section(page, "Passkeys");
    await region.getByRole("button", { name: "Add a passkey" }).click();
    await saved(page, "Passkeys");
    await region.getByRole("button", { name: "Add a passkey" }).click();
    await expect(region.getByRole("alert")).toHaveText("This device already has a passkey for your account.");
    await expect(region.getByRole("listitem")).toHaveCount(1);
  });

  test("a browser without passkeys lists them and offers no way to add one", async ({ page }) => {
    mock.fake.user.passkeys = [
      {
        name: `${userName}/passkeys/p1`,
        displayName: "Phone",
        credentialId: "Y3JlZA",
        createTime: "2026-10-02T10:00:00Z",
      },
    ];
    await openSignedIn(page, mock, { ...profile, passkeys: "none" });
    const region = section(page, "Passkeys");
    await expect(region.getByRole("listitem")).toContainText("Phone");
    await expect(region.getByRole("button", { name: "Add a passkey" })).toHaveCount(0);
    await expect(region.getByRole("button", { name: "Remove: Phone" })).toBeVisible();
  });
});

test.describe("the profile's two-step verification", () => {
  test.beforeEach(() => {
    mock.fake.enable("totp");
  });

  test("sets up an authenticator app, shows the codes once, gives new ones, and turns it off", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    const region = section(page, "Two-step verification");
    await expect(region).toContainText("No authenticator app is set up.");
    await region.getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(region.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
    await expect(region.locator("[part=key]")).toHaveText(totpKey.replace(/(.{4})(?=.)/g, "$1 "));
    const code = region.getByLabel("Code from the app");
    await expect(code).toBeFocused();
    await code.fill("000000");
    await region.getByRole("button", { name: "Turn on" }).click();
    await expect(region.getByRole("alert")).toHaveText(
      "That code is not right. Check your authenticator app and try again.",
    );
    await region.getByLabel("Code from the app").fill(rightTotp);
    await region.getByRole("button", { name: "Turn on" }).click();

    await expect(dialog(page).getByRole("heading", { name: "Save your recovery codes" })).toBeFocused();
    const codes = dialog(page).locator("[part=codes] li");
    await expect(codes).toHaveCount(10);
    const first = await codes.allInnerTexts();
    for (let presses = 0; presses < 3; presses++) await page.keyboard.press("Escape");
    await expect(dialog(page).getByRole("button", { name: "I saved them" })).toBeVisible();
    await expect(codes).toHaveCount(10);
    await dialog(page).getByRole("button", { name: "I saved them" }).click();
    await expect(dialog(page)).toBeHidden();
    await saved(page, "Two-step verification");
    await expect(region).toContainText("Authenticator app is on.");
    await expect(region).toContainText("Recovery codes left: 10");

    await region.getByRole("button", { name: "Get new codes" }).click();
    await expect(codes).toHaveCount(10);
    expect(await codes.allInnerTexts()).not.toEqual(first);
    await dialog(page).getByRole("button", { name: "I saved them" }).click();

    await region.getByRole("button", { name: "Remove: Authenticator app is on." }).click();
    await region.getByRole("button", { name: /^Confirm/ }).click();
    await saved(page, "Two-step verification", "Removed.");
    await expect(region).toContainText("No authenticator app is set up.");
    expect(mock.fake.user.totp).toBe(false);
  });

  test("a setup that outlasted its key goes on with a new one and says the old one expired", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    const region = section(page, "Two-step verification");
    await region.getByRole("button", { name: "Set up an authenticator app" }).click();
    const key = region.locator("[part=key]");
    await expect(key).toHaveText(totpKey.replace(/(.{4})(?=.)/g, "$1 "));

    mock.fake.enrollmentExpired = true;
    await region.getByLabel("Code from the app").fill(rightTotp);
    await region.getByRole("button", { name: "Turn on" }).click();
    await expect(region.getByRole("alert")).toHaveText(
      "That setup key expired. Scan the new code with your authenticator app, or enter the new key by hand.",
    );
    await expect(key).toHaveText(renewedTotpKey.replace(/(.{4})(?=.)/g, "$1 "));
    await expect(region.getByLabel("Code from the app")).toBeFocused();
    await expect(region.getByLabel("Code from the app")).toHaveValue("");

    await region.getByLabel("Code from the app").fill(rightTotp);
    await region.getByRole("button", { name: "Turn on" }).click();
    await expect(dialog(page).getByRole("heading", { name: "Save your recovery codes" })).toBeFocused();
    expect(mock.fake.user.totp).toBe(true);
  });

  test("a setup begun can be put away", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    const region = section(page, "Two-step verification");
    await region.getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(region.getByLabel("Code from the app")).toBeFocused();
    await region.getByRole("button", { name: "Cancel" }).click();
    await expect(region.getByRole("button", { name: "Set up an authenticator app" })).toBeFocused();
    expect(mock.fake.user.totp).toBe(false);
  });
});

test.describe("the profile's connected accounts", () => {
  test.beforeEach(() => {
    mock.fake.enable("social");
  });

  test("connects a provider through its page and back, then disconnects it", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    const region = section(page, "Connected accounts");
    await expect(region.getByRole("listitem")).toHaveText(["GoogleConnect", "GitHubConnect"]);
    await region.getByRole("button", { name: "Connect: Google" }).click();
    await expect(page.getByRole("heading", { name: "Provider" })).toBeVisible();
    expect(mock.requests("CreateFlow").at(-1)).toEqual({ intent: "FLOW_INTENT_LINK_IDENTITY", locale: "en" });
    expect(mock.requests("AdvanceFlow").at(-1)?.["input"]).toEqual({
      startSocial: { provider: "google", returnUri: `${origin}/` },
    });

    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await saved(page, "Connected accounts");
    expect(page.url()).toBe(`${origin}/`);
    await expect(region.getByRole("listitem").first()).toContainText("ada@example.com");
    await expect(region.getByRole("button", { name: "Disconnect: Google" })).toBeVisible();
    expect(await events(page)).toContain('emailauthn-change {"section":"social"}');
    expect(await events(page)).not.toContain("emailauthn-sign-in ");

    await region.getByRole("button", { name: "Disconnect: Google" }).click();
    await region.getByRole("button", { name: "Confirm: Disconnect Google" }).click();
    await saved(page, "Connected accounts", "Removed.");
    await expect(region.getByRole("button", { name: "Connect: Google" })).toBeVisible();
  });

  test("an account already connected to someone else is refused in words", async ({ page }) => {
    await openSignedIn(page, mock, profile);
    await section(page, "Connected accounts").getByRole("button", { name: "Connect: GitHub" }).click();
    await expect(page.getByRole("heading", { name: "Provider" })).toBeVisible();
    mock.fail("AdvanceFlow", { reason: "SOCIAL_IDENTITY_IN_USE", code: "already_exists", status: 409 });
    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(section(page, "Connected accounts").getByRole("alert")).toHaveText(
      "That account is already connected to another user.",
    );
    await expect(section(page, "Connected accounts").getByRole("button", { name: "Connect: GitHub" })).toBeVisible();
  });

  test("the last way to sign in is kept, in words", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_SOCIAL"];
    mock.fake.user.identities = [
      { name: `${userName}/socialIdentities/i1`, provider: "google", email: "ada@gmail.example" },
    ];
    await openSignedIn(page, mock, profile);
    const region = section(page, "Connected accounts");
    await region.getByRole("button", { name: "Disconnect: Google" }).click();
    await region.getByRole("button", { name: "Confirm: Disconnect Google" }).click();
    await expect(region.getByRole("alert")).toHaveText("That is your only way to sign in. Add another one first.");
    await expect(region.getByRole("listitem").first()).toContainText("ada@gmail.example");
  });
});

test.describe("the profile's devices", () => {
  test("lists every session, signs another one out, then every other, then this one", async ({ page }) => {
    mock.fake.user.sessions.push({
      name: `${userName}/sessions/0190a1be-0000-7000-8000-000000000004`,
      createTime: "2026-11-01T08:00:00Z",
      ipAddress: "192.0.2.7",
      userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0",
    });
    await openSignedIn(page, mock, profile);
    const region = section(page, "Devices");
    await expect(region.getByRole("listitem")).toHaveCount(3);
    await expect(region.getByRole("listitem").first()).toContainText("This device");
    await expect(region.getByRole("listitem").nth(1)).toContainText("Safari · iOS");
    await expect(region.getByRole("listitem").nth(1)).toContainText("198.51.100.24 · Last active Dec 10, 2026");
    await expect(region.getByRole("listitem").nth(2)).toContainText("Firefox · Windows");

    await region.getByRole("button", { name: "Sign out: Safari · iOS" }).click();
    await saved(page, "Devices", "Removed.");
    await expect(region.getByRole("listitem")).toHaveCount(2);
    expect(mock.requests("RevokeSession").at(-1)).toEqual({
      name: `${userName}/sessions/0190a1be-0000-7000-8000-000000000003`,
    });

    await region.getByRole("button", { name: "Sign out everywhere else" }).click();
    await saved(page, "Devices");
    await expect(region.getByRole("listitem")).toHaveCount(1);
    await expect(region.getByRole("button", { name: "Sign out everywhere else" })).toHaveCount(0);
    expect(mock.requests("RevokeUserSessions").at(-1)).toEqual({ user: userName, keepCurrent: true });

    await region.getByRole("button", { name: "Sign out", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    expect(mock.fake.revoked).toBe(true);
  });
});

test.describe("the profile asking who it is", () => {
  test("a change the instance wants a recent sign-in for is made after the password", async ({ page }) => {
    everyFactor();
    mock.fake.recent = false;
    await openSignedIn(page, mock, profile);
    const region = section(page, "Password");
    await region.getByRole("button", { name: "Remove: Password" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Password" }).click();

    await expect(dialog(page).getByRole("heading", { name: "Confirm it's you" })).toBeVisible();
    await expect(dialog(page)).toContainText("Enter the password for ada@example.com.");
    await expect(dialog(page).getByRole("button", { name: "Forgot your password?" })).toHaveCount(0);
    await expect(dialog(page).getByRole("button", { name: "Use another address" })).toHaveCount(0);
    await expect(dialog(page).getByRole("button", { name: /Continue with/ })).toHaveCount(0);
    await enterPassword(dialog(page), "not-the-password");
    await expect(dialog(page).getByRole("alert")).toHaveText("That password is not right. Try again.");
    await enterPassword(dialog(page), password);

    await expect(dialog(page)).toBeHidden();
    await saved(page, "Password", "Removed.");
    expect(mock.requests("DeleteUserPassword")).toHaveLength(2);
    expect(mock.requests("CreateFlow").at(-1)).toEqual({
      intent: "FLOW_INTENT_REAUTHENTICATE",
      locale: "en",
      minAal: 1,
    });
    expect(await events(page)).not.toContain("emailauthn-sign-in ");
  });

  test("a session that ended meanwhile closes the dialog and signs the page out", async ({ page }) => {
    everyFactor();
    mock.fake.recent = false;
    await openSignedIn(page, mock, profile);
    const region = section(page, "Password");
    await region.getByRole("button", { name: "Remove: Password" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Password" }).click();
    await expect(dialog(page).getByRole("heading", { name: "Confirm it's you" })).toBeVisible();

    mock.fake.revoked = true;
    mock.fail("AdvanceFlow", { code: "unauthenticated", reason: "SESSION_REVOKED" });
    await enterPassword(dialog(page), password);
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    await expect(dialog(page)).toBeHidden();
  });

  test("an account with no password proves it by an emailed code", async ({ page }) => {
    mock.fake.enable("totp");
    mock.fake.recent = false;
    await openSignedIn(page, mock, profile);
    await section(page, "Two-step verification").getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(dialog(page).getByRole("heading", { name: "Confirm it's you" })).toBeVisible();
    await expect(dialog(page)).toContainText("We sent a code to ada@example.com. Enter it here.");
    await dialog(page).getByLabel("Sign-in code").fill(rightCode);
    await expect(dialog(page)).toBeHidden();
    await expect(section(page, "Two-step verification").getByLabel("Code from the app")).toBeFocused();
  });

  test("an account with a second step proves both", async ({ page }) => {
    everyFactor();
    mock.fake.user.totp = true;
    mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx"];
    mock.fake.recent = false;
    await openSignedIn(page, mock, profile);
    await section(page, "Two-step verification").getByRole("button", { name: "Get new codes" }).click();
    await enterPassword(dialog(page), password);
    await expect(dialog(page).getByRole("heading", { name: "Two-step verification" })).toBeVisible();
    await dialog(page).getByLabel("Authenticator code").fill(rightTotp);
    await expect(dialog(page).getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
    expect(mock.requests("CreateFlow").at(-1)).toMatchObject({ intent: "FLOW_INTENT_REAUTHENTICATE", minAal: 2 });
    await dialog(page).getByRole("button", { name: "I saved them" }).click();
    await saved(page, "Two-step verification");
  });

  test("a passkey proves it where the account has one", async ({ page }) => {
    mock.fake.enable("passkey");
    await virtualAuthenticator(page);
    await openSignedIn(page, mock, profile);
    const region = section(page, "Passkeys");
    await region.getByRole("button", { name: "Add a passkey" }).click();
    await saved(page, "Passkeys");

    mock.fake.recent = false;
    await region.getByRole("button", { name: "Remove: Passkey 1" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Passkey 1" }).click();
    await expect(dialog(page)).toContainText("Choose how to continue as ada@example.com.");
    await dialog(page).getByRole("button", { name: "Use a passkey" }).click();
    await saved(page, "Passkeys", "Removed.");
    await expect(region).toContainText("No passkeys yet.");
  });

  test("closing the question leaves everything as it was, with nothing said", async ({ page }) => {
    everyFactor();
    mock.fake.recent = false;
    await openSignedIn(page, mock, profile);
    const region = section(page, "Password");
    await region.getByRole("button", { name: "Remove: Password" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Password" }).click();
    await dialog(page).getByRole("button", { name: "Cancel" }).click();
    await expect(dialog(page)).toBeHidden();
    await expect(region).toContainText("A password is set.");
    await expect(region.getByRole("alert")).toHaveText("");
    expect(mock.fake.user.password).toBe(password);
    expect(await events(page)).not.toContain("emailauthn-change");
  });
});

test.describe("the profile as a whole", () => {
  test("says when the account cannot be read, and reads it when asked again", async ({ page }) => {
    mock.fail("GetUser", "offline");
    await openSignedIn(page, mock, profile);
    await expect(page.getByRole("alert")).toHaveText(
      "Could not reach the server. Check your connection and try again.",
    );
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(section(page, "Email addresses")).toContainText("ada@example.com");
  });

  test("a change the instance refuses for a reason with no words says only that it was not made", async ({ page }) => {
    mock.fake.enable("password");
    mock.fake.user.password = password;
    mock.fail("DeleteUserPassword", { reason: "SOMETHING_NEW" });
    await openSignedIn(page, mock, profile);
    const region = section(page, "Password");
    await region.getByRole("button", { name: "Remove: Password" }).click();
    await region.getByRole("button", { name: "Confirm: Remove Password" }).click();
    await expect(region.getByRole("alert")).toHaveText("That did not work. Try again later.");
  });

  test("shows every section a project with every factor has, in order, and those the page names", async ({ page }) => {
    everyFactor();
    await openSignedIn(page, mock, profile);
    const headings = page.locator("emailauthn-user-profile").getByRole("heading", { level: 3 });
    await expect(headings).toHaveText([
      "Email addresses",
      "Password",
      "Passkeys",
      "Two-step verification",
      "Connected accounts",
      "Devices",
    ]);
    await open(page, { ...profile, sections: "sessions,passkeys" });
    await expect(headings).toHaveText(["Devices", "Passkeys"]);
  });

  test("a change in one section leaves what is typed in another, and its list is read when the form closes", async ({
    page,
  }) => {
    everyFactor();
    mock.fake.user.emails = [
      { name: `${userName}/emails/e1`, address: "ada@example.com", verifyTime: "2026-12-01T09:00:00Z", primary: true },
      { name: `${userName}/emails/e2`, address: "countess@example.org", verifyTime: "2026-12-02T09:00:00Z" },
    ];
    await openSignedIn(page, mock, profile);
    await section(page, "Email addresses").getByRole("button", { name: "Add an address" }).click();
    const address = page.getByLabel("New email address");
    await address.fill("half@typed");

    const passwords = section(page, "Password");
    mock.hold = "DeleteUserPassword";
    await passwords.getByRole("button", { name: "Remove: Password" }).click();
    await passwords.getByRole("button", { name: "Confirm: Remove Password" }).click();
    await address.focus();
    mock.fake.user.emails = mock.fake.user.emails.slice(0, 1);
    mock.release();
    await saved(page, "Password", "Removed.");
    await expect(passwords).toContainText("No password is set.");
    await expect(address).toHaveValue("half@typed");
    await expect(address).toBeFocused();

    const entries = section(page, "Email addresses").getByRole("listitem");
    await expect(entries).toHaveCount(2);
    await section(page, "Email addresses").getByRole("button", { name: "Cancel" }).click();
    await expect(entries).toHaveCount(1);
    await expect(section(page, "Email addresses").getByRole("heading")).toBeFocused();
  });

  test("speaks the language it is given", async ({ page }) => {
    everyFactor();
    await openSignedIn(page, mock, { ...profile, locale: "de" });
    const headings = page.locator("emailauthn-user-profile").getByRole("heading", { level: 3 });
    await expect(headings).toHaveCount(6);
    const shown = await headings.allInnerTexts();
    expect(shown).not.toContain("Password");
    expect(shown).not.toContain("Devices");
  });
});
