import { expect, test } from "@playwright/test";

import { openDialog } from "../e2e/pages";
import {
  clickContinue,
  field,
  fillEmail,
  fillUrl,
  fromUrlToReview,
  pick,
  proceed,
  start,
  stepLink,
  title,
  toPath,
  type,
} from "./steps";

test("a missing mode is asked for", async ({ page }) => {
  await start(page);
  await pick(page, "Community");
  await proceed(page, "mode");
  await clickContinue(page);
  await expect(page.getByRole("alert")).toHaveText("Choose where it will run.");
});

test("the public URL's problems show at its field", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await clickContinue(page);
  await expect(field(page, "PUBLIC_URL").getByRole("alert")).toHaveText("Public URL is required.");
  await expect(field(page, "PUBLIC_URL").locator("input")).toBeFocused();

  await type(page, "PUBLIC_URL", "auth.example.com");
  await expect(field(page, "PUBLIC_URL").getByRole("alert")).toHaveCount(0);
  await clickContinue(page);
  await expect(field(page, "PUBLIC_URL").getByRole("alert")).toHaveText(
    '"auth.example.com" is not a URL of only a scheme and a host, such as https://auth.example.com.',
  );
  await expect(title(page, "url")).toBeVisible();

  await fillUrl(page);
  await proceed(page, "database");
});

test("the Compose PostgreSQL's password is held to what a URL carries", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await fillUrl(page);
  await proceed(page, "database");
  await page.getByLabel("PostgreSQL password").fill("two words");
  await clickContinue(page);
  await expect(page.getByRole("alert")).toContainText(
    "The PostgreSQL password goes into the database URL: use letters, digits, - and _ only",
  );
});

test("an external database needs its URL on the manual path", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await fillUrl(page);
  await proceed(page, "database");
  await pick(page, "A PostgreSQL I run");
  await clickContinue(page);
  await expect(field(page, "DATABASE_URL").getByRole("alert")).toHaveText(
    "Database URL is required.",
  );
});

test("system email names every missing setting at once, then what the server refuses", async ({
  page,
}) => {
  await toPath(page);
  await proceed(page, "url");
  await fillUrl(page);
  await proceed(page, "database");
  await proceed(page, "email");
  await clickContinue(page);
  await expect(page.getByRole("alert")).toHaveText("Choose a provider.");

  await pick(page, "Mailgun");
  await clickContinue(page);
  await expect(field(page, "SYSTEM_EMAIL_FROM_ADDRESS").getByRole("alert")).toHaveText(
    "From address is required.",
  );
  await expect(field(page, "SYSTEM_EMAIL_MAILGUN_API_KEY").getByRole("alert")).toHaveText(
    "Mailgun API key is required.",
  );
  await expect(field(page, "SYSTEM_EMAIL_MAILGUN_DOMAIN").getByRole("alert")).toHaveText(
    "Mailgun domain is required.",
  );

  await pick(page, "Resend");
  await fillEmail(page);
  await type(page, "SYSTEM_EMAIL_FROM_ADDRESS", "not an address");
  await clickContinue(page);
  await expect(field(page, "SYSTEM_EMAIL_FROM_ADDRESS").getByRole("alert")).toHaveText(
    'From address "not an address" is not an email address.',
  );

  await pick(page, "SMTP");
  await expect(field(page, "SYSTEM_EMAIL_SMTP_PORT").locator("input")).toHaveValue("587");
  await type(page, "SYSTEM_EMAIL_FROM_ADDRESS", "auth@example.com");
  await type(page, "SYSTEM_EMAIL_SMTP_HOST", "smtp.example.com");
  await type(page, "SYSTEM_EMAIL_SMTP_PORT", "99999");
  await clickContinue(page);
  await expect(field(page, "SYSTEM_EMAIL_SMTP_PORT").getByRole("alert")).toHaveText(
    '"99999" is not a whole number from 1 to 65535.',
  );
});

test("a problem found at the review leads back to its field", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await fromUrlToReview(page);

  await page.getByRole("button", { name: "Change Security log" }).click();
  await expect(title(page, "security")).toBeVisible();
  await type(page, "SECURITY_EVENT_RETENTION_DAYS", "5");
  await stepLink(page, "Review").click();
  await expect(title(page, "review")).toBeVisible();
  const problems = page.getByRole("alert").filter({ hasText: "1 thing to fix" });
  await expect(problems).toContainText('"5" is not a whole number from 30 to 36500.');
  await expect(page.getByRole("button", { name: "Get the files", exact: true })).toBeDisabled();

  await problems.getByRole("button", { name: "Fix under Security log" }).click();
  await expect(field(page, "SECURITY_EVENT_RETENTION_DAYS").getByRole("alert")).toHaveText(
    '"5" is not a whole number from 30 to 36500.',
  );
  await type(page, "SECURITY_EVENT_RETENTION_DAYS", "90");
  await proceed(page, "review");
  await expect(page.getByRole("button", { name: "Get the files", exact: true })).toBeEnabled();
});

test("another setting's problem opens the other settings", async ({ page }) => {
  await toPath(page);
  await proceed(page, "url");
  await fromUrlToReview(page);
  await page.getByRole("button", { name: "Other settings", exact: true }).click();
  const dialog = openDialog(page);
  await dialog.locator('[data-setting="EMAILAUTHN_SHUTDOWN_GRACE"] input').fill("soon");
  await dialog.getByRole("button", { name: "Done", exact: true }).click();
  const problems = page.getByRole("alert").filter({ hasText: "1 thing to fix" });
  await expect(problems).toContainText('"soon" is not a duration such as 30s.');
  await problems.getByRole("button", { name: "Open other settings" }).click();
  await expect(
    openDialog(page).locator('[data-setting="EMAILAUTHN_SHUTDOWN_GRACE"]').getByRole("alert"),
  ).toHaveText('"soon" is not a duration such as 30s.');
});
