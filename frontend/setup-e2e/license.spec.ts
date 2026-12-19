import { expect, test, type Page } from "@playwright/test";

import {
  clickContinue,
  fromModeToLocalReview,
  keys,
  pick,
  proceed,
  row,
  start,
  title,
  TRIAL_ORIGIN,
} from "./steps";

async function enter(page: Page, key: string): Promise<void> {
  await start(page);
  await pick(page, "Commercial");
  await page.getByLabel("License key").fill(key);
}

async function refused(page: Page, text: string | RegExp): Promise<void> {
  await clickContinue(page);
  await expect(page.getByRole("alert").filter({ hasText: text })).toBeVisible();
  await expect(title(page, "license")).toBeVisible();
  await expect(page).toHaveURL(/\/setup\/license$/);
}

test("the three licenses are worded by this build", async ({ page }) => {
  await start(page);
  for (const name of ["Commercial", "Community", "Free Trial"]) {
    await expect(page.getByRole("radio", { name: new RegExp(`^${name}`) })).not.toBeChecked();
  }
  await clickContinue(page);
  await expect(page.getByRole("alert")).toHaveText("Choose a license to continue.");

  await pick(page, "Community");
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(page.getByText("A charity, school, public research organization")).toBeVisible();
  await page.getByText("Read the Hypoxia Community License 1.0.0").click();
  await expect(page.getByRole("heading", { name: "Acceptance" })).toBeVisible();
});

test("a key that does not verify is refused", async ({ page }) => {
  await enter(page, "EMAILAUTHN-1.not-a-key.at-all");
  await refused(page, "The license key does not verify");
});

test("a key whose updates ended before this build is refused", async ({ page }) => {
  const issued = await keys(page);
  await enter(page, issued.updatesEnded);
  await refused(page, /The license key for Acme, Inc\. is valid, and its updates ended on/);
});

test("a revoked key is refused", async ({ page }) => {
  const issued = await keys(page);
  await enter(page, issued.revoked);
  await refused(page, "The license key for Acme, Inc. was revoked");
});

test("a valid key reads back its licensee and update end, and is built in", async ({ page }) => {
  const issued = await keys(page);
  await enter(page, issued.valid);
  await page.getByRole("button", { name: "Verify the key" }).click();
  const report = page.getByRole("status").filter({ hasText: `Licensed to ${issued.licensee}` });
  await expect(report).toContainText(`Updates end`);
  await expect(report).toContainText(issued.updateEnd.slice(0, 4));
  await expect(page.getByRole("button", { name: "Verify the key" })).toHaveCount(0);

  await proceed(page, "mode");
  await fromModeToLocalReview(page);
  await expect(row(page, "EMAILAUTHN_LICENSE_KEY")).not.toContainText("EMAILAUTHN-1.");
  await page.getByRole("button", { name: "Show License key" }).click();
  await expect(row(page, "EMAILAUTHN_LICENSE_KEY")).toContainText(issued.valid);
  await expect(row(page, "EMAILAUTHN_LICENSE_FREE")).toHaveCount(0);
});

test("without a key yet, Commercial leads to Free Trial", async ({ page }) => {
  await start(page);
  await pick(page, "Commercial");
  await refused(page, "Enter your license key. Without one yet, start on Free Trial.");
  await expect(page.getByRole("link", { name: "Buy one at emailauthn.com" })).toHaveAttribute(
    "href",
    "https://emailauthn.com/buy",
  );
  await page.getByRole("button", { name: "start on Free Trial" }).click();
  await expect(page.getByRole("radio", { name: /^Free Trial/ })).toBeChecked();
  await expect(page.getByText("It starts today")).toBeVisible();

  await proceed(page, "mode");
  await fromModeToLocalReview(page);
  await expect(row(page, "EMAILAUTHN_LICENSE_FREE")).toContainText("free-trial");
  await expect(row(page, "EMAILAUTHN_LICENSE_TRIAL_START")).toContainText("Generated");
});

test("a Free Trial that has ended is refused at the license", async ({ page }) => {
  await start(page, TRIAL_ORIGIN);
  await expect(title(page, "review")).toBeVisible();
  const problems = page.getByRole("alert").filter({ hasText: "1 thing to fix" });
  await expect(problems).toContainText(
    /This Free Trial started on \d{4}-\d{2}-\d{2} and ended after \d{4}-\d{2}-\d{2}: choose Community if it covers you, or enter a license key\./,
  );
  await expect(page.getByRole("button", { name: "Get the files", exact: true })).toBeDisabled();

  await problems.getByRole("button", { name: "Fix under License" }).click();
  await expect(title(page, "license")).toBeVisible();
  await expect(page.getByText("It started on")).toBeVisible();
  await refused(page, "This Free Trial started on");

  await pick(page, "Community");
  await expect(page.getByRole("alert")).toHaveCount(0);
  await proceed(page, "mode");
});
