import { capturedEmail, customerPage, expect, SIGN_IN, signInElement, test } from "./shots";

const AROUND = { pad: 24 };

const THEME = `
  emailauthn-sign-in {
    --ea-color-brand: #0f766e;
    --ea-color-on-brand: #ffffff;
    --ea-color-surface: #ffffff;
    --ea-color-border: #99f6e4;
    --ea-radius: 1rem;
  }
  @media (prefers-color-scheme: dark) {
    emailauthn-sign-in {
      --ea-color-brand: #2dd4bf;
      --ea-color-on-brand: #042f2e;
      --ea-color-surface: #18181b;
      --ea-color-border: #134e4a;
    }
  }
`;

test("the address and code steps, and the user button's menu", async ({ page, scratch, shoot }) => {
  const sample = await customerPage(
    page,
    scratch,
    `<emailauthn-user-button show-email>
      <a slot="menu" href="/account">Account</a>
      <a slot="signed-out" href="/sign-in">Sign in</a>
    </emailauthn-user-button>
    ${SIGN_IN}`,
  );
  await expect(sample.getByLabel("Email address")).toBeVisible();
  await shoot(signInElement(sample), "integrate/components/sign-in-email", AROUND);

  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Email me a code" }).click();
  await expect(sample.getByLabel("Sign-in code")).toBeFocused();
  await shoot(signInElement(sample), "integrate/components/sign-in-code", AROUND);

  const { code } = await capturedEmail(scratch.admin, scratch.name, "ada@example.com");
  await sample.getByLabel("Sign-in code").fill(code);
  await expect(sample.getByRole("heading", { name: "You're signed in" })).toBeVisible();
  await signInElement(sample).evaluate((element) => element.remove());
  await sample.getByRole("button", { name: "Account menu: ada@example.com" }).click();
  await expect(sample.getByRole("menuitem", { name: "Sign out" })).toBeVisible();
  await shoot(
    [sample.locator("emailauthn-user-button"), sample.getByRole("menu")],
    "integrate/components/user-button",
    { ...AROUND, keepFocus: true },
  );
});

test("the password step, with a passkey beside it", async ({ page, scratch, shoot }) => {
  const sample = await customerPage(page, scratch, SIGN_IN, {
    policy: { passwordEnabled: true, passkeyEnabled: true },
  });
  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(sample.getByLabel("Password", { exact: true })).toBeFocused();
  await expect(sample.getByRole("button", { name: "Use a passkey" })).toBeVisible();
  await shoot(signInElement(sample), "integrate/components/sign-in-password", AROUND);
});

test("the passkey button, in a browser whose autofill offers no passkeys", async ({
  page,
  scratch,
  shoot,
}) => {
  await page.context().addInitScript(() => {
    PublicKeyCredential.isConditionalMediationAvailable = async () => false;
  });
  const sample = await customerPage(page, scratch, SIGN_IN, { policy: { passkeyEnabled: true } });
  await expect(sample.getByRole("button", { name: "Sign in with a passkey" })).toBeVisible();
  await shoot(signInElement(sample), "integrate/components/sign-in-passkey", AROUND);
});

test("the social providers' buttons", async ({ page, scratch, shoot }) => {
  const sample = await customerPage(page, scratch, SIGN_IN, { providers: 2 });
  await expect(sample.getByRole("button", { name: "Continue with GitHub" })).toBeVisible();
  await shoot(signInElement(sample), "integrate/components/sign-in-social", AROUND);
});

test("the profile", async ({ page, scratch, shoot }) => {
  const sample = await customerPage(
    page,
    scratch,
    `${SIGN_IN}<emailauthn-user-profile></emailauthn-user-profile>`,
    {
      policy: { passwordEnabled: true, passkeyEnabled: true, mfa: "MFA_MODE_OPTIONAL" },
      providers: 2,
      style: "emailauthn-user-profile { width: 100%; max-width: 25rem; }",
    },
  );
  await sample.setViewportSize({ width: 1280, height: 1800 });
  await sample.getByLabel("Email address").fill("ada@example.com");
  await sample.getByRole("button", { name: "Continue", exact: true }).click();
  await sample.getByRole("button", { name: "Email me a code instead" }).click();
  const { code } = await capturedEmail(scratch.admin, scratch.name, "ada@example.com");
  await sample.getByLabel("Sign-in code").fill(code);
  await sample.getByRole("button", { name: "Not now" }).click();
  await expect(sample.getByRole("heading", { name: "You're signed in" })).toBeVisible();
  await signInElement(sample).evaluate((element) => element.remove());
  await expect(sample.getByRole("region", { name: "Devices" })).toContainText("This device");
  await shoot(sample.locator("emailauthn-user-profile"), "integrate/components/profile", AROUND);
});

test("a themed sign-in form", async ({ page, scratch, shoot }) => {
  const sample = await customerPage(page, scratch, SIGN_IN, { providers: 1, style: THEME });
  await expect(sample.getByRole("button", { name: "Continue with Google" })).toBeVisible();
  await shoot(signInElement(sample), "integrate/theming/themed", AROUND);
});
