import { sentCode, sentEmail, uniqueEmail } from "./mail";
import {
  CODE_WIDTHS,
  codeBoxesOverflow,
  DASHBOARD_PAGES,
  expectRenders,
  hostedPath,
  openPage,
  PUBLIC_PAGES,
  requestDashboardCode,
  trackErrors,
} from "./pages";
import { expect, test, workspacePath } from "./world";

for (const path of PUBLIC_PAGES) {
  test(`${path} renders`, async ({ page }) => expectRenders(page, path));
}

test("the hosted sign-in page renders", async ({ page }) => expectRenders(page, hostedPath()));

test.describe("as an owner", () => {
  test.use({ actor: "owner" });

  for (const path of DASHBOARD_PAGES) {
    test(`${path} renders`, async ({ page }) => expectRenders(page, workspacePath(path)));
  }

  test("the account menu opens the site's support page on the kind of message chosen", async ({
    page,
    context,
  }) => {
    await context.route("https://emailauthn.com/**", (route) =>
      route.fulfill({ contentType: "text/html", body: "<title>Support</title>" }),
    );
    await openPage(page, "/dashboard");
    for (const [item, type] of [
      ["Report a bug", "bug"],
      ["Request a feature", "feature"],
    ]) {
      await page.getByRole("button", { name: /@/ }).click();
      const opened = context.waitForEvent("page");
      await page.getByRole("menuitem", { name: item }).click();
      const tab = await opened;
      await tab.waitForURL(`https://emailauthn.com/support?type=${type}`);
      await tab.close();
    }
  });
});

test("an invited address signs in with the logged code and finds its invitation", async ({
  page,
  invite,
}) => {
  const email = uniqueEmail("invited");
  await invite(email, "viewer");
  await page.goto("/login");
  const offset = await requestDashboardCode(page, email);
  const code = await sentCode(email, offset);
  await expect(page.getByText(email)).toBeVisible();
  for (const width of CODE_WIDTHS) {
    await page.setViewportSize({ width, height: 900 });
    expect(await codeBoxesOverflow(page), `the code boxes scroll at ${width} px`).toBe(0);
  }
  await page.keyboard.type(code);
  await expect(page).toHaveURL(/\/dashboard/);
  await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
  await expect(page.getByText("invited you as viewer.")).toBeVisible();
  await page.getByRole("button", { name: "Decline" }).click();
  await expect(page.getByRole("heading", { name: "You are not in a project yet" })).toBeVisible();
});

test("the logged link signs an invited address in, and lands where it was headed", async ({
  page,
  browser,
  invite,
}) => {
  const email = uniqueEmail("linked");
  await invite(email, "viewer");
  await page.goto("/login?next=/dashboard/account");
  const offset = await requestDashboardCode(page, email);
  const { link } = await sentEmail(email, offset);
  expect(new URL(link).pathname).toBe("/login");

  const context = await browser.newContext();
  const phone = await context.newPage();
  await phone.goto(link);
  await expect(
    phone.getByRole("heading", { level: 1, name: "Approve this sign-in?" }),
  ).toBeVisible();
  await phone.getByRole("button", { name: "Approve" }).click();
  await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
  await context.close();

  await expect(
    page.getByRole("heading", { level: 1, name: `Continue as ${email}?` }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard\/account$/);
  await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
  await page.goto("/login");
  await expect(page).toHaveURL(/\/dashboard$/);
});

test("the logged link signs in the browser that asked for it", async ({ page, invite }) => {
  const errors = trackErrors(page);
  const email = uniqueEmail("linked");
  await invite(email, "viewer");
  await page.goto("/login");
  const offset = await requestDashboardCode(page, email);
  await page.goto((await sentEmail(email, offset)).link);
  await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
  await expect(page.getByText("invited you as viewer.")).toBeVisible();
  await page.goto("/login?token=nope");
  await expect(
    page.getByRole("heading", { level: 1, name: "This link is not valid" }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
