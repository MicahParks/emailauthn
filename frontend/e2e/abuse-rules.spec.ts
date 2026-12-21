import { admin, update } from "./api";
import { accessibilityFailures, openDialog, openPage, toast, trackErrors } from "./pages";
import { expect, test } from "./scratch";

test.use({ limits: "default" });

test("a CAPTCHA provider is saved with its site key, and the failed sign-in limit changes", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/abuse"));
  await expect(page.getByRole("textbox", { name: /^Site key/ })).toHaveCount(0);

  await page.getByRole("radio", { name: "Cloudflare Turnstile" }).click();
  const siteKey = page.getByRole("textbox", { name: /^Site key/ });
  await siteKey.fill("1x00000000000000000000 AA");
  await expect(
    page.getByRole("alert").filter({ hasText: "A site key has no spaces" }),
  ).toBeVisible();
  await siteKey.fill("1x00000000000000000000AA");
  await page
    .getByRole("textbox", { name: /^Secret key/ })
    .fill("1x0000000000000000000000000000000AA");
  const failed = page.getByRole("spinbutton", { name: /^Failed sign-ins per IP address/ });
  await expect(failed).toHaveValue("100");
  await failed.fill("40");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Abuse rules saved.")).toBeVisible();

  await page.reload();
  await expect(siteKey).toHaveValue("1x00000000000000000000AA");
  await expect(page.getByText("Stored: …00AA. Leave this blank to keep it.")).toBeVisible();
  await expect(failed).toHaveValue("40");
  const { abuseRules } = await admin<{
    abuseRules: { captchaSiteKey: string; failedSignInsPerIpPerHour: number };
  }>(scratch.admin, "AbuseRulesService/GetAbuseRules", { name: `${scratch.name}/abuseRules` });
  expect(abuseRules).toMatchObject({
    captchaSiteKey: "1x00000000000000000000AA",
    failedSignInsPerIpPerHour: 40,
  });

  await page.getByRole("radio", { name: "None" }).click();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Abuse rules saved.")).toBeVisible();
  await expect(siteKey).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("a reset clears the domains and restores the limits, after a confirmation", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const name = `${scratch.name}/abuseRules`;
  await update(scratch, "abuseRules", {
    allowedEmailDomains: ["example.com"],
    blockDisposableEmails: true,
    failedSignInsPerIpPerHour: 40,
  });
  await openPage(page, scratch.path("/abuse"));
  const allowed = page.getByRole("button", { name: "Remove example.com" });
  const failed = page.getByRole("spinbutton", { name: /^Failed sign-ins per IP address/ });
  await expect(allowed).toBeVisible();
  await failed.fill("60");

  const reset = page.getByRole("button", { name: "Reset to defaults" }).first();
  const dialog = openDialog(page);
  await reset.click();
  await expect(dialog).toContainText("Your unsaved changes are discarded.");
  expect(await accessibilityFailures(page)).toEqual([]);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(allowed).toBeVisible();
  await expect(failed).toHaveValue("60");

  await reset.click();
  await dialog.getByRole("button", { name: "Reset to defaults" }).click();
  await expect(toast(page, "Abuse rules reset to their defaults.")).toBeVisible();
  await expect(allowed).toHaveCount(0);
  await expect(page.getByRole("switch", { name: "Block disposable addresses" })).not.toBeChecked();
  await expect(failed).toHaveValue("100");
  await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
  const { abuseRules } = await admin<{
    abuseRules: { allowedEmailDomains?: string[]; failedSignInsPerIpPerHour: number };
  }>(scratch.admin, "AbuseRulesService/GetAbuseRules", { name });
  expect(abuseRules.allowedEmailDomains ?? []).toEqual([]);
  expect(abuseRules.failedSignInsPerIpPerHour).toBe(100);
  expect(errors).toEqual([]);
});

test("a limit of 0 turns it off, and the page marks it Disabled", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/abuse"));
  const perAddress = page.getByRole("spinbutton", { name: /^Challenges per address/ });
  const disabled = page.locator("wa-badge", { hasText: "Disabled" });
  await expect(perAddress).toHaveValue("5");
  await expect(disabled).toHaveCount(0);

  await perAddress.fill("0");
  await expect(disabled).toBeVisible();
  const save = page.getByRole("button", { name: "Save changes" });
  const dialog = openDialog(page);
  await save.click();
  await expect(dialog).toContainText("0 means no limit, not zero emails.");
  await expect(dialog.getByRole("listitem")).toHaveText([/^Challenges per address, per hour:/]);
  expect(await accessibilityFailures(page)).toEqual([]);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(toast(page, "Abuse rules saved.")).toHaveCount(0);
  await expect(perAddress).toHaveValue("0");

  const failed = page.getByRole("spinbutton", { name: /^Failed sign-ins per IP address/ });
  await failed.fill("0");
  await save.click();
  await expect(dialog.getByRole("listitem")).toHaveCount(2);
  await dialog.getByRole("button", { name: "Turn off limits" }).click();
  await expect(toast(page, "Abuse rules saved.")).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await failed.fill("100");
  await save.click();
  await expect(save).toHaveCount(0);

  await page.reload();
  await expect(failed).toHaveValue("100");
  await expect(perAddress).toHaveValue("0");
  await expect(disabled).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);
  const { abuseRules } = await admin<{ abuseRules: { challengesPerEmailPerHour: number } }>(
    scratch.admin,
    "AbuseRulesService/GetAbuseRules",
    { name: `${scratch.name}/abuseRules` },
  );
  expect(abuseRules.challengesPerEmailPerHour).toBe(0);
  expect(errors).toEqual([]);
});
