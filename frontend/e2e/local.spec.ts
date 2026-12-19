import { dashboardContext, deleteProjectsNamed, INSTANCE_ADMIN } from "./api";
import { sentCode, uniqueEmail } from "./mail";
import {
  accessibilityFailures,
  DASHBOARD_PAGES,
  openPage,
  requestDashboardCode,
  sidewaysScroll,
  trackErrors,
} from "./pages";
import { expect, test, workspacePath } from "./world";

const BANNER = "Local mode: emails are logged, not sent";
const NOT_EMAILED = "the sign-in code is not emailed";
const EXAMPLE = "Example";

test.describe("as an owner", () => {
  test.use({ actor: "owner" });

  for (const path of DASHBOARD_PAGES) {
    test(`${path} carries the local mode banner`, async ({ page }) => {
      await openPage(page, workspacePath(path));
      await expect(page.getByRole("note").filter({ hasText: BANNER })).toBeVisible();
    });
  }

  test("inside a project the banner links its email log", async ({ page }) => {
    await openPage(page, workspacePath("/dashboard/projects/:project/keys"));
    await page.getByRole("note").getByRole("link", { name: "Email log" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Email log" })).toBeVisible();
    await expect(page.getByText("this project's emails are logged, not sent")).toBeVisible();
  });
});

test("the sign-in page is filled for local mode, and the system email log keeps the code", async ({
  page,
  browser,
  invite,
  signedIn,
}) => {
  const email = uniqueEmail("local");
  await invite(email, "viewer");

  await page.goto("/login");
  const address = page.getByLabel("Email address");
  await expect(address).toHaveValue(INSTANCE_ADMIN);
  await expect(page.getByText(NOT_EMAILED)).toBeVisible();
  await expect(page.getByText("It is written to the terminal")).toBeVisible();
  const offset = await requestDashboardCode(page, email);
  const code = await sentCode(email, offset);
  await expect(page.getByText("a code is in the server's log")).toBeVisible();
  await expect(page.getByText(NOT_EMAILED)).toBeVisible();
  await page.keyboard.type(code);
  await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
  await expect(page.getByRole("note").filter({ hasText: BANNER })).toBeVisible();
  await expect(page.getByRole("link", { name: "System email" })).toHaveCount(0);
  await page.getByRole("button", { name: "Decline" }).click();
  await openPage(page, "/dashboard/system-email");
  await expect(
    page.getByRole("heading", { name: "Only an instance admin reads this log" }),
  ).toBeVisible();

  const context = await browser.newContext({ storageState: await signedIn(INSTANCE_ADMIN) });
  const admin = await context.newPage();
  const errors = trackErrors(admin);
  await openPage(admin, "/dashboard");
  await admin.getByRole("note").getByRole("link", { name: "System email" }).click();
  await expect(admin.getByRole("heading", { level: 1, name: "System email" })).toBeVisible();
  await admin.getByLabel("Recipient").fill(email);
  const logged = admin.getByRole("list", { name: "Captured emails" }).getByRole("button");
  await expect(logged).toHaveCount(2);
  const preview = admin.getByRole("article", { name: `Email to ${email}` });
  await expect(preview.getByText("Sign up, locale en.")).toBeVisible();
  await expect(preview.getByText(code, { exact: true })).toBeVisible();
  await logged.last().click();
  await expect(preview.getByText("Invitation, locale en.")).toBeVisible();
  await expect(preview.getByText("None. An invitation carries a link and no code.")).toBeVisible();
  expect(errors).toEqual([]);
  await context.close();
});

test.describe("as an instance admin", () => {
  test.use({ actor: "instance-admin" });

  test("the Example project card creates a project whose request logs an email", async ({
    page,
    request,
    signedIn,
  }) => {
    const errors = trackErrors(page);
    const instanceAdmin = await dashboardContext(await signedIn(INSTANCE_ADMIN));
    await deleteProjectsNamed(instanceAdmin, EXAMPLE);
    try {
      await openPage(page, "/dashboard");
      await page.getByRole("button", { name: "Create the Example project" }).click();
      await expect(page.getByRole("heading", { name: "Example project created" })).toBeVisible();
      await expect(page.getByRole("link", { name: /^Example/ })).toBeVisible();
      await expect(page.getByText("It is shown this once and cannot be read back.")).toBeVisible();
      expect(await accessibilityFailures(page), "light").toEqual([]);
      await page.getByRole("button", { name: "Dark mode" }).click();
      await expect(page.getByRole("button", { name: "Light mode" })).toBeVisible();
      expect(await accessibilityFailures(page), "dark").toEqual([]);
      for (const width of [320, 1280]) {
        await page.setViewportSize({ width, height: 900 });
        const overflow = await sidewaysScroll(page);
        expect(overflow, `the card scrolls the page sideways at ${width} px`).toBeLessThanOrEqual(
          0,
        );
      }

      const command = await page.getByLabel("curl command", { exact: true }).innerText();
      const [, url] = /^curl -X POST (\S+)/.exec(command) ?? [];
      const [, secret] = /-H "Authorization: Bearer ([^"]+)"/.exec(command) ?? [];
      const [, body] = /-d '([^']+)'/.exec(command) ?? [];
      expect(command).toContain('-H "Content-Type: application/json"');
      const response = await request.post(url, {
        headers: { Authorization: `Bearer ${secret}`, "Content-Type": "application/json" },
        data: body,
      });
      expect(response.status(), await response.text()).toBe(200);

      await page.getByRole("link", { name: "email log", exact: true }).click();
      await expect(page.getByRole("heading", { level: 1, name: "Email log" })).toBeVisible();
      const preview = page.getByRole("article", { name: "Email to user@example.com" });
      await expect(preview.getByText("Code", { exact: true })).toBeVisible();
      await expect(preview.getByLabel("Copy code")).toBeVisible();
      expect(errors).toEqual([]);
    } finally {
      await deleteProjectsNamed(instanceAdmin, EXAMPLE);
      await instanceAdmin.dispose();
    }
  });

  for (const colorScheme of ["light", "dark"] as const) {
    test.describe(`in the ${colorScheme} theme`, () => {
      test.use({ colorScheme });

      for (const path of ["/dashboard", "/dashboard/system-email", "/dashboard/instance"]) {
        test(`${path} passes axe`, async ({ page }) => {
          const errors = trackErrors(page);
          await openPage(page, path);
          expect(await accessibilityFailures(page)).toEqual([]);
          expect(errors).toEqual([]);
        });
      }
    });
  }
});
