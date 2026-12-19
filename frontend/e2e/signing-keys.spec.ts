import { accessibilityFailures, openDialog, openPage, toast, trackErrors } from "./pages";
import { expect, test } from "./scratch";

test("a key of another algorithm is published, waits to sign, and shows its public half", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/signing-keys"));
  const keys = page.getByRole("table", { name: "Signing keys" }).locator("tbody tr");
  await expect(keys).toHaveCount(1);
  await expect(keys).toContainText("RS256");
  await expect(keys).toContainText("Active");

  await page.getByRole("button", { name: "Rotate key" }).click();
  const dialog = openDialog(page);
  await expect(dialog.getByRole("radio", { name: /^RS256/ })).toBeFocused();
  await expect(dialog.getByRole("radio", { name: /^RS256/ })).toContainText("(in use now)");
  expect(await accessibilityFailures(page)).toEqual([]);
  await dialog.getByRole("radio", { name: /^ES256/ }).click();
  await dialog.getByRole("button", { name: "Rotate key" }).click();
  await expect(toast(page, "New key published.")).toBeVisible();
  await expect(keys).toHaveCount(2);
  const pending = keys.filter({ hasText: "Pending" });
  await expect(pending).toContainText("ES256");

  await pending.getByRole("button", { name: /public key/i }).click();
  await expect(openDialog(page)).toContainText('"crv": "P-256"');
  expect(errors).toEqual([]);
});
