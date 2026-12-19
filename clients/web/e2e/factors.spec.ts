import { type Page, expect, test } from "@playwright/test";

import {
  MockInstance,
  enterPassword,
  events,
  everyProvider,
  mockCaptcha,
  open,
  origin,
  renewedTotpKey,
  requestEmail,
  rightCode,
  rightTotp,
  totpKey,
  virtualAuthenticator,
} from "./mock.js";

let mock: MockInstance;

test.beforeEach(async ({ context }) => {
  mock = await MockInstance.attach(context);
});

const only = { show: "sign-in" };
const password = "tr0ub4dor&3-horse";
const signedIn = (page: Page) => page.getByRole("heading", { name: "You're signed in" });
const alert = (page: Page) => page.getByRole("alert");
const passwordInput = (page: Page) => page.getByRole("textbox", { name: "Password", exact: true });
const inputs = () => mock.requests("AdvanceFlow").map((request) => request["input"]);
const grouped = (key: string) => key.replace(/(.{4})(?=.)/g, "$1 ");

async function emailCode(page: Page): Promise<void> {
  await requestEmail(page);
  await page.getByLabel("Sign-in code").fill(rightCode);
}

test.describe("a password", () => {
  test.beforeEach(() => {
    mock.fake.enable("password");
    mock.fake.user.password = password;
  });

  test("signs in after the address, by keyboard alone, and sends no email", async ({ page }) => {
    await open(page, { ...only, autofocus: "" });
    await expect(page.getByRole("button", { name: "Continue" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Enter your email address to continue.");
    await page.keyboard.type("ada@example.com");
    await page.keyboard.press("Enter");

    await expect(passwordInput(page)).toBeFocused();
    await expect(passwordInput(page)).toHaveAttribute("autocomplete", "current-password");
    await expect(page.locator("emailauthn-sign-in")).toContainText("Enter the password for ada@example.com.");
    await expect(page.locator("emailauthn-sign-in input[autocomplete=username]")).toHaveValue("ada@example.com");
    await page.keyboard.type(password);
    await page.keyboard.press("Enter");

    await expect(signedIn(page)).toBeFocused();
    expect(mock.requests("CreateFlow")).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com", locale: "en", offerEnrollment: true },
    ]);
    expect(inputs()).toEqual([{ password }]);
    expect(mock.fake.sent).toBe(0);
  });

  test("can be shown and hidden while it is typed", async ({ page }) => {
    await open(page, only);
    await requestEmail(page);
    await passwordInput(page).fill("secret words");
    await expect(passwordInput(page)).toHaveAttribute("type", "password");
    const show = page.getByRole("button", { name: "Show password" });
    await expect(show).toHaveAttribute("aria-controls", "password");
    await show.click();
    await expect(passwordInput(page)).toHaveAttribute("type", "text");
    await expect(passwordInput(page)).toHaveValue("secret words");
    await page.getByRole("button", { name: "Hide password" }).click();
    await expect(passwordInput(page)).toHaveAttribute("type", "password");
  });

  test("a wrong one is said in words, and the field is ready for another", async ({ page }) => {
    await open(page, only);
    await requestEmail(page);
    await enterPassword(page, "not-the-password");
    await expect(alert(page)).toHaveText("That password is not right. Try again.");
    await expect(passwordInput(page)).toBeFocused();
    await expect(passwordInput(page)).toHaveValue("");
    await expect(passwordInput(page)).toHaveAttribute("aria-invalid", "true");
    expect(await events(page)).toContain('emailauthn-error {"reason":"PASSWORD_INCORRECT"');

    await enterPassword(page, password);
    await expect(signedIn(page)).toBeVisible();
  });

  test("passes the project's CAPTCHA with the password", async ({ page, context }) => {
    await mockCaptcha(context);
    mock.fake.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    await open(page, only);
    await requestEmail(page);
    await enterPassword(page, password);
    await expect(page.getByRole("status").filter({ hasText: "security check" })).toHaveText(
      "Complete the security check to continue.",
    );
    await page.getByRole("button", { name: "I am human" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("CreateFlow")[0]).not.toHaveProperty("captchaToken");
    expect(mock.requests("AdvanceFlow")).toMatchObject([{ input: { password }, captchaToken: "captcha-1" }]);
  });

  test("too many wrong ones are said in words", async ({ page }) => {
    mock.fail("AdvanceFlow", { reason: "TOO_MANY_ATTEMPTS", code: "resource_exhausted", status: 429 });
    await open(page, only);
    await requestEmail(page);
    await enterPassword(page, password);
    await expect(alert(page)).toHaveText("Too many wrong attempts. Wait a while, then try again.");
  });

  test("gives way to an emailed code, and comes back", async ({ page }) => {
    await open(page, only);
    await requestEmail(page);
    await page.getByRole("button", { name: "Email me a code instead" }).click();
    await expect(page.getByLabel("Sign-in code")).toBeFocused();
    expect(inputs()).toEqual([{ sendEmail: { locale: "en" } }]);

    await page.getByRole("button", { name: "Use your password instead" }).click();
    await expect(passwordInput(page)).toBeFocused();
    await page.getByRole("button", { name: "Email me a code instead" }).click();
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(signedIn(page)).toBeVisible();
  });

  test("a forgotten one is reset through the email, with each refusal in words", async ({ page }) => {
    await open(page, only);
    await requestEmail(page);
    await page.getByRole("button", { name: "Forgot your password?" }).click();
    await expect(page.getByRole("heading", { name: "Reset your password" })).toBeVisible();
    await page.getByLabel("Sign-in code").fill(rightCode);

    const next = page.getByRole("textbox", { name: "New password", exact: true });
    await expect(page.getByRole("heading", { name: "Choose a new password" })).toBeVisible();
    await expect(next).toBeFocused();
    await expect(next).toHaveAttribute("autocomplete", "new-password");
    await expect(next).toHaveAccessibleDescription("At least 8 characters.");

    await enterPassword(page, "short", "New password");
    await expect(alert(page)).toHaveText("That password is too short. Use at least 8 characters.");
    await expect(next).toHaveAttribute("aria-invalid", "true");
    await enterPassword(page, "correct horse battery staple", "New password");
    await expect(alert(page)).toHaveText("That password appeared in a known data breach. Choose another.");
    await enterPassword(page, "a much better passphrase", "New password");
    await expect(signedIn(page)).toBeVisible();
    expect(mock.fake.user.password).toBe("a much better passphrase");
    expect(inputs()[0]).toEqual({ forgotPassword: {} });
  });

  const changes = {
    REQUIRED: "You need a new password before you continue.",
    BREACHED: "Your password appeared in a known data breach. Choose a new one to keep your account safe.",
  } as const;
  for (const [reason, says] of Object.entries(changes)) {
    test(`one that must change says why: ${reason}`, async ({ page }) => {
      mock.fake.user.passwordChange = reason as keyof typeof changes;
      await open(page, only);
      await requestEmail(page);
      await enterPassword(page, password);
      await expect(page.getByRole("heading", { name: "Choose a new password" })).toBeVisible();
      await expect(page.locator("emailauthn-sign-in")).toContainText(says);
      await expect(page.getByRole("button", { name: "Not now" })).toBeHidden();
      await enterPassword(page, "a much better passphrase", "New password");
      await expect(signedIn(page)).toBeVisible();
    });
  }

  test("a new account is offered one, and may decline", async ({ page }) => {
    mock.fake.userCreated = true;
    mock.fake.passwordAtSignUp = "optional";
    mock.fake.user.password = "";
    await open(page, only);
    await requestEmail(page);
    await page.getByRole("button", { name: "Email me a code instead" }).click();
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(page.getByRole("heading", { name: "Create a password" })).toBeVisible();
    await page.getByRole("button", { name: "Not now" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(inputs().at(-1)).toEqual({ skip: {} });
    expect(mock.fake.user.password).toBe("");
  });
});

test.describe("a passkey", () => {
  test.beforeEach(() => {
    mock.fake.enable("passkey");
  });

  test("is offered after a sign-in, made by the browser, and then signs in with no address", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    mock.fake.passkeyPrompt = true;
    const authenticator = await virtualAuthenticator(page);
    await open(page, { passkeys: "button" });
    await emailCode(page);

    await expect(page.getByRole("heading", { name: "Sign in faster next time" })).toBeFocused();
    await page.getByRole("button", { name: "Add a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(await authenticator.credentials()).toBe(1);
    expect(mock.fake.user.passkeys).toHaveLength(1);

    await page.getByRole("button", { name: /Account menu/ }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    const create = mock.requests("CreateFlow").length;
    await page.getByRole("button", { name: "Sign in with a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("CreateFlow").slice(create)).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", locale: "en", offerEnrollment: true },
    ]);
    expect(inputs().at(-1)).toHaveProperty("passkeyAssertion");
    expect(mock.fake.sent).toBe(1);
  });

  test("the offer can be declined", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    mock.fake.passkeyPrompt = true;
    await virtualAuthenticator(page);
    await open(page, only);
    await emailCode(page);
    await page.getByRole("button", { name: "Not now" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(inputs().at(-1)).toEqual({ skip: {} });
    expect(mock.fake.user.passkeys).toHaveLength(0);
  });

  test("a browser without passkeys shows no way to use one, and asks for no offer", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    mock.fake.passkeyPrompt = true;
    await open(page, { ...only, passkeys: "none" });
    await expect(page.getByLabel("Email address")).toBeVisible();
    await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toHaveCount(0);
    await emailCode(page);
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("CreateFlow")[0]).not.toHaveProperty("offerEnrollment");
  });

  test("signs in by its button where the project takes no address, in a browser that offers autofill", async ({
    page,
  }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    mock.fake.passkeyPrompt = true;
    await virtualAuthenticator(page);
    await open(page, only);
    expect(await page.evaluate(() => PublicKeyCredential.isConditionalMediationAvailable())).toBe(true);
    await emailCode(page);
    await page.getByRole("button", { name: "Add a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    await page.evaluate(() => localStorage.clear());

    mock.fake.config.firstFactors = ["AUTH_FACTOR_PASSKEY"];
    const create = mock.requests("CreateFlow").length;
    await open(page, only);
    await expect(page.locator("emailauthn-sign-in")).toContainText("Choose how to sign in.");
    expect(mock.requests("CreateFlow")).toHaveLength(create);
    await page.getByRole("button", { name: "Sign in with a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("CreateFlow")).toHaveLength(create + 1);
  });

  test("waits in the address field's autofill where the browser offers it", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    mock.fake.user.passkeys = [
      { name: "projects/acme/users/u1/passkeys/p1", displayName: "Laptop", credentialId: "Y3JlZA" },
    ];
    await page.addInitScript(() => {
      PublicKeyCredential.isConditionalMediationAvailable = async () => true;
      const waiting: { asked: number; aborted: number; pick?: (credential: unknown) => void } = {
        asked: 0,
        aborted: 0,
      };
      Object.assign(globalThis, { waiting });
      navigator.credentials.get = (options) =>
        new Promise((resolve, reject) => {
          if (options?.mediation !== "conditional")
            return reject(new DOMException("no dialog here", "NotAllowedError"));
          waiting.asked++;
          options.signal?.addEventListener("abort", () => {
            waiting.aborted++;
            reject(new DOMException("aborted", "AbortError"));
          });
          const challenge = btoa(String.fromCharCode(...new Uint8Array(options.publicKey!.challenge as ArrayBuffer)))
            .replaceAll("+", "-")
            .replaceAll("/", "_")
            .replaceAll("=", "");
          waiting.pick = () =>
            resolve({
              toJSON: () => ({
                id: "Y3JlZA",
                rawId: "Y3JlZA",
                type: "public-key",
                response: { clientDataJSON: btoa(JSON.stringify({ challenge })) },
              }),
            } as unknown as Credential);
        });
    });
    await open(page, only);
    await expect(page.getByLabel("Email address")).toHaveAttribute("autocomplete", "username webauthn");
    await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toBeHidden();
    await expect
      .poll(() => page.evaluate(() => (globalThis as never as { waiting: { asked: number } }).waiting.asked))
      .toBe(1);
    expect(mock.requests("CreateFlow")).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", locale: "en", offerEnrollment: true },
    ]);

    await page.evaluate(() => (globalThis as never as { waiting: { pick(): void } }).waiting.pick());
    await expect(signedIn(page)).toBeVisible();
    expect(inputs().at(-1)).toHaveProperty("passkeyAssertion");
    expect(mock.fake.sent).toBe(0);
  });

  test("the autofill wait ends when the user types an address instead", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    await page.addInitScript(() => {
      PublicKeyCredential.isConditionalMediationAvailable = async () => true;
      const waiting = { asked: 0, aborted: 0 };
      Object.assign(globalThis, { waiting });
      navigator.credentials.get = (options) =>
        new Promise((_resolve, reject) => {
          waiting.asked++;
          options?.signal?.addEventListener("abort", () => {
            waiting.aborted++;
            reject(new DOMException("aborted", "AbortError"));
          });
        });
    });
    const waiting = () =>
      page.evaluate(() => (globalThis as never as { waiting: { asked: number; aborted: number } }).waiting);
    await open(page, only);
    await expect.poll(async () => (await waiting()).asked).toBe(1);
    await requestEmail(page);
    await expect(page.getByLabel("Sign-in code")).toBeFocused();
    await expect.poll(async () => (await waiting()).aborted).toBe(1);
    await expect(alert(page)).toHaveText("");
    await expect.poll(() => inputs().filter((input) => (input as { cancel?: unknown }).cancel).length).toBe(1);
  });

  test("a passkey the instance refuses is said in words, and another try works", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_PASSKEY"];
    mock.fake.passkeyPrompt = true;
    await virtualAuthenticator(page);
    await open(page, { passkeys: "button" });
    await emailCode(page);
    await page.getByRole("button", { name: "Add a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    await page.getByRole("button", { name: /Account menu/ }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();

    const [kept] = mock.fake.user.passkeys.splice(0);
    await page.getByRole("button", { name: "Sign in with a passkey" }).click();
    await expect(alert(page)).toHaveText("That passkey could not be used. Try again, or sign in another way.");
    mock.fake.user.passkeys.push(kept!);
    await page.getByRole("button", { name: "Sign in with a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
  });

  test("is the second step of an account that has one", async ({ page }) => {
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    mock.fake.config.secondFactors = ["AUTH_FACTOR_PASSKEY"];
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await virtualAuthenticator(page);
    await open(page);
    await emailCode(page);
    await expect(page.getByRole("heading", { name: "Set up two-step verification" })).toBeVisible();
    await page.getByRole("button", { name: "Add a passkey" }).click();
    await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
    await page.getByRole("button", { name: "I saved them" }).click();
    await expect(signedIn(page)).toBeVisible();

    await page.getByRole("button", { name: /Account menu/ }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await emailCode(page);
    await expect(page.getByRole("heading", { name: "Two-step verification" })).toBeFocused();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Use your passkey to continue.");
    await page.getByRole("button", { name: "Use a passkey" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(inputs().at(-1)).toHaveProperty("passkeyAssertion");
  });
});

test.describe("a social provider", () => {
  test.beforeEach(() => {
    mock.fake.enable("social");
  });

  test("marks each brand with its own icon, and a generic provider with the sign-in arrow", async ({ page }) => {
    mock.fake.config.socialProviders = everyProvider;
    await open(page);
    await expect(page.getByRole("button", { name: "Continue with Okta" })).toBeVisible();
    const paths = await page
      .locator("svg[part=mark] path")
      .evaluateAll((marks) => marks.map((mark) => mark.getAttribute("d")));
    expect(paths).toHaveLength(everyProvider.length);
    expect(new Set(paths).size).toBe(everyProvider.length);
  });

  test("has a button per provider with its brand's mark, and signs in on the way back", async ({ page }) => {
    await open(page);
    const google = page.getByRole("button", { name: "Continue with Google" });
    await expect(google).toBeVisible();
    await expect(page.getByRole("button", { name: "Continue with GitHub" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in").locator("img, image, use")).toHaveCount(0);
    await expect(google.locator("svg[part=mark]")).toHaveAttribute("aria-hidden", "true");

    await google.click();
    await expect(page.getByRole("heading", { name: "Provider" })).toBeVisible();
    expect(mock.requests("CreateFlow")).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", locale: "en", offerEnrollment: true },
    ]);
    expect(inputs()).toEqual([{ startSocial: { provider: "google", returnUri: `${origin}/` } }]);

    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(page.url()).toBe(`${origin}/`);
    expect(inputs().at(-1)).toHaveProperty("socialResult");
    expect(await events(page)).toContain("emailauthn-sign-in");
  });

  test("an address the provider did not prove is confirmed by a code", async ({ page }) => {
    mock.fake.social.confirm = true;
    await open(page);
    await page.getByRole("button", { name: "Continue with Google" }).click();
    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(page.getByRole("heading", { name: "Confirm your email address" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in")).toContainText(
      "To finish signing in, enter the code we sent to ada@example.com.",
    );
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(signedIn(page)).toBeVisible();
  });

  test("a provider that did not finish says so at the start", async ({ page }) => {
    mock.fake.social.error = "access_denied";
    await open(page);
    await page.getByRole("button", { name: "Continue with GitHub" }).click();
    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(alert(page)).toHaveText("That sign-in did not finish. Try again.");
    await expect(page.getByLabel("Email address")).toBeVisible();
    expect(page.url()).toBe(`${origin}/`);
    await expect(page.getByRole("button", { name: "Continue with GitHub" })).toBeEnabled();
  });

  test("a provider that will not start says so and leaves the page where it is", async ({ page }) => {
    mock.fail("AdvanceFlow", { reason: "SOCIAL_PROVIDER_ERROR", code: "unavailable", status: 503 });
    await open(page);
    await page.getByRole("button", { name: "Continue with Google" }).click();
    await expect(alert(page)).toHaveText("That sign-in did not finish. Try again.");
    expect(page.url()).toContain(origin);
  });
});

test.describe("an authenticator app", () => {
  test.beforeEach(() => {
    mock.fake.enable("totp");
  });

  test("is the second step, with a recovery code as the other way", async ({ page }) => {
    mock.fake.user.totp = true;
    mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx", "1k1m-7q2t-w8zr-4hcx"];
    await open(page, only);
    await emailCode(page);

    const code = page.getByLabel("Authenticator code");
    await expect(code).toBeFocused();
    await expect(code).toHaveAttribute("autocomplete", "one-time-code");
    await expect(page.getByRole("heading", { name: "Two-step verification" })).toBeVisible();
    await code.fill("000000");
    await expect(alert(page)).toHaveText("That code is not right. Check your authenticator app and try again.");
    await expect(code).toBeFocused();
    await expect(code).toHaveValue("");

    await page.getByRole("button", { name: "Use a recovery code" }).click();
    const recovery = page.getByLabel("Recovery code");
    await expect(recovery).toBeFocused();
    await expect(alert(page)).toHaveText("");
    await recovery.fill("nope-nope-nope-nope");
    await recovery.press("Enter");
    await expect(alert(page)).toHaveText("That recovery code is not right, or it was already used.");
    await page.getByRole("button", { name: "Use your authenticator app" }).click();
    await page.getByLabel("Authenticator code").fill(rightTotp);
    await expect(signedIn(page)).toBeVisible();
    expect(inputs().slice(-3)).toEqual([
      { totpCode: "000000" },
      { recoveryCode: "nope-nope-nope-nope" },
      { totpCode: rightTotp },
    ]);
  });

  test("a recovery code signs in once", async ({ page }) => {
    mock.fake.user.totp = true;
    mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx", "1k1m-7q2t-w8zr-4hcx"];
    await open(page, only);
    await emailCode(page);
    await page.getByRole("button", { name: "Use a recovery code" }).click();
    await page.getByLabel("Recovery code").fill("1k0m-7q2t-w8zr-4hcx");
    await page.getByLabel("Recovery code").press("Enter");
    await expect(signedIn(page)).toBeVisible();
    expect(mock.fake.user.recoveryCodes).toEqual(["1k1m-7q2t-w8zr-4hcx"]);
  });

  test("is set up where the project requires a second step: its key, then the codes, shown once", async ({
    page,
    context,
  }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);

    await expect(page.getByRole("heading", { name: "Set up your authenticator app" })).toBeVisible();
    const qr = page.getByRole("img", { name: "QR code for your authenticator app" });
    await expect(qr).toBeVisible();
    expect(await qr.evaluate((element) => element.localName)).toBe("svg");
    await expect(page.locator("emailauthn-sign-in [part=key]")).toHaveText(grouped(totpKey));
    await page.getByRole("button", { name: "Copy" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Copied." })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(totpKey);

    const code = page.getByLabel("Code from the app");
    await code.fill("000000");
    await expect(alert(page)).toHaveText("That code is not right. Check your authenticator app and try again.");
    await code.fill(rightTotp);

    await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeFocused();
    const codes = page.locator("emailauthn-sign-in [part=codes] li");
    await expect(codes).toHaveCount(10);
    const listed = await codes.allInnerTexts();
    expect(listed.every((one) => /^[0-9a-z]{4}(-[0-9a-z]{4}){3}$/.test(one))).toBe(true);
    await page.getByRole("button", { name: "Copy" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(listed.join("\n"));
    const download = page.getByRole("link", { name: "Download" });
    await expect(download).toHaveAttribute("download", "recovery-codes.txt");
    expect(decodeURIComponent((await download.getAttribute("href")) ?? "")).toBe(
      `data:text/plain;charset=utf-8,${listed.join("\n")}\n`,
    );

    await expect(page.getByText("Signed out", { exact: true })).toBeVisible();
    expect(await events(page)).not.toContain("emailauthn-sign-in ");
    await page.getByRole("button", { name: "I saved them" }).click();
    await expect(signedIn(page)).toBeVisible();
    await expect(page.getByText("Signed out", { exact: true })).toBeHidden();
    expect(mock.fake.user.totp).toBe(true);
  });

  test("a setup that outlasted its key goes on with a new one and says the old one expired", async ({ page }) => {
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    const key = page.locator("emailauthn-sign-in [part=key]");
    const qr = page.getByRole("img", { name: "QR code for your authenticator app" });
    await expect(key).toHaveText(grouped(totpKey));
    const drawn = await qr.innerHTML();
    await expect(page.getByRole("button", { name: "Back" })).toBeHidden();
    await expect(page.getByRole("button", { name: "Not now" })).toBeHidden();

    mock.fake.enrollmentExpired = true;
    const code = page.getByLabel("Code from the app");
    await code.fill(rightTotp);
    await expect(alert(page)).toHaveText(
      "That setup key expired. Scan the new code with your authenticator app, or enter the new key by hand.",
    );
    await expect(key).toHaveText(grouped(renewedTotpKey));
    expect(await qr.innerHTML()).not.toBe(drawn);
    await expect(code).toHaveValue("");
    await expect(code).toBeFocused();
    await expect(page.getByRole("button", { name: "Turn on" })).not.toHaveAttribute("aria-disabled", "true");
    expect(inputs().slice(-2)).toEqual([{ confirmTotpEnrollment: rightTotp }, { beginTotpEnrollment: {} }]);

    await code.fill("000000");
    await expect(alert(page)).toHaveText("That code is not right. Check your authenticator app and try again.");
    await code.fill(rightTotp);
    await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeFocused();
    expect(mock.fake.user.totp).toBe(true);
  });

  test("a page reloaded before the codes were saved signs in again, through the new second step", async ({ page }) => {
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    await page.getByLabel("Code from the app").fill(rightTotp);
    await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
    await page.reload();
    await expect(page.getByLabel("Email address")).toBeVisible();
    await expect(page.getByText("Signed out", { exact: true })).toBeVisible();
    await emailCode(page);
    await page.getByLabel("Authenticator code").fill(rightTotp);
    await expect(signedIn(page)).toBeVisible();
  });

  test("a project that requires a second step offers each kind it takes", async ({ page }) => {
    mock.fake.enable("passkey");
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    mock.fake.config.secondFactors = ["AUTH_FACTOR_TOTP", "AUTH_FACTOR_PASSKEY"];
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await virtualAuthenticator(page);
    await open(page, only);
    await emailCode(page);
    await expect(page.getByRole("heading", { name: "Set up two-step verification" })).toBeFocused();
    await expect(page.getByRole("button", { name: "Not now" })).toBeHidden();
    await page.getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(page.getByRole("heading", { name: "Set up your authenticator app" })).toBeFocused();
    await page.getByRole("button", { name: "Back" }).click();
    await expect(page.getByRole("button", { name: "Add a passkey" })).toBeVisible();
  });
});

test.describe("the ways a step offers", () => {
  test("a project with no email sign-in shows its ways and no address field", async ({ page }) => {
    mock.fake.enable("passkey", "social");
    mock.fake.config.firstFactors = ["AUTH_FACTOR_PASSKEY", "AUTH_FACTOR_SOCIAL"];
    await open(page, { ...only, passkeys: "button" });
    await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Continue with Google" })).toBeVisible();
    await expect(page.getByLabel("Email address")).toHaveCount(0);
    await expect(page.locator("emailauthn-sign-in")).toContainText("Choose how to sign in.");
  });

  test("a known address with every way has each one a click away", async ({ page }) => {
    mock.fake.enable("password", "passkey", "social");
    mock.fake.user.password = password;
    await open(page, { ...only, passkeys: "button" });
    await requestEmail(page);
    await expect(passwordInput(page)).toBeFocused();
    for (const name of ["Use a passkey", "Continue with Google", "Continue with GitHub", "Email me a code instead"]) {
      await expect(page.getByRole("button", { name })).toBeVisible();
    }
    await page.getByRole("button", { name: "Use another address" }).click();
    await expect(page.getByLabel("Email address")).toBeFocused();
  });
});
