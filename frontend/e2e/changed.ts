import { expect, type Locator, type Page } from "@playwright/test";

import { accessibilityFailures, openDialog } from "./pages";

export const UNCHANGED = "nothing was changed";
const UNSAVED = "Reloading shows the latest and discards your edits.";

export function changedElsewhere(scope: Page | Locator, what: string): Locator {
  return scope.getByRole("alert").filter({ hasText: `${what} changed elsewhere.` });
}

export async function reload(notice: Locator): Promise<void> {
  await notice.getByRole("button", { name: "Reload" }).click();
  await expect(notice).toHaveCount(0);
}

export async function expectSaveRefused(notice: Locator, save: Locator): Promise<void> {
  await save.click();
  await expect(notice).toContainText(UNSAVED);
  await expect(save).toBeDisabled();
  expect(await accessibilityFailures(notice.page())).toEqual([]);
}

export async function expectStaleDeleteWaits(
  notice: Locator,
  remove: () => Promise<void>,
): Promise<void> {
  await remove();
  await expect(notice).toContainText(UNCHANGED);
  await expect(openDialog(notice.page())).toHaveCount(0);
  await reload(notice);
}
