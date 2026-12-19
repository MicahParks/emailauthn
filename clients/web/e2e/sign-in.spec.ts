import { type Page, type Route, expect, test } from "@playwright/test";

import {
  type Failure,
  MockInstance,
  events,
  iconImage,
  logoImage,
  mockCaptcha,
  open,
  openSignedIn,
  origin,
  requestEmail,
  rightCode,
  signIn,
  storageKey,
  userName,
} from "./mock.js";

let mock: MockInstance;

test.beforeEach(async ({ context }) => {
  mock = await MockInstance.attach(context);
});

const signedIn = (page: Page) => page.getByRole("heading", { name: "You're signed in" });

test.describe("the email code flow", () => {
  test("signs in by keyboard alone", async ({ page }) => {
    await open(page, { autofocus: "", show: "sign-in" });
    const email = page.getByLabel("Email address");
    await expect(email).toBeFocused();
    await expect(email).toHaveAttribute("autocomplete", "email");
    await page.keyboard.type("Ada@Example.com");
    await page.keyboard.press("Enter");

    const code = page.getByLabel("Sign-in code");
    await expect(code).toBeFocused();
    await expect(code).toHaveAttribute("autocomplete", "one-time-code");
    await expect(code).toHaveAttribute("inputmode", "numeric");
    await expect(page.locator("emailauthn-sign-in")).toContainText(
      "If ada@example.com can sign in, a code is on its way.",
    );
    await expect(page.locator("emailauthn-sign-in")).toContainText("It expires at");
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeDisabled();
    await page.keyboard.type(rightCode);

    await expect(signedIn(page)).toBeFocused();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Signed in as ada@example.com.");
    expect(mock.methods).toEqual(["GetProjectConfig", "CreateFlow", "AdvanceFlow"]);
    expect(new Set(mock.authorizations)).toEqual(new Set(["Bearer ea_pk_playground"]));
    expect(mock.requests("CreateFlow")).toEqual([
      {
        intent: "FLOW_INTENT_SIGN_IN",
        email: "Ada@Example.com",
        sendEmail: { locale: "en" },
        locale: "en",
        offerEnrollment: true,
      },
    ]);
    expect(mock.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { emailCode: rightCode } },
    ]);
    expect(await events(page)).toContain(
      `emailauthn-sign-in {"user":{"name":"${userName}","id":"0190a1be-0000-7000-8000-000000000001"`,
    );
  });

  test("keeps the refresh token in localStorage and the access token out of it", async ({ page }) => {
    await open(page);
    await signIn(page);
    expect(await page.evaluate(() => ({ ...localStorage }))).toEqual({ [storageKey]: mock.fake.refreshToken });
  });

  test("takes a pasted code and drops what is not a digit", async ({ page }) => {
    await open(page);
    await requestEmail(page);
    await page.getByLabel("Sign-in code").fill(" 123-456 ");
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("AdvanceFlow")).toMatchObject([{ input: { emailCode: rightCode } }]);
  });

  test("announces a wrong code, clears it, and takes another", async ({ page }) => {
    await open(page);
    await requestEmail(page);
    const code = page.getByLabel("Sign-in code");
    await code.fill("000000");
    await expect(page.getByRole("alert")).toHaveText("That code is not right. Check the email and try again.");
    await expect(code).toHaveValue("");
    await expect(code).toBeFocused();
    await expect(code).toHaveAttribute("aria-invalid", "true");
    await code.pressSequentially(rightCode);
    await expect(signedIn(page)).toBeVisible();
  });

  test("starts again at the address when wrong codes end the flow", async ({ page }) => {
    await open(page);
    await requestEmail(page);
    mock.fake.last.flow.remainingAttempts = 1;
    await page.getByLabel("Sign-in code").fill("000000");
    await expect(page.getByRole("alert")).toHaveText("That sign-in attempt ended. Start again.");
    await expect(page.getByLabel("Email address")).toHaveValue("ada@example.com");
    await expect(page.getByLabel("Email address")).toBeFocused();
    await page.getByLabel("Email address").press("Enter");
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(signedIn(page)).toBeVisible();
  });

  test("refuses what is not an address before any request", async ({ page }) => {
    await open(page);
    await requestEmail(page, "ada at example");
    await expect(page.getByRole("alert")).toHaveText("That is not an email address.");
    await expect(page.getByLabel("Email address")).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByLabel("Email address")).toBeFocused();
    expect(mock.methods).toEqual(["GetProjectConfig"]);
  });

  test("shows the code step busy while the code is checked", async ({ page }) => {
    await open(page);
    await requestEmail(page);
    mock.hold = "AdvanceFlow";
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toHaveAttribute("aria-disabled", "true");
    await expect(page.getByLabel("Sign-in code")).toHaveAttribute("readonly");
    mock.release();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("AdvanceFlow")).toHaveLength(1);
  });

  test("returns to the address and back to the code without another email", async ({ page }) => {
    await open(page);
    await requestEmail(page);
    await page.getByRole("button", { name: "Use another address" }).click();
    await expect(page.getByLabel("Email address")).toHaveValue("ada@example.com");
    await expect(page.getByLabel("Email address")).toBeFocused();
    await page.getByRole("button", { name: "Back to the code for ada@example.com" }).click();
    await expect(page.getByLabel("Sign-in code")).toBeFocused();
    expect(mock.requests("CreateFlow")).toHaveLength(1);
  });

  test("waits until the instance allows a new code", async ({ page }) => {
    await page.clock.install();
    await open(page);
    await requestEmail(page);
    const resend = page.getByRole("button", { name: /Send a new code/ });
    await expect(resend).toHaveText(/Send a new code \(0:(30|29)\)/);
    await expect(resend).toHaveAttribute("aria-disabled", "true");
    await resend.click({ force: true });
    await page.clock.runFor(28_000);
    await expect(resend).toHaveText(/Send a new code \(0:0[12]\)/);
    expect(mock.requests("AdvanceFlow")).toEqual([]);

    await page.clock.runFor(2_000);
    await expect(resend).toHaveText("Send a new code");
    await expect(resend).not.toHaveAttribute("aria-disabled");
    mock.fake.last.flow.emailChallenge!.resendTime = new Date(0).toISOString();
    await resend.click();
    await expect(page.getByRole("status").filter({ hasText: "Sent." })).toHaveText(
      "Sent. Use the newest code: the earlier one no longer works.",
    );
    await expect(page.getByLabel("Sign-in code")).toBeFocused();
    expect(mock.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { sendEmail: { locale: "en" } } },
    ]);

    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(signedIn(page)).toBeVisible();
  });

  test("says when the project asks for a step this version does not render", async ({ page }) => {
    mock.fake.futureStep = "required";
    await open(page);
    await requestEmail(page);
    await page.getByLabel("Sign-in code").fill(rightCode);
    await expect(page.getByRole("heading", { name: "Sign-in cannot continue here" })).toBeVisible();
    await page.getByRole("button", { name: "Start again" }).click();
    await expect(page.getByLabel("Email address")).toBeFocused();
  });

  test("declines a step this version does not render when it may be skipped", async ({ page }) => {
    mock.fake.futureStep = "skippable";
    await open(page);
    await signIn(page);
    expect(mock.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { skip: {} } });
  });
});

test.describe("failures", () => {
  const onEmail: Record<string, { failure: Failure; says: string }> = {
    "a rate limit": {
      failure: { reason: "RATE_LIMITED", code: "resource_exhausted", status: 429 },
      says: "Too many attempts for now. Wait a few minutes, then try again.",
    },
    "an email that could not be sent": {
      failure: { reason: "EMAIL_SEND_FAILED", code: "unavailable", status: 503 },
      says: "The email could not be sent. Try again in a few minutes.",
    },
    "a blocked domain": {
      failure: { reason: "EMAIL_NOT_ALLOWED" },
      says: "That address cannot be used here. Try another one.",
    },
    "a failed CAPTCHA": { failure: { reason: "CAPTCHA_FAILED" }, says: "The security check did not pass. Try again." },
    "a reason the page does not explain": {
      failure: { reason: "EMAIL_SUPPRESSED" },
      says: "Sign-in is not available right now. Try again later.",
    },
    "no connection": { failure: "offline", says: "Could not reach the server. Check your connection and try again." },
  };
  for (const [name, { failure, says }] of Object.entries(onEmail)) {
    test(`the email step explains ${name}`, async ({ page }) => {
      mock.fail("CreateFlow", failure);
      await open(page);
      await requestEmail(page);
      await expect(page.getByRole("alert")).toHaveText(says);
      await expect(page.getByLabel("Email address")).toHaveValue("ada@example.com");
      expect(await events(page)).toContain("emailauthn-error");

      await page.getByLabel("Email address").press("Enter");
      await expect(page.getByLabel("Sign-in code")).toBeVisible();
      await expect(page.getByRole("alert")).toHaveText("");
    });
  }

  const onCode: Record<string, { reason: string; says: string }> = {
    "too many wrong codes": { reason: "CHALLENGE_FAILED", says: "Too many wrong codes. Ask for a new one." },
    "an expired code": { reason: "CHALLENGE_EXPIRED", says: "That code expired. Ask for a new one." },
    "a used code": { reason: "CHALLENGE_ALREADY_VERIFIED", says: "That code was already used. Ask for a new one." },
  };
  for (const [name, { reason, says }] of Object.entries(onCode)) {
    test(`the code step explains ${name}`, async ({ page }) => {
      await open(page);
      await requestEmail(page);
      mock.fail("AdvanceFlow", { reason });
      await page.getByLabel("Sign-in code").fill(rightCode);
      await expect(page.getByRole("alert")).toHaveText(says);
    });
  }

  test("retries a rate limit that names a short wait, unseen", async ({ page }) => {
    mock.fail("CreateFlow", { reason: "RATE_LIMITED", code: "resource_exhausted", status: 429, retrySeconds: 0 });
    await open(page);
    await requestEmail(page);
    await expect(page.getByLabel("Sign-in code")).toBeVisible();
    expect(mock.requests("CreateFlow")).toHaveLength(2);
  });

  test("assumes email codes when the project's config cannot be fetched", async ({ page }) => {
    mock.fail("GetProjectConfig", { reason: "", code: "unavailable", status: 503 });
    await open(page);
    await signIn(page);
  });
});

test.describe("the magic link flow", () => {
  async function requestLink(page: Page): Promise<string> {
    await open(page, { preset: "link", "redirect-uri": "http://localhost:5196/" });
    await page.getByLabel("Email address").fill("ada@example.com");
    await page.getByRole("button", { name: "Email me a link" }).click();
    await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
    return mock.fake.last.linkToken;
  }

  test("asks for a link and says to check the email", async ({ page }) => {
    await open(page, { preset: "link", "redirect-uri": "http://localhost:5196/" });
    await expect(page.locator("emailauthn-sign-in")).toContainText("No password. We email you a sign-in link.");
    await page.getByLabel("Email address").fill("ada@example.com");
    await page.getByRole("button", { name: "Email me a link" }).click();

    await expect(page.getByRole("heading", { name: "Check your email" })).toBeFocused();
    await expect(page.locator("emailauthn-sign-in")).toContainText(
      "If ada@example.com can sign in, a sign-in link is on its way. Open it to finish signing in.",
    );
    await expect(page.getByRole("button", { name: /Send a new link/ })).toHaveAttribute("aria-disabled", "true");
    expect(mock.requests("CreateFlow")).toMatchObject([
      { sendEmail: { preset: "EMAIL_PRESET_LINK_ONLY", redirectUri: "http://localhost:5196/" } },
    ]);
  });

  test("follows what the project's emails carry when the element names no preset", async ({ page }) => {
    mock.fake.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    await open(page);
    await expect(page.getByRole("button", { name: "Email me a link" })).toBeVisible();
    await requestEmail(page);
    await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();

    mock.fake.config.emailPreset = "EMAIL_PRESET_CODE_AND_LINK";
    await page.getByRole("button", { name: "Use another address" }).click();
    await requestEmail(page, "grace@example.com");
    await expect(page.locator("emailauthn-sign-in")).toContainText("Enter it here, or open the link in the email.");
    await expect.poll(() => mock.fake.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("lands the link in the browser that asked, spends its token, and leaves the rest of the URL", async ({
    page,
  }) => {
    const token = await requestLink(page);
    await page.goto(`/?token=${token}&next=%2Fbilling#top`);
    await expect(signedIn(page)).toBeVisible();
    expect(page.url()).toBe("http://localhost:5196/?next=%2Fbilling#top");
    expect(mock.requests("VerifyEmailLink")).toEqual([{ linkToken: token, flowToken: "ea_ft_f1" }]);
    expect(await events(page)).toContain("emailauthn-sign-in");
    expect(await page.evaluate(() => Object.keys(localStorage))).toEqual([storageKey]);
  });

  test("shows the link being checked", async ({ page }) => {
    const token = await requestLink(page);
    mock.hold = "VerifyEmailLink";
    await page.goto(`/?token=${token}`);
    await expect(page.getByRole("status").filter({ hasText: "Checking" })).toHaveText("Checking your link…");
    mock.release();
    await expect(signedIn(page)).toBeVisible();
  });

  test("signs in the tab that asked when the link opens in another tab", async ({ page, context }) => {
    const token = await requestLink(page);
    const landed = await context.newPage();
    await landed.goto(`/?token=${token}`);
    await expect(signedIn(landed)).toBeVisible();

    await expect(signedIn(page)).toBeVisible();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Signed in as ada@example.com.");
    expect(await events(page)).toContain("emailauthn-sign-in");
    expect(mock.requests("RefreshSession")).toEqual([]);
  });

  test("asks another browser to approve, and signs in the browser that asked", async ({ page, browser }) => {
    await page.clock.install();
    const token = await requestLink(page);
    const other = await browser.newContext();
    await mock.attach(other);
    const phone = await other.newPage();
    await phone.goto(`http://localhost:5196/?token=${token}`);

    await expect(phone.getByRole("heading", { name: "Approve this sign-in?" })).toBeVisible();
    await expect(phone.getByRole("listitem")).toHaveText(["Chrome · Windows", "203.0.113.7", /\d/]);
    await expect(phone.locator("emailauthn-sign-in")).toContainText(
      "Approve only if you asked to sign in on that device.",
    );
    expect(mock.requests("VerifyEmailLink")).toEqual([{ linkToken: token }]);
    await phone.getByRole("button", { name: "Approve" }).click();
    await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
    await expect(phone.locator("emailauthn-sign-in")).toContainText("Go back to the device where you started.");
    expect(await phone.evaluate(() => localStorage.length)).toBe(0);

    await page.clock.runFor(3_000);
    await expect(page.getByRole("heading", { name: "Continue as ada@example.com?" })).toBeFocused();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Continue only if this address is yours.");
    expect(mock.requests("AdvanceFlow")).toEqual([]);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", collect: { confirmed: true } },
    ]);
    await other.close();
  });

  test("ends the attempt in the browser that asked when another denies it", async ({ page, browser }) => {
    await page.clock.install();
    const token = await requestLink(page);
    const other = await browser.newContext();
    await mock.attach(other);
    const phone = await other.newPage();
    await phone.goto(`http://localhost:5196/?token=${token}`);
    await phone.getByRole("button", { name: "Deny" }).click();
    await expect(phone.getByRole("heading", { name: "Sign-in denied" })).toBeVisible();

    await page.clock.runFor(3_000);
    await expect(page.getByRole("alert")).toHaveText("That sign-in attempt ended. Start again.");
    await expect(page.getByLabel("Email address")).toHaveValue("ada@example.com");
    await other.close();
  });

  const dead: Record<string, { state?: string; title: string; text: string }> = {
    expired: { state: "FLOW_STATE_EXPIRED", title: "This link expired", text: "Sign-in links work for a few minutes." },
    used: { state: "FLOW_STATE_COMPLETED", title: "This link was already used", text: "A link works once." },
    mistyped: { title: "This link is not valid", text: "It may be incomplete or mistyped." },
  };
  for (const [name, { state, title, text }] of Object.entries(dead)) {
    test(`explains a link that is ${name} and starts again`, async ({ page }) => {
      let token = await requestLink(page);
      if (state) mock.fake.last.flow.state = state;
      else token = "mistyped";
      await page.goto(`/?token=${token}`);
      await expect(page.getByRole("heading", { name: title })).toBeVisible();
      await expect(page.getByRole("alert")).toContainText(text);
      await expect(page.getByRole("button", { name: "Try again" })).toHaveCount(0);
      await page.getByRole("button", { name: "Start again" }).click();
      await expect(page.getByLabel("Email address")).toBeFocused();
    });
  }

  test("tries a link again after a failure that may pass", async ({ page }) => {
    const token = await requestLink(page);
    mock.fail("VerifyEmailLink", { reason: "", code: "unavailable", status: 503 });
    await page.goto(`/?token=${token}`);
    await expect(page.getByRole("heading", { name: "This link could not be used" })).toBeVisible();
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(signedIn(page)).toBeVisible();
  });

  test("a browser already signed in answers for the device that asked", async ({ page, browser }) => {
    const token = await requestLink(page);
    const other = await browser.newContext();
    await mock.attach(other);
    const phone = await other.newPage();
    await openSignedIn(phone, mock, { show: "sign-in" });
    await expect(signedIn(phone)).toBeVisible();

    mock.fail("VerifyEmailLink", { reason: "", code: "unavailable", status: 503 });
    await phone.goto(`${origin}/?show=sign-in&token=${token}`);
    await phone.getByRole("button", { name: "Try again" }).click();
    await expect(phone.getByRole("heading", { name: "Approve this sign-in?" })).toBeVisible();
    await phone.getByRole("button", { name: "Approve" }).click();
    await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
    expect(mock.requests("VerifyEmailLink").at(-1)).toEqual({ linkToken: token, decision: "LINK_DECISION_APPROVE" });
    expect(mock.fake.last.flow.state).toBe("FLOW_STATE_COMPLETED");
    await other.close();
  });

  test("a link that can do nothing any more leaves a signed-in browser signed in", async ({ page }) => {
    await openSignedIn(page, mock, { show: "sign-in", token: "mistyped" });
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("VerifyEmailLink")).toHaveLength(1);
  });

  test("leaves the token alone when told not to land links", async ({ page }) => {
    await page.goto("/?token=good&no-link-landing");
    await expect(page.getByLabel("Email address")).toBeVisible();
    expect(page.url()).toContain("token=good");
    expect(mock.methods).toEqual(["GetProjectConfig"]);
  });
});

test.describe("CAPTCHA", () => {
  test.beforeEach(async ({ context }) => {
    await mockCaptcha(context);
    mock.fake.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
  });

  test("waits for the check, then sends its token with the flow", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("button", { name: "I am human" })).toBeVisible();
    await requestEmail(page);
    await expect(page.getByRole("status").filter({ hasText: "security check" })).toHaveText(
      "Complete the security check to continue.",
    );
    expect(mock.methods).toEqual(["GetProjectConfig"]);
    await page.getByRole("button", { name: "I am human" }).click();
    await expect(page.getByLabel("Sign-in code")).toBeVisible();
    expect(mock.requests("CreateFlow")).toMatchObject([{ captchaToken: "captcha-1" }]);
    expect(
      await page.evaluate(() => (globalThis as unknown as { captchaOptions: object }).captchaOptions),
    ).toMatchObject({
      sitekey: "site-key",
      theme: "light",
      language: "en",
    });
  });

  for (const own of [false, true]) {
    test(`a script that does not load says so, and another try loads it${own ? ", in the page's own element" : ""}`, async ({
      page,
      context,
    }) => {
      const scripts = "https://challenges.cloudflare.com/turnstile/**";
      let blocked = 0;
      const block = (route: Route) => {
        blocked++;
        return route.abort("blockedbyclient");
      };
      await context.route(scripts, block);
      await open(page, own ? { captcha: "own" } : {});
      await expect.poll(() => blocked).toBe(1);
      await requestEmail(page);
      await expect(page.getByRole("alert")).toHaveText("The security check did not pass. Try again.");
      await expect(page.getByRole("button", { name: "Email me a code" })).not.toHaveAttribute("aria-disabled");
      expect(blocked).toBe(2);
      expect(mock.methods).toEqual(["GetProjectConfig"]);

      await context.unroute(scripts, block);
      await page.getByRole("button", { name: "Email me a code" }).click();
      await page.getByRole("button", { name: "I am human" }).click();
      await expect(page.getByLabel("Sign-in code")).toBeVisible();
      expect(mock.requests("CreateFlow")).toMatchObject([{ captchaToken: "captcha-1" }]);
    });
  }

  test("renders into the page's own captcha element when it has one", async ({ page }) => {
    await open(page, { captcha: "own" });
    await expect(page.locator("#own").getByRole("button", { name: "I am human" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in > [slot=captcha]")).toHaveCount(1);
  });

  test("uses a token that is ready, and asks for none once the flow passed", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "I am human" }).click();
    await requestEmail(page);
    await expect(page.getByLabel("Sign-in code")).toBeVisible();
    expect(mock.requests("CreateFlow")).toMatchObject([{ captchaToken: "captcha-1" }]);
    expect(mock.fake.last.flow.captchaRequired).toBeUndefined();
  });
});

test.describe("the session and the flow", () => {
  test("opens signed in after a reload, through one refresh, with no sign-in event", async ({ page }) => {
    await open(page);
    await signIn(page);
    const first = mock.fake.refreshToken;
    await page.reload();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("RefreshSession")).toEqual([{ refreshToken: first }]);
    expect(await page.evaluate((key) => localStorage.getItem(key), storageKey)).toBe(mock.fake.refreshToken);
    expect(mock.fake.refreshToken).not.toBe(first);
    expect(await events(page)).not.toContain("emailauthn-sign-in");
  });

  test("goes where after-sign-in-url says", async ({ page }) => {
    await open(page, { "after-sign-in-url": "/?show=user-profile" });
    await requestEmail(page);
    await page.getByLabel("Sign-in code").fill(rightCode);
    await page.waitForURL("/?show=user-profile");
    await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
  });

  test("goes nowhere for a URL that is not http", async ({ page }) => {
    let dialogs = 0;
    page.on("dialog", (dialog) => {
      dialogs++;
      void dialog.dismiss();
    });
    await open(page, { "after-sign-in-url": "javascript:alert(1)" });
    await signIn(page);
    expect(await events(page)).toContain("emailauthn-sign-in");
    expect(dialogs).toBe(0);
    expect(page.url()).toContain("after-sign-in-url=javascript");
  });

  test("ends the session the instance revoked", async ({ page }) => {
    await open(page);
    await signIn(page);
    mock.fake.revoked = true;
    await page.reload();
    await expect(page.getByLabel("Email address")).toBeVisible();
    expect(await page.evaluate(() => localStorage.length)).toBe(0);
  });

  test("keeps the session through a reload the instance could not answer", async ({ page }) => {
    await open(page);
    await signIn(page);
    mock.fail("RefreshSession", "offline");
    await page.reload();
    await expect(signedIn(page)).toBeVisible();
    expect(mock.requests("RefreshSession")).toHaveLength(2);
  });

  test("refreshes before the access token expires", async ({ page }) => {
    await page.clock.install();
    await open(page);
    await signIn(page);
    await page.clock.runFor(200_000);
    expect(mock.requests("RefreshSession")).toHaveLength(0);
    await page.clock.runFor(50_000);
    await expect.poll(() => mock.requests("RefreshSession").length).toBe(1);
    await expect(signedIn(page)).toBeVisible();
  });

  test("a session kept in memory ends with the page", async ({ page }) => {
    await open(page, { storage: "memory" });
    await signIn(page);
    expect(await page.evaluate(() => localStorage.length)).toBe(0);
    await page.reload();
    await expect(page.getByLabel("Email address")).toBeVisible();
    expect(mock.requests("RefreshSession")).toEqual([]);
  });

  test("hands the tokens to the backend exchange and asks it for the session", async ({ page, context }) => {
    const exchanged: { path: string; body: unknown }[] = [];
    await context.route("**/session{,/*}", async (route) => {
      const path = new URL(route.request().url()).pathname;
      exchanged.push({ path, body: route.request().postDataJSON() });
      if (path === "/session/refresh" && exchanged.length === 1) return route.fulfill({ status: 401 });
      if (path === "/session/sign-out") return route.fulfill({ status: 204 });
      return route.fulfill({
        json: {
          user: { name: "projects/acme/users/u1", id: "u1", email: "ada@example.com", emailVerified: true, claims: {} },
        },
      });
    });
    await open(page, { storage: "exchange" });
    await signIn(page);
    expect(exchanged.map((call) => call.path)).toEqual(["/session/refresh", "/session"]);
    expect(exchanged[1]?.body).toMatchObject({ refreshToken: mock.fake.refreshToken });
    expect(await page.evaluate(() => localStorage.length)).toBe(0);

    await page.reload();
    await expect(signedIn(page)).toBeVisible();
    expect(exchanged.map((call) => call.path)).toEqual(["/session/refresh", "/session", "/session/refresh"]);
    expect(mock.requests("RefreshSession")).toEqual([]);
  });
});

test.describe("the element's seams", () => {
  test("runs the flow on a backend of the page's own, with no call to the instance", async ({ page }) => {
    await open(page, { backend: "custom", show: "sign-in" });
    await expect(page.getByRole("heading", { name: "Sign in to Hosted" })).toBeVisible();
    await requestEmail(page, "grace@example.com");
    await page.getByLabel("Sign-in code").fill("246810");
    await expect(signedIn(page)).toBeVisible();
    await expect(page.locator("emailauthn-sign-in")).toContainText("Signed in as grace@example.com.");
    expect(await events(page)).toContain('emailauthn-sign-in {"user":{"name":"users/page"');
    expect(mock.methods).toEqual([]);
  });

  test("opens on the flow its backend already has under way", async ({ page }) => {
    await open(page, { backend: "resumed", show: "sign-in" });
    await expect(page.locator("emailauthn-sign-in")).toContainText("If grace@example.com can sign in");
    await page.getByLabel("Sign-in code").fill("246810");
    await expect(signedIn(page)).toBeVisible();
    expect(mock.methods).toEqual([]);
  });

  test("takes its client from its own attributes", async ({ page }) => {
    await open(page, { client: "attributes" });
    await signIn(page);
    await expect(page.getByRole("button", { name: "Account menu: ada@example.com" })).toBeVisible();
    expect(mock.authorizations[0]).toBe("Bearer ea_pk_playground");
  });

  test("wears the project's branding and links", async ({ page }) => {
    Object.assign(mock.fake.config, {
      productName: "Acme",
      brandColor: "#4f46e5",
      brandTextColor: "#ffffff",
      links: {
        termsUri: "https://example.com/terms",
        privacyUri: "https://example.com/privacy",
        supportUri: "javascript:alert(1)",
      },
    });
    await open(page);
    await expect(page.getByRole("heading", { name: "Sign in to Acme", level: 2 })).toBeVisible();
    await expect(page.getByRole("button", { name: "Email me a code" })).toHaveCSS(
      "background-color",
      "rgb(79, 70, 229)",
    );
    await expect(page.getByRole("link", { name: "Terms" })).toHaveAttribute("href", "https://example.com/terms");
    await expect(page.getByRole("link", { name: "Privacy" })).toHaveAttribute("rel", "noopener noreferrer");
    await expect(page.getByRole("link", { name: "Help" })).toHaveCount(0);
    await expect(page.locator("emailauthn-sign-in")).not.toContainText(/emailauthn/i);

    await page.locator("emailauthn-sign-in").evaluate((element) => element.setAttribute("locale", "de"));
    await expect(page.getByRole("heading", { name: "Bei Acme anmelden" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Nutzungsbedingungen" })).toHaveAttribute(
      "href",
      "https://example.com/terms",
    );
    await page.locator("emailauthn-sign-in").evaluate((element) => {
      (element as HTMLElement & { strings: object }).strings = { privacy: "Privacy notice", title: "Welcome back" };
      element.setAttribute("product-name", "");
    });
    await expect(page.getByRole("link", { name: "Privacy notice" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Welcome back" })).toBeVisible();
  });

  test("lets attributes and the footer slot replace the project's own", async ({ page }) => {
    Object.assign(mock.fake.config, { productName: "Acme", links: { termsUri: "https://example.com/terms" } });
    await open(page, { "product-name": "Globex", logo: logoImage, footer: "1" });
    await expect(page.getByRole("heading", { name: "Sign in to Globex" })).toBeVisible();
    await expect(page.getByRole("img", { name: "Globex" })).toBeVisible();
    await expect(page.getByRole("link", { name: "terms" })).toHaveAttribute("href", /#terms$/);
    await expect(page.getByRole("link", { name: "Terms", exact: true })).toHaveCount(0);
  });

  const brandImage = (page: Page) => page.getByRole("img", { name: "Acme" });
  const widen = (page: Page, width: string) =>
    page.locator("emailauthn-sign-in").evaluate((element, value) => (element.style.width = value), width);

  test("shows the project's icon in place of its logo at 24em wide and under", async ({ page }) => {
    Object.assign(mock.fake.config, {
      productName: "Acme",
      logoUri: logoImage,
      logoDarkUri: `${logoImage}#dark`,
      iconUri: iconImage,
    });
    await open(page, { show: "sign-in" });
    await widen(page, "24.5em");
    await expect(brandImage(page)).toHaveAttribute("part", "logo");
    await widen(page, "24em");
    await expect(brandImage(page)).toHaveAttribute("part", "brand-icon");
    await expect(brandImage(page)).toHaveAttribute("src", iconImage);
    await expect(brandImage(page)).toHaveAttribute("referrerpolicy", "no-referrer");
    await expect(brandImage(page)).toHaveCSS("width", "48px");
    await expect(brandImage(page)).toHaveCSS("height", "48px");

    await page.locator("emailauthn-sign-in").evaluate((element) => {
      element.append(Object.assign(document.createElement("strong"), { slot: "logo", textContent: "Acme Inc." }));
    });
    await expect(page.getByText("Acme Inc.")).toBeVisible();
    await expect(page.locator("emailauthn-sign-in img:visible")).toHaveCount(0);
  });

  const alone = { icon: "brand-icon", logo: "logo" };
  for (const [attribute, part] of Object.entries(alone)) {
    test(`shows the ${attribute} at every width when it is the one image`, async ({ page }) => {
      const image = attribute === "icon" ? iconImage : logoImage;
      await open(page, { show: "sign-in", "product-name": "Acme", [attribute]: image });
      for (const width of ["30em", "18em"]) {
        await widen(page, width);
        await expect(brandImage(page)).toHaveAttribute("part", part);
        await expect(brandImage(page)).toHaveAttribute("src", image);
      }
    });

    test(`shows the ${attribute} at every width when the other image does not load`, async ({ page }) => {
      const broken = "data:image/png;base64,AAAA";
      const images = { icon: iconImage, logo: logoImage, [attribute === "icon" ? "logo" : "icon"]: broken };
      await open(page, { show: "sign-in", "product-name": "Acme", ...images });
      await expect(page.locator("emailauthn-sign-in img")).toHaveCount(1);
      for (const width of ["30em", "18em"]) {
        await widen(page, width);
        await expect(brandImage(page)).toHaveAttribute("part", part);
      }
    });
  }

  test("lets the icon attribute replace the project's icon, and an empty one remove it", async ({ page }) => {
    Object.assign(mock.fake.config, { productName: "Acme", logoUri: logoImage, iconUri: iconImage });
    await open(page, { show: "sign-in", icon: `${iconImage}#own` });
    await widen(page, "18em");
    await expect(brandImage(page)).toHaveAttribute("src", `${iconImage}#own`);
    await page.locator("emailauthn-sign-in").evaluate((element) => element.setAttribute("icon", ""));
    await expect(brandImage(page)).toHaveAttribute("part", "logo");
  });

  test("shows no brand header when its one image does not load", async ({ page }) => {
    await open(page, { show: "sign-in", "product-name": "Acme", icon: "data:image/png;base64,AAAA" });
    await expect(page.getByRole("heading", { name: "Sign in to Acme" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in img")).toHaveCount(0);
    await expect(page.locator("emailauthn-sign-in [part=brand]")).toBeHidden();
  });

  test("is the page's main heading as a page, and a section's in a card", async ({ page }) => {
    await open(page, { layout: "page", show: "sign-in" });
    await expect(page.getByRole("heading", { name: "Sign in", level: 1 })).toBeVisible();
    await open(page, { show: "sign-in" });
    await expect(page.getByRole("heading", { name: "Sign in", level: 2 })).toBeVisible();
  });

  test("speaks the locale it is given and asks for emails in it", async ({ page }) => {
    await open(page, { locale: "de-AT" });
    await expect(page.getByRole("heading", { name: "Anmelden" })).toBeVisible();
    await expect(page.locator("emailauthn-sign-in [lang]")).toHaveAttribute("lang", "de");
    await page.getByRole("textbox").fill("ada@example.com");
    await page.getByRole("textbox").press("Enter");
    await expect(page.getByRole("textbox")).toHaveAttribute("autocomplete", "one-time-code");
    expect(mock.requests("CreateFlow")).toMatchObject([{ locale: "de", sendEmail: { locale: "de" } }]);
  });

  test("follows the page's language when it has no locale of its own", async ({ page }) => {
    await page.addInitScript(() =>
      document.addEventListener("readystatechange", () => (document.documentElement.lang = "ja"), { once: true }),
    );
    await open(page);
    await expect(page.getByRole("heading", { name: "ログイン" })).toBeVisible();
  });

  test("no attribute is also a property, so a framework that prefers properties still sets the attribute", async ({
    page,
  }) => {
    await open(page);
    const collisions = await page.evaluate(() => {
      const common = ["base-url", "publishable-key", "locale", "color-scheme"];
      const attributes: Record<string, string[]> = {
        "emailauthn-sign-in": [
          ...common,
          ...["layout", "preset", "redirect-uri", "product-name", "logo", "logo-dark", "icon"],
          ...["after-sign-in-url", "email", "no-link-landing"],
        ],
        "emailauthn-user-button": [...common, "show-email", "placement", "after-sign-out-url"],
        "emailauthn-user-profile": [...common, "layout", "sections", "redirect-uri", "no-link-landing"],
      };
      return Object.entries(attributes).flatMap(([tag, names]) => {
        const element = document.createElement(tag);
        return names.filter((name) => name in element).map((name) => `${tag}.${name}`);
      });
    });
    expect(collisions).toEqual([]);
  });

  test("themes through custom properties and parts", async ({ page }) => {
    await open(page);
    await page.addStyleTag({
      content: `emailauthn-sign-in { --ea-color-brand: rgb(79, 70, 229); --ea-radius: 0px; }
        emailauthn-sign-in::part(title) { letter-spacing: 2px; }`,
    });
    const submit = page.getByRole("button", { name: "Email me a code" });
    await expect(submit).toHaveCSS("background-color", "rgb(79, 70, 229)");
    await expect(submit).toHaveCSS("border-radius", "0px");
    await expect(page.getByRole("heading", { name: "Sign in" })).toHaveCSS("letter-spacing", "2px");
  });
});
