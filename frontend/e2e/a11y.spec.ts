import type { Page } from "@playwright/test";

import {
  accessibilityFailures,
  DASHBOARD_PAGES,
  hostedPath,
  openPage,
  PUBLIC_PAGES,
} from "./pages";
import { expect, test, workspacePath } from "./world";

async function expectAccessible(page: Page, path: string) {
  await openPage(page, path);
  expect(
    await accessibilityFailures(page),
    `${path} has serious or critical accessibility violations`,
  ).toEqual([]);
}

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    for (const path of PUBLIC_PAGES) {
      test(path, async ({ page }) => expectAccessible(page, path));
    }

    test("the hosted sign-in page", async ({ page }) => expectAccessible(page, hostedPath()));

    test.describe("as an owner", () => {
      test.use({ actor: "owner" });

      for (const path of DASHBOARD_PAGES) {
        test(path, async ({ page }) => expectAccessible(page, workspacePath(path)));
      }
    });
  });
}
