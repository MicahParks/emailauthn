import { expect, test } from "@playwright/test";

import { openDialog } from "../e2e/pages";
import {
  ADMIN,
  built,
  clickContinue,
  field,
  fillEmail,
  fillUrl,
  fromUrlToReview,
  link,
  openOnInstance,
  openStopped,
  pick,
  proceed,
  RESEND_KEY,
  revealEnv,
  row,
  save,
  start,
  stepLink,
  title,
  toLocalReview,
  toPath,
  type,
} from "./steps";

test("the URL names the step, and back and forward move between steps", async ({ page }) => {
  await start(page);
  await page.goto("/");
  await expect(page).toHaveURL(/\/setup\/license$/);
  await toPath(page);
  await expect(page).toHaveURL(/\/setup\/path$/);
  await page.goBack();
  await expect(title(page, "mode")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Production or staging/ })).toBeChecked();
  await page.goBack();
  await expect(title(page, "license")).toBeVisible();
  await page.goForward();
  await page.goForward();
  await expect(title(page, "path")).toBeVisible();
});

test("a step that is not reached yet opens the step to finish first", async ({ page }) => {
  await page.goto(link("/setup/email"));
  await expect(title(page, "license")).toBeVisible();
  await expect(page).toHaveURL(/\/setup\/license$/);
  await page.goto("/setup/no-such-step");
  await expect(page).toHaveURL(/\/setup\/license$/);
});

test("a reload keeps the step and the answers, and no secret", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await fillUrl(page);
  await proceed(page, "database");
  await proceed(page, "email");
  await fillEmail(page);
  await proceed(page, "admin");
  await type(page, "ADMINS", ADMIN);

  const stored = await page.evaluate(() => JSON.stringify(sessionStorage));
  expect(stored).toContain("auth@example.com");
  expect(stored).not.toContain(RESEND_KEY);
  expect(await page.evaluate(() => localStorage.length)).toBe(0);

  await page.reload();
  await expect(title(page, "admin")).toBeVisible();
  await expect(field(page, "ADMINS").locator("input")).toHaveValue(ADMIN);
  const notice = page.locator("wa-callout").filter({ hasText: "This page was reloaded." });
  await expect(notice).toContainText("Resend API key, under System email");

  await notice.getByRole("link", { name: "System email" }).click();
  await expect(title(page, "email")).toBeVisible();
  await expect(field(page, "SYSTEM_EMAIL_FROM_ADDRESS").locator("input")).toHaveValue(
    "auth@example.com",
  );
  await expect(field(page, "SYSTEM_EMAIL_RESEND_API_KEY").locator("input")).toHaveValue("");
  await type(page, "SYSTEM_EMAIL_RESEND_API_KEY", RESEND_KEY);
  await expect(notice).toHaveCount(0);
});

test("a secret a reload lost is asked for after each later reload, and only while its field shows", async ({
  page,
}) => {
  const password = page.getByLabel("PostgreSQL password");
  const notice = page.locator("wa-callout").filter({ hasText: "This page was reloaded." });
  await toPath(page);
  await proceed(page, "url");
  await fillUrl(page);
  await proceed(page, "database");
  await password.fill("the-volumes-own");
  await proceed(page, "email");
  await fillEmail(page);

  await page.reload();
  await expect(notice).toContainText("PostgreSQL password, under Database");
  await page.reload();
  await expect(title(page, "email")).toBeVisible();
  await expect(notice).toContainText("PostgreSQL password, under Database");
  await expect(notice).toContainText("Resend API key, under System email");

  await pick(page, "SMTP");
  await expect(notice).toContainText("PostgreSQL password");
  await expect(notice).not.toContainText("Resend API key");
  await pick(page, "Resend");
  await expect(notice).toContainText("Resend API key, under System email");

  await notice.getByRole("link", { name: "Database" }).click();
  await expect(password).toHaveValue("");
  await password.fill("the-volumes-own");
  await expect(notice).not.toContainText("PostgreSQL password");
  await pick(page, "A PostgreSQL I run");
  await page.reload();
  await expect(title(page, "database")).toBeVisible();
  await expect(notice).toContainText("Resend API key");
  await expect(notice).not.toContainText("PostgreSQL password");
  await pick(page, "PostgreSQL in the Compose file");
  await expect(notice).toContainText("PostgreSQL password, under Database");
});

test("a reload on the files goes back to the review, which builds again", async ({ page }) => {
  await toLocalReview(page);
  await proceed(page, "files");
  await save(page);
  await page.reload();
  await expect(title(page, "review")).toBeVisible();
  await built(page);
  await proceed(page, "files");
  await expect(page.getByText("You downloaded an earlier build.")).toBeVisible();
  await save(page);
  await expect(page.getByText("You downloaded an earlier build.")).toHaveCount(0);
});

test("changing an answer after the build closes the files until it builds again", async ({
  page,
}) => {
  await toPath(page);
  await proceed(page, "url");
  await fromUrlToReview(page);
  await proceed(page, "files");
  await expect(stepLink(page, "Files")).toBeEnabled();
  await stepLink(page, "Instance admin").click();
  await type(page, "ADMINS", "grace@example.com");
  await expect(stepLink(page, "Files")).toBeDisabled();
  await stepLink(page, "Review").click();
  await built(page);
  await expect(row(page, "EMAILAUTHN_ADMINS")).toContainText("grace@example.com");
  await proceed(page, "files");
  await expect(await revealEnv(page)).toContainText("EMAILAUTHN_ADMINS=grace@example.com");
});

test("starting over clears every answer", async ({ page }) => {
  await toPath(page);
  await page.getByRole("button", { name: "Start over" }).click();
  await openDialog(page).getByRole("button", { name: "Start over" }).click();
  await expect(title(page, "license")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Community/ })).not.toBeChecked();
  await expect(stepLink(page, "Mode")).toBeDisabled();
  await page.reload();
  await expect(title(page, "license")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Community/ })).not.toBeChecked();
});

test("the flow works from the keyboard", async ({ page }) => {
  await start(page);
  await expect(title(page, "license")).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("radio", { name: /^Community/ })).toBeChecked();
  await page.keyboard.press("Enter");
  await expect(title(page, "mode")).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Space");
  await expect(page.getByRole("radio", { name: /^Local mode/ })).toBeChecked();
  await page.keyboard.press("Enter");
  await expect(title(page, "review")).toBeFocused();
  await built(page);
  await page.getByRole("button", { name: "Get the files", exact: true }).focus();
  await page.keyboard.press("Enter");
  await expect(title(page, "files")).toBeFocused();
});

test("on a running instance, the page says setup is its own command", async ({ page }) => {
  await openOnInstance(page);
  await expect(page.getByLabel("the command that starts setup", { exact: true })).toHaveText(
    "docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup",
  );
});

test("setup that was stopped says so, and tries again", async ({ page }) => {
  await openStopped(page);
  await page.unrouteAll();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(title(page, "license")).toBeVisible();
});

test("a step says when setup stops answering, and keeps the answers", async ({ page }) => {
  await start(page);
  await pick(page, "Community");
  await proceed(page, "mode");
  await pick(page, "Local mode");
  await page.route(/SetupService\/ValidateDraft$/, (route) => route.abort());
  await clickContinue(page);
  await expect(page.getByRole("alert")).toContainText(
    "Setup did not answer. If setup was stopped, start it again and open the link it prints, in this tab",
  );
  await page.unrouteAll();
  await proceed(page, "review");
  await built(page);
});
