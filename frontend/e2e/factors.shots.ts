import type { Page } from "@playwright/test";

import { productApi } from "./api";
import { openPage } from "./pages";
import { createUser } from "./scratch";
import { xorshift } from "./scrub";
import {
  capturedEmail,
  customerPage,
  expect,
  section,
  SIGN_IN,
  signInElement,
  test,
  USER_BUTTON,
  type Scratch,
  type Shoot,
} from "./shots";
import { totpCode } from "./totp";

const AROUND = { pad: 24 };
const SETUP_KEY = "K4YTKMRSGRNDCZBTMU2TQ7XFV5WHAZERGEZDGNBV";
const CROCKFORD = "0123456789abcdefghjkmnpqrstvwxyz";

function signInPage(page: Page, scratch: Scratch, policy: Record<string, unknown>) {
  return customerPage(page, scratch, USER_BUTTON + SIGN_IN, { policy });
}

async function emailCode(scratch: Scratch, address: string, seen = new Set<string>()) {
  return (await capturedEmail(scratch.admin, scratch.name, address, seen)).code;
}

async function userWithPassword(scratch: Scratch, email: string, password: string) {
  const { name } = await createUser(scratch, { email });
  const api = await productApi(scratch, "Server");
  await api.call("PasswordService/SetUserPassword", { user: name, password });
  return { name, ...api };
}

async function toPassword(sample: Page, email: string) {
  await sample.getByLabel("Email address").fill(email);
  await sample.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(sample.getByLabel("Password", { exact: true })).toBeFocused();
}

async function enterPassword(sample: Page, password: string, label = "Password") {
  await sample.getByLabel(label, { exact: true }).fill(password);
  await sample.getByLabel(label, { exact: true }).press("Enter");
}

function standIns(): string[] {
  const random = xorshift(0x9e3779b9);
  const next = () => CROCKFORD[random() % CROCKFORD.length];
  return Array.from({ length: 10 }, () =>
    Array.from({ length: 4 }, () => Array.from({ length: 4 }, next).join("")).join("-"),
  );
}

async function shootSignIn(shoot: Shoot, sample: Page, name: string) {
  await shoot(signInElement(sample), name, AROUND);
}

test("a password, a lock after wrong ones, and a reset", async ({ page, scratch, shoot }) => {
  const password = "correct horse battery staple";
  const user = await userWithPassword(scratch, "ada@example.com", password);
  try {
    const sample = await signInPage(page, scratch, { passwordEnabled: true });
    await toPassword(sample, "ada@example.com");
    await shootSignIn(shoot, sample, "sign-in/passwords/password");

    for (let attempt = 1; attempt <= 6; attempt++) {
      await enterPassword(sample, `wrong horse battery staple ${attempt}`);
      await expect(sample.getByRole("alert")).toContainText("That password is not right.");
      await sample.getByLabel("Password", { exact: true }).fill("");
    }
    await enterPassword(sample, "wrong horse battery staple 7");
    await expect(sample.getByRole("alert")).toContainText("Too many wrong attempts.");
    await shootSignIn(shoot, sample, "sign-in/passwords/locked");

    await sample.getByRole("button", { name: "Forgot your password?" }).click();
    await expect(sample.getByRole("heading", { name: "Reset your password" })).toBeVisible();
    const code = await emailCode(scratch, "ada@example.com");
    await sample.getByLabel("Sign-in code").fill(code);
    await expect(sample.getByLabel("New password")).toBeFocused();
    await shootSignIn(shoot, sample, "sign-in/passwords/reset");
  } finally {
    await user.dispose();
  }
});

test("a password offered at sign-up, and one the rules refuse", async ({
  page,
  scratch,
  shoot,
}) => {
  const sample = await signInPage(page, scratch, {
    passwordEnabled: true,
    passwordAtSignUp: "PASSWORD_AT_SIGN_UP_OPTIONAL",
  });
  await toPassword(sample, "grace@example.com");
  await sample.getByRole("button", { name: "Email me a code instead" }).click();
  const code = await emailCode(scratch, "grace@example.com");
  await sample.getByLabel("Sign-in code").fill(code);
  await expect(sample.getByRole("heading", { name: "Create a password" })).toBeVisible();
  await expect(sample.getByLabel("New password")).toBeFocused();
  await shootSignIn(shoot, sample, "sign-in/passwords/sign-up");
  await enterPassword(sample, "grace1815", "New password");
  await expect(sample.getByRole("alert")).toContainText("That password is too short.");
  await shootSignIn(shoot, sample, "sign-in/passwords/refused");
});

test("a password change the project requires", async ({ page, scratch, shoot }) => {
  const password = "correct horse battery staple";
  const user = await userWithPassword(scratch, "alan@example.com", password);
  try {
    await user.call("PasswordService/RequireUserPasswordChange", { user: user.name });
    const sample = await signInPage(page, scratch, { passwordEnabled: true });
    await toPassword(sample, "alan@example.com");
    await enterPassword(sample, password);
    await expect(sample.getByText("You need a new password before you continue.")).toBeVisible();
    await expect(sample.getByLabel("New password")).toBeFocused();
    await shootSignIn(shoot, sample, "sign-in/passwords/required");
  } finally {
    await user.dispose();
  }
});

test.describe("at the default limits", () => {
  test.use({ limits: "default" });

  test("the failed sign-in limit on the Abuse rules page", async ({ page, scratch, shoot }) => {
    await openPage(page, scratch.path("/abuse"));
    const spinbutton = page.getByRole("spinbutton", { name: /^Failed sign-ins per IP address/ });
    await expect(spinbutton).toHaveValue("100");
    const field = section(page, "Rate limits")
      .locator("wa-number-input")
      .filter({ has: spinbutton });
    await shoot(field, "sign-in/passwords/abuse-rules", { pad: 16 });
  });
});

test("the offer to add a passkey after a sign-in", async ({ page, scratch, shoot }) => {
  const sample = await signInPage(page, scratch, { passkeyEnabled: true });
  const cdp = await sample.context().newCDPSession(sample);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
  await sample.reload();
  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Email me a code" }).click();
  const code = await emailCode(scratch, "ada@example.com");
  await sample.getByLabel("Sign-in code").fill(code);
  await expect(sample.getByRole("heading", { name: "Sign in faster next time" })).toBeVisible();
  await shootSignIn(shoot, sample, "sign-in/passkeys/enrollment-offer");
});

test("an authenticator app set up during sign-in, its recovery codes, and the second-factor step", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  let secret = "";
  let codes: string[] = [];
  rewrite("FlowService/AdvanceFlow", (body) => {
    const enrollment = body.totpEnrollment;
    if (enrollment?.secret) {
      secret = enrollment.secret;
      const shown = SETUP_KEY.slice(0, secret.length);
      enrollment.otpauthUri = enrollment.otpauthUri.replace(secret, shown);
      enrollment.secret = shown;
    }
    if (body.recoveryCodes?.length) codes = body.recoveryCodes;
    return body;
  });
  const sample = await signInPage(page, scratch, { mfa: "MFA_MODE_REQUIRED" });
  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Email me a code" }).click();
  const seen = new Set<string>();
  await sample.getByLabel("Sign-in code").fill(await emailCode(scratch, "ada@example.com", seen));
  await expect(
    sample.getByRole("img", { name: "QR code for your authenticator app" }),
  ).toBeVisible();
  expect(secret).not.toBe("");
  await shootSignIn(shoot, sample, "sign-in/mfa/totp-setup");

  await sample.getByLabel("Code from the app").fill(totpCode(secret));
  await expect(sample.getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
  expect(codes).toHaveLength(10);
  const pinned = standIns();
  await shoot(signInElement(sample), "sign-in/mfa/recovery-codes", {
    ...AROUND,
    replace: codes.map((real, index): [string, string] => [real, pinned[index]]),
  });

  await sample.getByRole("button", { name: "I saved them" }).click();
  await expect(sample.getByRole("heading", { name: "You're signed in" })).toBeVisible();
  await sample.getByRole("button", { name: /Account menu/ }).click();
  await sample.getByRole("menuitem", { name: "Sign out" }).click();
  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Email me a code" }).click();
  await sample.getByLabel("Sign-in code").fill(await emailCode(scratch, "ada@example.com", seen));
  await expect(sample.getByLabel("Authenticator code")).toBeFocused();
  await shootSignIn(shoot, sample, "sign-in/mfa/second-factor");
});
