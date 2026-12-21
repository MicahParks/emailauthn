import { acceptInvitations, admin, dashboardContext, signedInBrowserContext, signIn } from "./api";
import { sentCode, uniqueEmail } from "./mail";
import {
  accessibilityFailures,
  openDialog,
  openPage,
  patchAnswer,
  requestDashboardCode,
  staysOpenOnEscape,
  toast,
  trackErrors,
} from "./pages";
import { test as scratchTest } from "./scratch";
import { totpCode } from "./totp";
import { expect, test } from "./world";

test("an account sets up an authenticator app, whose key leaves the page with its dialog, and replaces its recovery codes at once, and another browser signs in with it to remove it", async ({
  browser,
  invite,
}) => {
  const email = uniqueEmail("twostep");
  await invite(email, "viewer");
  const context = await signedInBrowserContext(browser, email);
  const other = await signedInBrowserContext(browser, email);
  const page = await context.newPage();
  const errors = trackErrors(page);

  await openPage(page, "/dashboard/account");
  const factors = page.getByRole("list", { name: "Two-step verification" });
  await expect(factors).toContainText("Not set up");
  await page.getByRole("button", { name: "Set up an authenticator app" }).click();
  const setup = openDialog(page).filter({ hasText: "Scan this code with your authenticator app" });
  const code = setup.getByLabel("Code from the app");
  const qr = page.locator("wa-qr-code");
  const abandoned = (await setup.locator("code").innerText()).trim();
  await setup.getByRole("button", { name: "Cancel" }).click();
  await expect(qr).toHaveCount(0);
  expect(await page.content()).not.toContain(abandoned);
  await page.getByRole("button", { name: "Set up an authenticator app" }).click();
  await expect(code).toBeFocused();
  await expect(
    setup.getByRole("img", { name: "QR code for your authenticator app" }),
  ).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);
  const key = (await setup.locator("code").innerText()).trim();
  const right = totpCode(key);
  await code.fill(right === "000000" ? "000001" : "000000");
  await setup.getByRole("button", { name: "Turn on" }).click();
  await expect(setup.getByRole("alert")).toContainText("That code is not right.");
  await code.fill(totpCode(key));
  await code.press("Enter");

  await expect(code).toBeHidden();
  await expect(qr).toHaveCount(0);
  expect(await page.content()).not.toContain(key);
  const saved = openDialog(page).filter({ hasText: "they are not shown again" });
  const codes = saved.getByRole("list", { name: "Recovery codes" }).getByRole("listitem");
  await expect(codes).toHaveCount(10);
  await staysOpenOnEscape(page, saved);
  await expect(codes).toHaveCount(10);
  const first = await codes.first().innerText();
  expect(first).toMatch(/^[0-9a-z]{4}(-[0-9a-z]{4}){3}$/);
  expect(await accessibilityFailures(page)).toEqual([]);
  await saved.getByRole("button", { name: "I saved them" }).click();
  await expect(factors.getByRole("button", { name: "Get new recovery codes" })).toBeFocused();
  await expect(factors).toContainText("On");
  await expect(factors).toContainText("10 codes left");

  await factors.getByRole("button", { name: "Get new recovery codes" }).click();
  await openDialog(page)
    .filter({ hasText: "Ten new codes replace the ones you have now" })
    .getByRole("button", { name: "Get new codes" })
    .click();
  await expect(codes).toHaveCount(10);
  expect(await codes.first().innerText()).not.toBe(first);
  await saved.getByRole("button", { name: "I saved them" }).click();
  expect(errors).toEqual([]);
  await context.close();

  const otherPage = await other.newPage();
  const otherErrors = trackErrors(otherPage);
  await openPage(otherPage, "/dashboard/account");
  const otherFactors = otherPage.getByRole("list", { name: "Two-step verification" });
  await expect(otherFactors).toContainText("On");
  await otherFactors.getByRole("button", { name: "Remove the authenticator app" }).click();
  const remove = openDialog(otherPage).filter({
    hasText: "Your recovery codes are deleted with it.",
  });
  await remove.getByRole("button", { name: "Remove authenticator app" }).click();
  await expect(remove.getByRole("alert")).toContainText(
    "Sign in again first. An authenticator app is removed only within 10 minutes of signing in with your authenticator app's code or a recovery code",
  );
  await expect(remove.getByRole("button", { name: "Sign in again" })).toBeFocused();
  expect(await accessibilityFailures(otherPage)).toEqual([]);
  await remove.getByRole("button", { name: "Sign in again" }).click();
  await expect(otherPage).toHaveURL(/\/login\?next=%2Fdashboard%2Faccount$/);
  const offset = await requestDashboardCode(otherPage, email);
  await expect(otherPage.getByText("a code is in the server's log")).toBeVisible();
  await otherPage.keyboard.type(await sentCode(email, offset));
  const second = otherPage.getByLabel("Authenticator code");
  await expect(second).toBeVisible();
  await second.pressSequentially(totpCode(key, 1));
  await expect(otherPage.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();

  await otherFactors.getByRole("button", { name: "Remove the authenticator app" }).click();
  await remove.getByRole("button", { name: "Remove authenticator app" }).click();
  await expect(toast(otherPage, "Authenticator app removed.")).toBeVisible();
  await expect(otherFactors).toContainText("Not set up");
  await expect(otherFactors.getByRole("listitem")).toHaveCount(1);
  expect(otherErrors).toEqual([]);
  await other.close();
});

test("a session ended in another tab leads once to the sign-in form, which returns to the page", async ({
  browser,
  invite,
}) => {
  const email = uniqueEmail("ended");
  await invite(email, "viewer");
  const context = await signedInBrowserContext(browser, email);
  const page = await context.newPage();
  await page.clock.install();
  const errors = trackErrors(page);
  await openPage(page, "/dashboard/account");
  const visits: string[] = [];
  page.on("framenavigated", (frame) => visits.push(new URL(frame.url()).pathname));

  const other = await context.newPage();
  await openPage(other, "/dashboard/account");
  await other.getByRole("button", { name: "Sign out" }).click();
  await expect(other.getByLabel("Email address")).toBeVisible();

  await page.clock.fastForward("01:00");
  await page.evaluate(() =>
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true })),
  );
  await expect(page).toHaveURL(/\/login\?next=%2Fdashboard%2Faccount$/);
  const offset = await requestDashboardCode(page, email);
  await expect(page.getByText("a code is in the server's log")).toBeVisible();
  expect(visits).toEqual(["/login"]);

  await page.keyboard.type(await sentCode(email, offset));
  await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toHaveValue(email);
  expect(errors).toEqual([]);
  await context.close();
});

scratchTest(
  "a project's only owner is shown the projects that need another owner before the account can go",
  async ({ browser, scratch }) => {
    const email = uniqueEmail("onlyowner");
    await admin(scratch.admin, "MemberService/CreateInvitation", {
      parent: scratch.name,
      invitation: { email, role: "MEMBER_ROLE_OWNER" },
    });
    const account = await dashboardContext();
    await signIn(account, email);
    await acceptInvitations(account);
    const context = await browser.newContext({ storageState: await account.storageState() });
    const page = await context.newPage();
    await openPage(page, "/dashboard/account");
    await page.getByRole("button", { name: "Delete account" }).click();
    const dialog = openDialog(page);
    await dialog.getByLabel(`Type ${email} to confirm`).fill(email);
    await dialog.getByRole("button", { name: "Delete account" }).click();
    const alert = dialog.getByRole("alert");
    await expect(alert).toContainText("You are the only owner of this project.");
    expect(await accessibilityFailures(page)).toEqual([]);
    await alert.getByRole("link", { name: /^E2E / }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Team" })).toBeVisible();
    await context.close();
    await account.dispose();
  },
);

test.describe("as an instance admin", () => {
  test.use({ actor: "instance-admin" });

  test("the account page says why an instance admin's account cannot be deleted", async ({
    page,
  }) => {
    await openPage(page, "/dashboard/account");
    const section = page.locator("wa-card").filter({ hasText: "Deletes your account and removes" });
    await expect(section).toContainText(
      "An instance admin's account cannot be deleted: EMAILAUTHN_ADMINS names owner@example.com.",
    );
    await expect(section.getByRole("button", { name: "Delete account" })).toHaveCount(0);
    await expect(
      page.locator("wa-card").filter({ hasText: "EMAILAUTHN_ADMIN_MFA sets whether accounts" }),
    ).toBeVisible();
  });

  test("a deletion the server refuses says what to change first", async ({ page }) => {
    await patchAnswer(page, "AccountService/GetAccount", (body) => ({
      ...body,
      account: { ...body.account, instanceAdmin: false },
    }));
    await openPage(page, "/dashboard/account");
    await page.getByRole("button", { name: "Delete account" }).click();
    const dialog = openDialog(page);
    const typed = dialog.getByLabel("Type owner@example.com to confirm");
    await expect(typed).toBeFocused();
    await typed.fill("owner@example.com");
    await dialog.getByRole("button", { name: "Delete account" }).click();
    await expect(dialog.getByRole("alert")).toContainText(
      /This is the instance's only instance admin.*EMAILAUTHN_ADMINS|EMAILAUTHN_ADMINS names owner@example\.com/,
    );
    expect(await accessibilityFailures(page)).toEqual([]);
  });
});
