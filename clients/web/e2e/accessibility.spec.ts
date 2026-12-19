import { type Page, expect, test } from "@playwright/test";

import {
  MockInstance,
  accessibilityFailures,
  endUserSurface,
  enterPassword,
  iconImage,
  logoImage,
  mockCaptcha,
  open,
  openSignedIn,
  requestEmail,
  rightCode,
  rightTotp,
  signIn,
  userName,
} from "./mock.js";

let mock: MockInstance;

test.beforeEach(async ({ context }) => {
  mock = await MockInstance.attach(context);
});

const password = "tr0ub4dor&3-horse";

function everyFactor(): void {
  mock.fake.enable("password", "passkey", "social", "totp");
  mock.fake.user.password = password;
}

async function emailCode(page: Page): Promise<void> {
  await requestEmail(page);
  await page.getByLabel("Sign-in code").fill(rightCode);
}

/** A user with something in every section of the profile. */
function fullAccount(): void {
  everyFactor();
  mock.fake.user.totp = true;
  mock.fake.user.recoveryCodes = ["1k0m-7q2t-w8zr-4hcx", "1k1m-7q2t-w8zr-4hcx"];
  mock.fake.user.passkeys = [
    {
      name: `${userName}/passkeys/p1`,
      displayName: "Laptop",
      credentialId: "Y3JlZA",
      createTime: "2026-10-02T10:00:00Z",
    },
  ];
  mock.fake.user.identities = [
    { name: `${userName}/socialIdentities/i1`, provider: "google", email: "ada@gmail.example" },
  ];
  mock.fake.user.emails = [
    { name: `${userName}/emails/e1`, address: "ada@example.com", verifyTime: "2026-12-01T09:00:00Z", primary: true },
    { name: `${userName}/emails/e2`, address: "countess@example.org" },
  ];
}

const region = (page: Page, name: string) => page.getByRole("region", { name });

async function requestLink(page: Page): Promise<string> {
  await open(page, { preset: "link" });
  await requestEmail(page);
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
  return mock.fake.last.linkToken;
}

async function elsewhere(page: Page, token: string, colorScheme: "light" | "dark"): Promise<Page> {
  const other = await page.context().browser()!.newContext({ colorScheme });
  await mock.attach(other);
  const phone = await other.newPage();
  await phone.goto(`http://localhost:5196/?token=${token}`);
  return phone;
}

// Each state is reached, then checked with axe (WCAG 2.2 A and AA, and its best practices) and read for a
// vendor's name: what an end user sees and hears names only the customer's product.
const states: Record<string, (page: Page, scheme: "light" | "dark") => Promise<Page | void>> = {
  "the email step": async (page) => {
    await open(page);
    await expect(page.getByLabel("Email address")).toBeVisible();
  },
  "the email step refusing an address": async (page) => {
    await open(page);
    await requestEmail(page, "ada at example");
    await expect(page.getByRole("alert")).not.toBeEmpty();
  },
  "the email step with the project's branding, links, and CAPTCHA": async (page) => {
    await mockCaptcha(page.context());
    Object.assign(mock.fake.config, {
      productName: "Acme",
      brandColor: "#4f46e5",
      brandTextColor: "#ffffff",
      captcha: { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" },
      links: {
        termsUri: "https://example.com/terms",
        privacyUri: "https://example.com/privacy",
        supportUri: "https://example.com/help",
      },
    });
    await open(page);
    await requestEmail(page);
    await expect(page.getByRole("status").filter({ hasText: "security check" })).toBeVisible();
  },
  "the email step, narrow, with the project's icon in place of its logo": async (page) => {
    Object.assign(mock.fake.config, { productName: "Acme", logoUri: logoImage, iconUri: iconImage });
    await page.setViewportSize({ width: 320, height: 640 });
    await open(page);
    await expect(page.getByRole("img", { name: "Acme" })).toHaveAttribute("part", "brand-icon");
  },
  "the code step": async (page) => {
    await open(page);
    await requestEmail(page);
    await expect(page.getByLabel("Sign-in code")).toBeFocused();
  },
  "the code step after a wrong code": async (page) => {
    await open(page);
    await requestEmail(page);
    await page.getByLabel("Sign-in code").fill("000000");
    await expect(page.getByRole("alert")).not.toBeEmpty();
  },
  "the code step with a way back": async (page) => {
    await open(page, { preset: "code-and-link" });
    await requestEmail(page);
    await page.getByRole("button", { name: "Use another address" }).click();
    await expect(page.getByRole("button", { name: /Back to the code/ })).toBeVisible();
  },
  "the link step": async (page) => {
    await requestLink(page);
  },
  "a link that expired": async (page) => {
    const token = await requestLink(page);
    mock.fake.last.flow.state = "FLOW_STATE_EXPIRED";
    await page.goto(`/?token=${token}`);
    await expect(page.getByRole("heading", { name: "This link expired" })).toBeVisible();
  },
  "a link that could not be checked": async (page) => {
    const token = await requestLink(page);
    mock.fail("VerifyEmailLink", "offline");
    await page.goto(`/?token=${token}`);
    await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
  },
  "a link asking another browser to approve": async (page, scheme) => {
    const phone = await elsewhere(page, await requestLink(page), scheme);
    await expect(phone.getByRole("button", { name: "Approve" })).toBeVisible();
    return phone;
  },
  "a link another browser approved": async (page, scheme) => {
    const phone = await elsewhere(page, await requestLink(page), scheme);
    await phone.getByRole("button", { name: "Approve" }).click();
    await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
    return phone;
  },
  "a sign-in another browser approved, to confirm": async (page, scheme) => {
    const phone = await elsewhere(page, await requestLink(page), scheme);
    await phone.getByRole("button", { name: "Approve" }).click();
    await expect(page.getByRole("heading", { name: "Continue as ada@example.com?" })).toBeVisible();
  },
  "a link another browser cannot approve": async (page, scheme) => {
    const token = await requestLink(page);
    mock.fake.last.flow.intent = "FLOW_INTENT_REAUTHENTICATE";
    const phone = await elsewhere(page, token, scheme);
    await expect(phone.getByRole("heading", { name: "Open this link where you started" })).toBeVisible();
    return phone;
  },
  "a step this version does not render": async (page) => {
    mock.fake.futureStep = "required";
    await open(page);
    await requestEmail(page);
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(page.getByRole("heading", { name: "Sign-in cannot continue here" })).toBeVisible();
  },
  "every way to sign in at once": async (page) => {
    everyFactor();
    await open(page, { passkeys: "button" });
    await expect(page.getByRole("button", { name: "Sign in with a passkey" })).toBeVisible();
  },
  "the password step": async (page) => {
    everyFactor();
    await open(page, { passkeys: "button" });
    await requestEmail(page);
    await expect(page.getByRole("textbox", { name: "Password", exact: true })).toBeFocused();
  },
  "the password step after a wrong password, shown": async (page) => {
    everyFactor();
    await open(page);
    await requestEmail(page);
    await enterPassword(page, "not-the-password");
    await expect(page.getByRole("alert")).not.toBeEmpty();
    await page.getByRole("textbox", { name: "Password", exact: true }).fill("another");
    await page.getByRole("button", { name: "Show password" }).click();
  },
  "a new password, refused": async (page) => {
    everyFactor();
    mock.fake.user.passwordChange = "BREACHED";
    await open(page);
    await requestEmail(page);
    await enterPassword(page, password);
    await enterPassword(page, "short", "New password");
    await expect(page.getByRole("alert")).not.toBeEmpty();
  },
  "a password offered at sign-up": async (page) => {
    mock.fake.enable("password");
    mock.fake.userCreated = true;
    mock.fake.passwordAtSignUp = "optional";
    await open(page);
    await requestEmail(page);
    await page.getByRole("button", { name: "Email me a code instead" }).click();
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(page.getByRole("button", { name: "Not now" })).toBeVisible();
  },
  "the second step: an authenticator code, refused": async (page) => {
    fullAccount();
    await open(page);
    await requestEmail(page);
    await enterPassword(page, password);
    await page.getByLabel("Authenticator code").fill("000000");
    await expect(page.getByRole("alert")).not.toBeEmpty();
  },
  "the second step: a recovery code": async (page) => {
    fullAccount();
    await open(page);
    await requestEmail(page);
    await enterPassword(page, password);
    await page.getByRole("button", { name: "Use a recovery code" }).click();
    await expect(page.getByLabel("Recovery code")).toBeFocused();
  },
  "the second step: a passkey": async (page) => {
    fullAccount();
    mock.fake.config.secondFactors = ["AUTH_FACTOR_TOTP", "AUTH_FACTOR_PASSKEY"];
    await open(page);
    await requestEmail(page);
    await enterPassword(page, password);
    await page.getByRole("button", { name: "Use a passkey" }).click();
    await expect(page.getByRole("button", { name: "Use your authenticator app" })).toBeVisible();
  },
  "setting up an authenticator app": async (page) => {
    mock.fake.enable("totp");
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
  },
  "an authenticator setup whose key expired": async (page) => {
    mock.fake.enable("totp");
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
    mock.fake.enrollmentExpired = true;
    await page.getByLabel("Code from the app").fill(rightTotp);
    await expect(page.getByRole("alert")).toContainText("expired");
  },
  "the recovery codes": async (page) => {
    mock.fake.enable("totp");
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    await page.getByLabel("Code from the app").fill(rightTotp);
    await expect(page.getByRole("button", { name: "I saved them" })).toBeVisible();
  },
  "the choice of a second step": async (page) => {
    mock.fake.enable("totp", "passkey");
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    mock.fake.config.secondFactors = ["AUTH_FACTOR_TOTP", "AUTH_FACTOR_PASSKEY"];
    mock.fake.config.mfa = "MFA_MODE_REQUIRED";
    await open(page);
    await emailCode(page);
    await expect(page.getByRole("button", { name: "Add a passkey" })).toBeVisible();
  },
  "the offer to add a passkey": async (page) => {
    mock.fake.enable("passkey");
    mock.fake.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    mock.fake.passkeyPrompt = true;
    await open(page);
    await emailCode(page);
    await expect(page.getByRole("button", { name: "Not now" })).toBeVisible();
  },
  "an address to confirm after a provider": async (page) => {
    mock.fake.enable("social");
    mock.fake.social.confirm = true;
    await open(page);
    await page.getByRole("button", { name: "Continue with Google" }).click();
    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(page.getByRole("heading", { name: "Confirm your email address" })).toBeVisible();
  },
  "a provider that did not finish": async (page) => {
    mock.fake.enable("social");
    mock.fake.social.error = "access_denied";
    await open(page);
    await page.getByRole("button", { name: "Continue with Google" }).click();
    await page.getByRole("link", { name: "Continue as Ada" }).click();
    await expect(page.getByRole("alert")).not.toBeEmpty();
  },
  "the profile with every section": async (page) => {
    fullAccount();
    await openSignedIn(page, mock);
    await expect(region(page, "Devices").getByRole("listitem")).toHaveCount(2);
  },
  "the profile with its forms open and a removal asked": async (page) => {
    fullAccount();
    await openSignedIn(page, mock);
    await region(page, "Email addresses").getByRole("button", { name: "Add an address" }).click();
    await region(page, "Password").getByRole("button", { name: "Change password" }).click();
    await region(page, "Passkeys").getByRole("button", { name: "Rename: Laptop" }).click();
    await region(page, "Connected accounts").getByRole("button", { name: "Disconnect: Google" }).click();
    await expect(region(page, "Connected accounts").getByRole("button", { name: /^Confirm/ })).toBeFocused();
  },
  "the profile after a change and a refusal": async (page) => {
    fullAccount();
    await openSignedIn(page, mock);
    await region(page, "Email addresses").getByRole("button", { name: "Add an address" }).click();
    await page.getByLabel("New email address").fill("taken@example.com");
    await page.getByLabel("New email address").press("Enter");
    await expect(region(page, "Email addresses").getByRole("alert")).not.toBeEmpty();
    await region(page, "Devices").getByRole("button", { name: "Sign out everywhere else" }).click();
    await expect(region(page, "Devices").getByRole("status")).not.toBeEmpty();
  },
  "the profile setting up an authenticator app": async (page) => {
    everyFactor();
    await openSignedIn(page, mock);
    await region(page, "Two-step verification").getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
  },
  "the profile's authenticator setup whose key expired": async (page) => {
    everyFactor();
    await openSignedIn(page, mock);
    const twoStep = region(page, "Two-step verification");
    await twoStep.getByRole("button", { name: "Set up an authenticator app" }).click();
    await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
    mock.fake.enrollmentExpired = true;
    await twoStep.getByLabel("Code from the app").fill(rightTotp);
    await twoStep.getByRole("button", { name: "Turn on" }).click();
    await expect(twoStep.getByRole("alert")).toContainText("expired");
  },
  "the profile asking who it is": async (page) => {
    fullAccount();
    mock.fake.recent = false;
    await openSignedIn(page, mock);
    await region(page, "Two-step verification").getByRole("button", { name: "Get new codes" }).click();
    await expect(page.getByRole("dialog").getByRole("heading", { name: "Confirm it's you" })).toBeVisible();
  },
  "the profile showing new recovery codes": async (page) => {
    fullAccount();
    await openSignedIn(page, mock);
    await region(page, "Two-step verification").getByRole("button", { name: "Get new codes" }).click();
    await expect(page.getByRole("dialog").getByRole("button", { name: "I saved them" })).toBeVisible();
  },
  "the profile verifying a new address": async (page) => {
    fullAccount();
    await openSignedIn(page, mock);
    await region(page, "Email addresses").getByRole("button", { name: "Verify: countess@example.org" }).click();
    await expect(page.getByRole("dialog").getByLabel("Sign-in code")).toBeFocused();
  },
  "signed in, with the profile": async (page) => {
    await open(page, { menu: "1" });
    await signIn(page);
    await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
  },
  "the open account menu": async (page) => {
    await open(page, { menu: "1" });
    await signIn(page);
    await page.getByRole("button", { name: /Account menu/ }).click();
    await expect(page.getByRole("menuitem", { name: "Sign out" })).toBeVisible();
  },
  "the page layout": async (page) => {
    await open(page, { layout: "page", show: "sign-in" });
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  },
  "another language": async (page) => {
    await open(page, { locale: "ja" });
    await page.getByRole("textbox").fill("ada@example.com");
    await page.getByRole("textbox").press("Enter");
    await expect(page.getByRole("textbox")).toHaveAttribute("autocomplete", "one-time-code");
  },
};

for (const scheme of ["light", "dark"] as const) {
  test.describe(`${scheme}: axe finds nothing, and no vendor is named, in`, () => {
    test.use({ colorScheme: scheme });
    for (const [name, reach] of Object.entries(states)) {
      test(name, async ({ page }) => {
        const shown = (await reach(page, scheme)) ?? page;
        expect(await accessibilityFailures(shown)).toEqual([]);
        const surface = await endUserSurface(shown);
        expect(surface).not.toMatch(/emailauthn|secured by|powered by/i);
        expect(surface.split("\n").length).toBeGreaterThan(3);
        if (shown !== page) await shown.context().close();
      });
    }
  });
}

test.describe("the color scheme", () => {
  const card = (page: Page) => page.locator("emailauthn-sign-in").locator("[part~=card]");
  const background = (page: Page) => card(page).evaluate((element) => getComputedStyle(element).backgroundColor);

  test("follows the system, and its attribute overrides the system either way", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await open(page, { show: "sign-in" });
    const light = await background(page);
    await page.emulateMedia({ colorScheme: "dark" });
    const dark = await background(page);
    expect(dark).not.toBe(light);

    await page.locator("emailauthn-sign-in").evaluate((element) => element.setAttribute("color-scheme", "light"));
    expect(await background(page)).toBe(light);
    await page.emulateMedia({ colorScheme: "light" });
    await page.locator("emailauthn-sign-in").evaluate((element) => element.setAttribute("color-scheme", "dark"));
    expect(await background(page)).toBe(dark);
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`a ${scheme} element on a page of the other scheme passes axe`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme === "light" ? "dark" : "light" });
      await open(page, { "color-scheme": scheme });
      await signIn(page);
      await page.getByRole("button", { name: /Account menu/ }).click();
      expect(await accessibilityFailures(page)).toEqual([]);
    });
  }
});

test.describe("a narrow screen", () => {
  test.use({ viewport: { width: 320, height: 640 } });

  test("fits a ten-digit code, the longest strings, and the approval without scrolling sideways", async ({
    page,
    browser,
  }) => {
    mock.fake.codeLength = 10;
    const fits = (shown: Page) =>
      shown.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
    await open(page, { locale: "de", preset: "code-and-link" });
    await page.getByRole("textbox").fill("a-rather-long-address-for-a-small-screen@subdomain.example.com");
    await page.getByRole("textbox").press("Enter");
    await expect(page.locator("emailauthn-sign-in [part=code-slot]")).toHaveCount(10);
    expect(await fits(page)).toBe(true);
    await page.getByRole("textbox").fill("0000000000");
    await expect(page.getByRole("alert")).not.toBeEmpty();
    expect(await fits(page)).toBe(true);

    const other = await browser.newContext({ viewport: { width: 320, height: 640 } });
    await mock.attach(other);
    const phone = await other.newPage();
    await phone.goto(`http://localhost:5196/?locale=de&token=${mock.fake.last.linkToken}`);
    await expect(phone.getByRole("button")).toHaveCount(2);
    expect(await fits(phone)).toBe(true);
    await other.close();
  });

  for (const locale of ["de", "ja"]) {
    test(`fits every way to sign in, the authenticator setup, and the recovery codes: ${locale}`, async ({ page }) => {
      const fits = () =>
        page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
      everyFactor();
      mock.fake.user.password = "";
      mock.fake.config.mfa = "MFA_MODE_REQUIRED";
      await open(page, { locale, passkeys: "button", show: "sign-in" });
      await expect(page.getByRole("button")).toHaveCount(4);
      expect(await fits()).toBe(true);
      await page.getByRole("textbox").fill("a-rather-long-address-for-a-small-screen@subdomain.example.com");
      await page.getByRole("textbox").press("Enter");
      await expect(page.getByRole("textbox", { name: /./ })).toHaveAttribute("autocomplete", "current-password");
      expect(await fits()).toBe(true);
      await page.locator("emailauthn-sign-in [part=actions] button").nth(1).click();
      await page.locator("emailauthn-sign-in input[autocomplete=one-time-code]").fill(rightCode);
      await expect(page.getByRole("img")).toBeVisible();
      expect(await fits()).toBe(true);
      await page.locator("emailauthn-sign-in input[autocomplete=one-time-code]").fill(rightTotp);
      await expect(page.locator("emailauthn-sign-in [part=codes] li")).toHaveCount(10);
      expect(await fits()).toBe(true);
    });

    test(`fits the profile with every section and its forms open: ${locale}`, async ({ page }) => {
      fullAccount();
      mock.fake.user.emails[1]!.address = "a-rather-long-address-for-a-small-screen@subdomain.example.com";
      await openSignedIn(page, mock, { locale, show: "user-profile" });
      const profile = page.locator("emailauthn-user-profile");
      await expect(profile.getByRole("heading", { level: 3 })).toHaveCount(6);
      const fits = () =>
        page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
      expect(await fits()).toBe(true);
      const openers = profile.locator("section > .step > .step > button");
      for (let left = await openers.count(); left > 0; left--) await openers.first().click();
      await expect(profile.locator("form")).toHaveCount(2);
      expect(await fits()).toBe(true);
    });
  }
});
