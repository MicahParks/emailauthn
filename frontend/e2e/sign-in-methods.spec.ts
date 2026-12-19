import { admin, productApi, update } from "./api";
import { uniqueEmail } from "./mail";
import { accessibilityFailures, flip, openDialog, openPage, toast, trackErrors } from "./pages";
import { createUser, expect, test } from "./scratch";
import { workspacePath } from "./world";

const SAVED = "Sign-in methods saved. They apply from the next sign-in.";
const FIX_FIRST = "Fix the fields marked above, then save";

type Policy = {
  signInPolicy: {
    passwordEnabled: boolean;
    passwordMinLength: number;
    passwordAtSignUp: string;
    mfa: string;
    emailEnabled: boolean;
  };
};

test.describe("in a project of its own", () => {
  test("passwords go on with a minimum length checked at its field, and the saved policy survives a reload", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    await openPage(page, scratch.path("/sign-in"));
    const summary = page.locator("dl").filter({ hasText: "To sign in, one of" });
    await expect(summary).toContainText("Email code");
    await expect(summary).not.toContainText("Password");
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);

    await flip(page, "Sign in with a password");
    await expect(summary).toContainText("Password");
    const length = page.getByRole("spinbutton", { name: "Minimum length" });
    await length.fill("7");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(
      page.getByRole("alert").filter({ hasText: "Enter a whole number from 8 to 64." }),
    ).toBeVisible();
    await expect(page.getByText(FIX_FIRST)).toBeVisible();

    await length.fill("12");
    await page.getByRole("radio", { name: /^Required: Every new user/ }).click();
    await expect(summary).toContainText(
      "Anyone can sign up by proving an address and setting a password.",
    );
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(toast(page, SAVED)).toBeVisible();
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);

    await page.reload();
    await expect(page.getByRole("switch", { name: "Sign in with a password" })).toBeChecked();
    await expect(page.getByRole("spinbutton", { name: "Minimum length" })).toHaveValue("12");
    const { signInPolicy } = await admin<Policy>(
      scratch.admin,
      "SignInPolicyService/GetSignInPolicy",
      { name: `${scratch.name}/signInPolicy` },
    );
    expect(signInPolicy).toMatchObject({
      passwordEnabled: true,
      passwordMinLength: 12,
      passwordAtSignUp: "PASSWORD_AT_SIGN_UP_REQUIRED",
    });
    expect(errors).toEqual([]);
  });

  test("a required second factor needs one that counts, and the last way to sign in stays on", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    await openPage(page, scratch.path("/sign-in"));
    const summary = page.locator("dl").filter({ hasText: "Then a second factor" });
    await expect(summary).toContainText("Never asked.");

    await page.getByRole("radio", { name: "Required", exact: true }).click();
    await expect(summary).toContainText("Asked of every user.");
    await page.getByRole("checkbox", { name: "Authenticator app" }).press("Space");
    await expect(
      page.getByRole("alert").filter({ hasText: "Passkeys count only while passkeys are on." }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText(FIX_FIRST)).toBeVisible();

    await page.getByRole("checkbox", { name: "Authenticator app" }).press("Space");
    await flip(page, "Sign in by email");
    await expect(
      summary.getByRole("alert").filter({ hasText: "This would leave no way to sign in." }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText(FIX_FIRST)).toBeVisible();

    await flip(page, "Sign in by email");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(toast(page, SAVED)).toBeVisible();
    const { signInPolicy } = await admin<Policy>(
      scratch.admin,
      "SignInPolicyService/GetSignInPolicy",
      { name: `${scratch.name}/signInPolicy` },
    );
    expect(signInPolicy).toMatchObject({ mfa: "MFA_MODE_REQUIRED", emailEnabled: true });
    expect(errors).toEqual([]);
  });

  test("a relying party ID no page of the project is on is refused at its field", async ({
    page,
    scratch,
  }) => {
    await openPage(page, scratch.path("/sign-in"));
    await flip(page, "Sign in with a passkey");
    const origins = page.getByRole("list", { name: "Passkey origins" });
    await expect(origins).toContainText("Same site");

    const rpId = page.getByRole("textbox", { name: "Relying party ID" });
    await rpId.fill("https://localhost/login");
    await expect(page.getByRole("alert").filter({ hasText: "Enter a host name" })).toBeVisible();
    await rpId.fill("example.org");
    await expect(
      page.getByRole("alert").filter({ hasText: "No page of this project is on this domain." }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText(FIX_FIRST)).toBeVisible();

    await flip(page, "Sign in with a passkey");
    await expect(page.getByText(FIX_FIRST)).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
    await flip(page, "Sign in with a passkey");
    await expect(rpId).toHaveValue("localhost");

    await page.getByRole("button", { name: "Discard" }).click();
    await expect(page.getByRole("switch", { name: "Sign in with a passkey" })).not.toBeChecked();
  });

  test("an origin past the related origins file's fifth site is marked", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    const sites = ["a", "b", "c", "d", "e", "f"].map((label) => `https://${label}.test`);
    await update(scratch, "project", { allowedOrigins: ["https://app.example.com", ...sites] });
    await update(scratch, "signInPolicy", { passkeyEnabled: true, passkeyRpId: "example.com" });
    await openPage(page, scratch.path("/sign-in"));
    const origins = page.getByRole("list", { name: "Passkey origins" });
    await expect(origins.getByRole("listitem").filter({ hasText: "https://f.test" })).toContainText(
      "Past the fifth site",
    );
    await expect(origins.getByRole("listitem").filter({ hasText: "https://e.test" })).toContainText(
      "Needs the file below",
    );
    await expect(page.getByText("a passkey fails on the origin marked above")).toBeVisible();
    expect(await accessibilityFailures(page)).toEqual([]);
    expect(errors).toEqual([]);
  });

  test("one email per user is on, and stays off while a user has several, who can be listed", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    const one = page.getByRole("switch", { name: "One email per user" });
    await openPage(page, scratch.path("/sign-in"));
    await expect(one).toBeChecked();
    await flip(page, "One email per user");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(toast(page, SAVED)).toBeVisible();

    const user = await createUser(scratch, "several");
    await createUser(scratch, "single");
    const api = await productApi(scratch);
    const second = uniqueEmail("second");
    await api.call("UserEmailService/CreateUserEmail", { parent: user.name, address: second });
    await api.dispose();

    await flip(page, "One email per user");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText("1 user has more than one address")).toBeVisible();
    expect(await accessibilityFailures(page)).toEqual([]);
    await page.getByRole("link", { name: "See who" }).click();
    const rows = page.getByRole("table", { name: "Users" }).locator("tbody tr");
    await expect(rows).toHaveCount(1);
    await expect(rows).toContainText(user.email);
    await expect(page.getByRole("switch", { name: "More than one address" })).toBeChecked();

    await rows.getByRole("link", { name: user.email }).click();
    await page.getByRole("button", { name: `Remove ${second}` }).click();
    await openDialog(page).getByRole("button", { name: "Remove address" }).click();
    await expect(toast(page, "Email address removed.")).toBeVisible();
    await openPage(page, scratch.path("/sign-in"));
    await flip(page, "One email per user");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(toast(page, SAVED)).toBeVisible();
    await expect(one).toBeChecked();
    expect(errors).toEqual([]);
  });

  test("a reset puts every sign-in method back to its default, after a confirmation", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    await update(scratch, "signInPolicy", {
      passwordEnabled: true,
      passwordMinLength: 20,
      signUpsEnabled: false,
    });
    await openPage(page, scratch.path("/sign-in"));
    const password = page.getByRole("switch", { name: "Sign in with a password" });
    await expect(password).toBeChecked();
    await flip(page, "Sign in with a passkey");

    const reset = page.getByRole("button", { name: "Reset to defaults" }).first();
    const dialog = openDialog(page);
    await reset.click();
    await expect(dialog).toContainText("Your unsaved changes are discarded.");
    expect(await accessibilityFailures(page)).toEqual([]);
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(password).toBeChecked();
    await expect(page.getByRole("switch", { name: "Sign in with a passkey" })).toBeChecked();

    await reset.click();
    await dialog.getByRole("button", { name: "Reset to defaults" }).click();
    await expect(toast(page, "Sign-in methods reset to their defaults.")).toBeVisible();
    await expect(password).not.toBeChecked();
    await expect(page.getByRole("switch", { name: "Sign in with a passkey" })).not.toBeChecked();
    await expect(page.getByRole("switch", { name: "Allow sign-ups" })).toBeChecked();
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
    const { signInPolicy } = await admin<Policy>(
      scratch.admin,
      "SignInPolicyService/GetSignInPolicy",
      { name: `${scratch.name}/signInPolicy` },
    );
    expect(signInPolicy).toMatchObject({ passwordMinLength: 15, emailEnabled: true });
    expect(signInPolicy.passwordEnabled ?? false).toBe(false);
    expect(errors).toEqual([]);
  });
});

test.describe("as a viewer", () => {
  test.use({ actor: "viewer" });

  test("the sign-in methods are shown and nothing can be changed", async ({ page }) => {
    await openPage(page, workspacePath("/dashboard/projects/:project/sign-in"));
    await expect(page.getByRole("switch", { name: "Sign in by email" })).toBeDisabled();
    await expect(page.getByRole("radio", { name: "Optional" })).toBeDisabled();
    await expect(page.getByRole("spinbutton", { name: "Reauthentication window" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
  });
});
