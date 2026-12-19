import { mkdirSync } from "node:fs";
import { join } from "node:path";

import { type Page, expect, test } from "@playwright/test";

import {
  enterPassword,
  everyProvider,
  iconImage,
  logoImage,
  mockCaptcha,
  MockInstance,
  open,
  openSignedIn,
  requestEmail,
  rightCode,
  rightTotp,
  signIn,
  virtualAuthenticator,
} from "./mock.js";

// Every state of the elements as a picture, in both color schemes: `npm run shots`, into SHOTS_DIR.
const directory = process.env["SHOTS_DIR"] ?? "test-results/shots";
mkdirSync(directory, { recursive: true });

for (const scheme of ["light", "dark"] as const) {
  test.describe(scheme, () => {
    test.use({ colorScheme: scheme, viewport: { width: 480, height: 640 } });

    let mock: MockInstance;
    const only = { show: "sign-in" };
    const shot = async (page: Page, name: string) => {
      await page.screenshot({ path: join(directory, `${name}-${scheme}.png`), animations: "disabled", caret: "hide" });
    };
    const requestLink = async (page: Page) => {
      await open(page, { ...only, preset: "link" });
      await requestEmail(page);
      await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
      return mock.fake.last.linkToken;
    };
    const elsewhere = async (page: Page, token: string) => {
      const other = await page
        .context()
        .browser()!
        .newContext({ colorScheme: scheme, viewport: { width: 480, height: 640 } });
      await mock.attach(other);
      const phone = await other.newPage();
      await phone.goto(`http://localhost:5196/?show=sign-in&token=${token}`);
      return phone;
    };

    test.beforeEach(async ({ context }) => {
      mock = await MockInstance.attach(context);
    });

    test("the email step", async ({ page }) => {
      await open(page, only);
      await expect(page.getByLabel("Email address")).toBeVisible();
      await shot(page, "01-email");
      await page.getByLabel("Email address").fill("ada@example.com");
      await page.getByLabel("Email address").focus();
      await shot(page, "02-email-filled-focus");
      await requestEmail(page, "ada at example");
      await expect(page.getByRole("alert")).not.toBeEmpty();
      await shot(page, "03-email-invalid");
      mock.fail("CreateFlow", { reason: "RATE_LIMITED", code: "resource_exhausted", status: 429 });
      await requestEmail(page);
      await expect(page.getByRole("alert")).toContainText("Too many attempts");
      await shot(page, "04-email-rate-limited");
      mock.hold = "CreateFlow";
      await page.getByLabel("Email address").press("Enter");
      await expect(page.getByRole("button", { name: "Email me a code" })).toHaveAttribute("aria-disabled", "true");
      await shot(page, "05-email-sending");
      mock.release();
    });

    test("the code step", async ({ page }) => {
      await page.clock.install();
      await open(page, only);
      await requestEmail(page);
      await expect(page.getByLabel("Sign-in code")).toBeFocused();
      await shot(page, "06-code");
      await page.getByLabel("Sign-in code").pressSequentially("123");
      await shot(page, "07-code-typing");
      await page.getByLabel("Sign-in code").pressSequentially("999");
      await expect(page.getByRole("alert")).not.toBeEmpty();
      await shot(page, "08-code-wrong");
      await page.clock.runFor(30_000);
      mock.fake.last.flow.emailChallenge!.resendTime = new Date(0).toISOString();
      await page.getByRole("button", { name: "Send a new code" }).click();
      await expect(page.getByRole("status").filter({ hasText: "Sent." })).toBeVisible();
      await shot(page, "09-code-resent");
      await page.getByRole("button", { name: "Use another address" }).click();
      await expect(page.getByRole("button", { name: /Back to the code/ })).toBeVisible();
      await shot(page, "10-email-with-way-back");
    });

    test("the code step, checking", async ({ page }) => {
      await open(page, only);
      await requestEmail(page);
      mock.hold = "AdvanceFlow";
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("button", { name: "Sign in", exact: true })).toHaveAttribute("aria-disabled", "true");
      await shot(page, "11-code-checking");
      mock.release();
      await expect(page.getByRole("heading", { name: "You're signed in" })).toBeVisible();
      await shot(page, "12-done");
    });

    test("the code step with a link beside the code", async ({ page }) => {
      await open(page, { ...only, preset: "code-and-link" });
      await requestEmail(page);
      await expect(page.getByLabel("Sign-in code")).toBeVisible();
      await shot(page, "13-code-and-link");
    });

    test("the link step and its landing", async ({ page }) => {
      await open(page, { ...only, preset: "link" });
      await expect(page.getByRole("button", { name: "Email me a link" })).toBeVisible();
      await shot(page, "14-email-link-preset");
      const token = await requestLink(page);
      await shot(page, "15-link-check-your-email");
      mock.hold = "VerifyEmailLink";
      await page.goto(`/?show=sign-in&token=${token}`);
      await expect(page.getByRole("status").filter({ hasText: "Checking" })).toBeVisible();
      await shot(page, "16-landing-checking");
      mock.release();
      await expect(page.getByRole("heading", { name: "You're signed in" })).toBeVisible();
    });

    const dead = { expired: "FLOW_STATE_EXPIRED", used: "FLOW_STATE_COMPLETED", invalid: "" };
    for (const [index, [name, state]] of Object.entries(dead).entries()) {
      test(`a link that is ${name}`, async ({ page }) => {
        const token = await requestLink(page);
        if (state) mock.fake.last.flow.state = state;
        await page.goto(`/?show=sign-in&token=${state ? token : "mistyped"}`);
        await expect(page.getByRole("button", { name: "Start again" })).toBeVisible();
        await shot(page, `${17 + index}-link-${name}`);
      });
    }

    test("a link that could not be checked", async ({ page }) => {
      const token = await requestLink(page);
      mock.fail("VerifyEmailLink", "offline");
      await page.goto(`/?show=sign-in&token=${token}`);
      await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
      await shot(page, "20-link-failed");
    });

    test("a link opened in another browser", async ({ page }) => {
      const token = await requestLink(page);
      const phone = await elsewhere(page, token);
      await expect(phone.getByRole("button", { name: "Approve" })).toBeVisible();
      await shot(phone, "21-approval");
      await phone.getByRole("button", { name: "Approve" }).click();
      await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
      await shot(phone, "22-approved");
      await phone.context().close();
      await expect(page.getByRole("heading", { name: /^Continue as/ })).toBeVisible();
      await shot(page, "22-confirm-approval");
    });

    test("a link denied in another browser", async ({ page }) => {
      await page.clock.install();
      const token = await requestLink(page);
      const phone = await elsewhere(page, token);
      await phone.getByRole("button", { name: "Deny" }).click();
      await expect(phone.getByRole("heading", { name: "Sign-in denied" })).toBeVisible();
      await shot(phone, "23-denied");
      await phone.context().close();
      await page.clock.runFor(3_000);
      await expect(page.getByRole("alert")).toContainText("ended");
      await shot(page, "24-email-attempt-ended");
    });

    test("a link that finishes only where it started", async ({ page }) => {
      const token = await requestLink(page);
      mock.fake.last.flow.intent = "FLOW_INTENT_VERIFY_EMAIL";
      const phone = await elsewhere(page, token);
      await expect(phone.getByRole("heading", { name: "Open this link where you started" })).toBeVisible();
      await shot(phone, "25-approval-not-here");
      await phone.context().close();
    });

    test("a step this version does not render", async ({ page }) => {
      mock.fake.futureStep = "required";
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("heading", { name: "Sign-in cannot continue here" })).toBeVisible();
      await shot(page, "26-stopped");
    });

    test("the CAPTCHA", async ({ page, context }) => {
      await mockCaptcha(context);
      mock.fake.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
      await open(page, only);
      await requestEmail(page);
      await expect(page.getByRole("status").filter({ hasText: "security check" })).toBeVisible();
      await shot(page, "27-captcha-waiting");
    });

    test("the project's branding", async ({ page }) => {
      Object.assign(mock.fake.config, {
        productName: "Acme",
        brandColor: "#4f46e5",
        brandTextColor: "#ffffff",
        logoUri: logoImage,
        iconUri: iconImage,
        links: {
          termsUri: "https://example.com/terms",
          privacyUri: "https://example.com/privacy",
          supportUri: "https://example.com/help",
        },
      });
      await open(page, only);
      await expect(page.getByRole("img", { name: "Acme" })).toHaveAttribute("part", "logo");
      await shot(page, "28-branded-email");
      await page.setViewportSize({ width: 320, height: 640 });
      await expect(page.getByRole("img", { name: "Acme" })).toHaveAttribute("part", "brand-icon");
      await shot(page, "38-branded-email-compact");
      await page.setViewportSize({ width: 480, height: 640 });
      await requestEmail(page);
      await expect(page.getByLabel("Sign-in code")).toBeVisible();
      await shot(page, "29-branded-code");
    });

    test("the layouts", async ({ page }) => {
      await open(page, { ...only, layout: "page" });
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await shot(page, "30-layout-page");
      await open(page, { ...only, layout: "bare" });
      await expect(page.getByLabel("Email address")).toBeVisible();
      await shot(page, "31-layout-bare");
    });

    test("a narrow screen and a long code", async ({ page }) => {
      mock.fake.codeLength = 10;
      await page.setViewportSize({ width: 320, height: 640 });
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").pressSequentially("12345");
      await shot(page, "32-narrow-ten-digits");
    });

    test("another language", async ({ page }) => {
      await open(page, { ...only, locale: "ja" });
      await page.getByRole("textbox").fill("ada@example.com");
      await page.getByRole("textbox").press("Enter");
      await expect(page.getByRole("textbox")).toHaveAttribute("autocomplete", "one-time-code");
      await shot(page, "33-code-japanese");
      await open(page, { ...only, locale: "de" });
      await expect(page.getByRole("heading", { name: "Anmelden" })).toBeVisible();
      await shot(page, "34-email-german");
    });

    const everyFactor = () => {
      mock.fake.enable("password", "passkey", "social", "totp");
      mock.fake.user.password = "tr0ub4dor&3-horse";
    };
    const toPassword = async (page: Page, parameters: Record<string, string> = {}) => {
      await open(page, { ...only, ...parameters });
      await requestEmail(page);
      await expect(page.getByLabel("Password", { exact: true })).toBeFocused();
    };

    test("a password", async ({ page }) => {
      mock.fake.enable("password");
      mock.fake.user.password = "tr0ub4dor&3-horse";
      await open(page, only);
      await expect(page.getByRole("button", { name: "Continue" })).toBeVisible();
      await shot(page, "40-email-password-project");
      await toPassword(page);
      await shot(page, "41-password");
      await page.getByLabel("Password", { exact: true }).fill("not-the-password");
      await page.getByRole("button", { name: "Show password" }).click();
      await shot(page, "42-password-shown");
      await page.getByLabel("Password", { exact: true }).press("Enter");
      await expect(page.getByRole("alert")).toContainText("not right");
      await shot(page, "43-password-wrong");
      await page.getByRole("button", { name: "Email me a code instead" }).click();
      await expect(page.getByLabel("Sign-in code")).toBeVisible();
      await shot(page, "44-code-with-password-way-back");
    });

    test("every way to sign in at once", async ({ page }) => {
      everyFactor();
      await open(page, { ...only, passkeys: "button" });
      await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toBeVisible();
      await shot(page, "45-email-every-way");
      await requestEmail(page);
      await expect(page.getByRole("button", { name: "Use a passkey" })).toBeVisible();
      await shot(page, "46-password-every-way");
      await page.setViewportSize({ width: 320, height: 720 });
      await shot(page, "47-password-every-way-narrow");
    });

    test("a forgotten password", async ({ page }) => {
      mock.fake.enable("password");
      mock.fake.user.password = "tr0ub4dor&3-horse";
      await toPassword(page);
      await page.getByRole("button", { name: "Forgot your password?" }).click();
      await expect(page.getByRole("heading", { name: "Reset your password" })).toBeVisible();
      await shot(page, "48-reset-code");
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByLabel("New password")).toBeFocused();
      await shot(page, "49-new-password-reset");
      await enterPassword(page, "short", "New password");
      await expect(page.getByRole("alert")).toContainText("too short");
      await shot(page, "50-new-password-too-short");
    });

    for (const [index, reason] of (["REQUIRED", "BREACHED"] as const).entries()) {
      test(`a password that must change: ${reason}`, async ({ page }) => {
        mock.fake.enable("password");
        mock.fake.user.password = "tr0ub4dor&3-horse";
        mock.fake.user.passwordChange = reason;
        await toPassword(page);
        await enterPassword(page, "tr0ub4dor&3-horse");
        await expect(page.getByLabel("New password")).toBeFocused();
        await shot(page, `${51 + index}-new-password-${reason.toLowerCase()}`);
      });
    }

    test("a password offered at sign-up", async ({ page }) => {
      mock.fake.enable("password");
      mock.fake.userCreated = true;
      mock.fake.passwordAtSignUp = "optional";
      await toPassword(page);
      await page.getByRole("button", { name: "Email me a code instead" }).click();
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("heading", { name: "Create a password" })).toBeVisible();
      await shot(page, "53-new-password-sign-up");
    });

    test("the second factor", async ({ page }) => {
      mock.fake.enable("totp");
      mock.fake.config.secondFactors!.push("AUTH_FACTOR_PASSKEY");
      mock.fake.enable("passkey");
      mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
      mock.fake.user.totp = true;
      mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx"];
      mock.fake.user.passkeys = [{ name: "p1", displayName: "Laptop", credentialId: "Y3JlZA" }];
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByLabel("Authenticator code")).toBeFocused();
      await shot(page, "54-second-factor-totp");
      await page.getByLabel("Authenticator code").fill("000000");
      await expect(page.getByRole("alert")).toContainText("not right");
      await shot(page, "55-second-factor-totp-wrong");
      await page.getByRole("button", { name: "Use a recovery code" }).click();
      await expect(page.getByLabel("Recovery code")).toBeFocused();
      await shot(page, "56-second-factor-recovery-code");
      await page.getByRole("button", { name: "Use a passkey" }).click();
      await expect(page.getByRole("button", { name: "Use a passkey" })).toBeVisible();
      await shot(page, "57-second-factor-passkey");
    });

    test("a second factor the project requires", async ({ page }) => {
      mock.fake.enable("totp");
      mock.fake.config.mfa = "MFA_MODE_REQUIRED";
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
      await shot(page, "58-enroll-totp");
      await page.getByLabel("Code from the app").fill("000000");
      await expect(page.getByRole("alert")).toContainText("not right");
      await shot(page, "59-enroll-totp-wrong");
      mock.fake.enrollmentExpired = true;
      await page.getByLabel("Code from the app").fill(rightTotp);
      await expect(page.getByRole("alert")).toContainText("expired");
      await shot(page, "59-enroll-totp-expired");
      await page.getByLabel("Code from the app").fill(rightTotp);
      await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
      await shot(page, "60-recovery-codes");
      await page.getByRole("button", { name: "Copy" }).click();
      await shot(page, "61-recovery-codes-copied");
    });

    test("a required second factor with a choice", async ({ page }) => {
      mock.fake.enable("totp", "passkey");
      mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
      mock.fake.config.secondFactors!.push("AUTH_FACTOR_PASSKEY");
      mock.fake.config.mfa = "MFA_MODE_REQUIRED";
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("heading", { name: "Set up two-step verification" })).toBeVisible();
      await shot(page, "62-enroll-choice");
    });

    test("the offer to add a passkey", async ({ page }) => {
      mock.fake.enable("passkey");
      mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
      mock.fake.passkeyPrompt = true;
      await virtualAuthenticator(page);
      await open(page, only);
      await requestEmail(page);
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("heading", { name: "Sign in faster next time" })).toBeVisible();
      await shot(page, "63-enroll-passkey-offer");
    });

    test("a social provider", async ({ page }) => {
      mock.fake.enable("social");
      mock.fake.social.confirm = true;
      await open(page, only);
      await shot(page, "64-email-social");
      await page.getByRole("button", { name: "Continue with Google" }).click();
      await page.getByRole("link", { name: "Continue as Ada" }).click();
      await expect(page.getByRole("heading", { name: "Confirm your email address" })).toBeVisible();
      await shot(page, "65-confirm-email");
    });

    test("a social provider that refused", async ({ page }) => {
      mock.fake.enable("social");
      mock.fake.social.error = "access_denied";
      await open(page, only);
      await page.getByRole("button", { name: "Continue with GitHub" }).click();
      await page.getByRole("link", { name: "Continue as Ada" }).click();
      await expect(page.getByRole("alert")).toContainText("did not finish");
      await shot(page, "66-email-social-failed");
    });

    test("only passkeys and social providers", async ({ page }) => {
      mock.fake.enable("passkey", "social");
      mock.fake.config.firstFactors = ["AUTH_FACTOR_PASSKEY", "AUTH_FACTOR_SOCIAL"];
      mock.fake.config.socialProviders = everyProvider;
      await open(page, only);
      await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toBeVisible();
      await shot(page, "67-no-address-ways");
    });

    const profile = { show: "user-profile" };
    const whole = async (page: Page, name: string) => {
      await page.screenshot({
        path: join(directory, `${name}-${scheme}.png`),
        animations: "disabled",
        caret: "hide",
        fullPage: true,
      });
    };
    const section = (page: Page, name: string) => page.getByRole("region", { name });

    test("the profile", async ({ page }) => {
      everyFactor();
      mock.fake.user.totp = true;
      mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx", "1k1m-7q2t-w8zr-4hcx"];
      mock.fake.user.passkeys = [
        { name: "p1", displayName: "MacBook Pro", credentialId: "Y3JlZA", createTime: "2026-10-02T10:00:00Z" },
        {
          name: "p2",
          displayName: "Pixel 11",
          credentialId: "Y3JlZB",
          createTime: "2026-11-14T10:00:00Z",
          lastUseTime: "2026-12-11T08:00:00Z",
        },
      ];
      mock.fake.user.identities = [{ name: "i1", provider: "google", email: "ada@gmail.example" }];
      mock.fake.email = "ada@example.com";
      mock.fake.user.emails = [
        { name: "e1", address: "ada@example.com", verifyTime: "2026-12-01T09:00:00Z", primary: true },
        { name: "e2", address: "ada.lovelace@work.example", verifyTime: "2026-12-02T09:00:00Z" },
        { name: "e3", address: "countess@example.org" },
      ];
      await openSignedIn(page, mock, profile);
      await expect(section(page, "Devices")).toContainText("This device");
      await whole(page, "70-profile");
      await page.setViewportSize({ width: 320, height: 640 });
      await whole(page, "71-profile-narrow");
      await page.setViewportSize({ width: 480, height: 640 });

      await section(page, "Email addresses").getByRole("button", { name: "Add an address" }).click();
      await page.getByLabel("New email address").fill("new@example.com");
      await section(page, "Email addresses").getByRole("button", { name: "Remove: countess@example.org" }).click();
      await section(page, "Password").getByRole("button", { name: "Change password" }).click();
      await section(page, "Passkeys").getByRole("button", { name: "Rename: Pixel 11" }).click();
      await whole(page, "72-profile-forms-open");
    });

    test("the profile of a new account", async ({ page }) => {
      everyFactor();
      mock.fake.user.password = "";
      await virtualAuthenticator(page);
      await openSignedIn(page, mock, profile);
      await expect(section(page, "Devices")).toContainText("This device");
      await whole(page, "73-profile-empty");

      await section(page, "Two-step verification").getByRole("button", { name: "Set up an authenticator app" }).click();
      await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
      await whole(page, "74-profile-totp-setup");
      mock.fake.enrollmentExpired = true;
      await page.getByLabel("Code from the app").fill(rightTotp);
      await page.getByRole("button", { name: "Turn on" }).click();
      await expect(section(page, "Two-step verification").getByRole("alert")).toContainText("expired");
      await whole(page, "74-profile-totp-expired");
      await page.getByLabel("Code from the app").fill(rightTotp);
      await page.getByRole("button", { name: "Turn on" }).click();
      await expect(page.getByRole("dialog")).toContainText("Save your recovery codes");
      await shot(page, "75-profile-recovery-codes-dialog");
      await page.getByRole("button", { name: "I saved them" }).click();
      await expect(section(page, "Two-step verification").getByText("Saved.")).toBeVisible();
      await whole(page, "76-profile-totp-on");
    });

    test("the profile asking who it is", async ({ page }) => {
      everyFactor();
      mock.fake.recent = false;
      await openSignedIn(page, mock, profile);
      await section(page, "Email addresses").getByRole("button", { name: "Add an address" }).click();
      await page.getByLabel("New email address").fill("new@example.com");
      await page.getByLabel("New email address").press("Enter");
      await expect(page.getByRole("dialog")).toContainText("Confirm it's you");
      await shot(page, "77-profile-reauthenticate-password");
      await enterPassword(page.getByRole("dialog"), "tr0ub4dor&3-horse");
      await expect(page.getByRole("dialog")).toContainText("Verify your email address");
      await shot(page, "78-profile-verify-email-dialog");
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(section(page, "Email addresses").getByText("Saved.")).toBeVisible();
      await whole(page, "79-profile-address-added");
    });

    test("the profile asking who it is, with no password", async ({ page }) => {
      mock.fake.enable("passkey");
      mock.fake.user.passkeys = [{ name: "p1", displayName: "MacBook Pro", credentialId: "Y3JlZA" }];
      mock.fake.recent = false;
      await openSignedIn(page, mock, profile);
      await section(page, "Passkeys").getByRole("button", { name: "Remove: MacBook Pro" }).click();
      await section(page, "Passkeys").getByRole("button", { name: "Confirm" }).click();
      await expect(page.getByRole("dialog")).toContainText("Confirm it's you");
      await shot(page, "80-profile-reauthenticate-choose");
    });

    test("the profile when the account cannot be read", async ({ page }) => {
      mock.fail("GetUser", "offline");
      await openSignedIn(page, mock, profile);
      await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
      await shot(page, "81-profile-unreadable");
    });

    test("the user button and the profile", async ({ page }) => {
      await open(page, { menu: "1" });
      await shot(page, "35-signed-out-page");
      await signIn(page);
      await shot(page, "36-signed-in-page");
      await page.getByRole("button", { name: /Account menu/ }).click();
      await expect(page.getByRole("menuitem", { name: "Sign out" })).toBeVisible();
      await page.getByRole("menuitem", { name: "Sign out" }).hover();
      await shot(page, "37-user-menu-open");
    });
  });
}
