import { expect, test } from "@playwright/test";

import { accessibilityFailures } from "../e2e/pages";
import {
  built,
  LOADED_ORIGIN,
  openWithAnotherRunsLink,
  openWithoutLink,
  start,
  tour,
} from "./steps";

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    test("every step", async ({ page }) => {
      await tour(page, async (state) => {
        expect(
          await accessibilityFailures(page),
          `${state} has serious or critical accessibility violations`,
        ).toEqual([]);
      });
    });

    test("the review of a setup started from a file", async ({ page }) => {
      await start(page, LOADED_ORIGIN);
      await built(page);
      expect(await accessibilityFailures(page)).toEqual([]);
    });

    test("setup opened without its link, and with another run's", async ({ page }) => {
      await openWithoutLink(page);
      expect(await accessibilityFailures(page)).toEqual([]);
      await openWithAnotherRunsLink(page);
      expect(await accessibilityFailures(page)).toEqual([]);
    });
  });
}
