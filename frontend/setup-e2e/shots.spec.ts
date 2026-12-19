import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

import { test } from "@playwright/test";

import {
  openOnInstance,
  openStopped,
  openWithAnotherRunsLink,
  openWithoutLink,
  tour,
} from "./steps";

const directory = resolve(process.env.SHOTS_DIR ?? "test-results/setup-shots");
const SIZES = [
  { width: 1280, height: 800 },
  { width: 768, height: 1024 },
  { width: 375, height: 740 },
];

for (const colorScheme of ["light", "dark"] as const) {
  for (const viewport of SIZES) {
    test.describe(`${viewport.width} px, ${colorScheme}`, () => {
      test.use({ colorScheme, viewport });

      const target = resolve(directory, `${viewport.width}-${colorScheme}`);

      test("without setup", async ({ page }) => {
        mkdirSync(target, { recursive: true });
        await openOnInstance(page);
        await page.screenshot({ path: resolve(target, "00-on-an-instance.png"), fullPage: true });
        await page.unrouteAll();
        await openWithoutLink(page);
        await page.screenshot({ path: resolve(target, "00-without-its-link.png"), fullPage: true });
        await openWithAnotherRunsLink(page);
        await page.screenshot({
          path: resolve(target, "00-another-runs-link.png"),
          fullPage: true,
        });
        await openStopped(page);
        await page.screenshot({ path: resolve(target, "00-stopped.png"), fullPage: true });
      });

      test("every step", async ({ page }) => {
        mkdirSync(target, { recursive: true });
        let count = 0;
        await tour(page, async (state) => {
          count += 1;
          await page.evaluate(() => window.scrollTo(0, 0));
          await page.screenshot({
            path: resolve(target, `${String(count).padStart(2, "0")}-${state}.png`),
            fullPage: true,
          });
        });
      });
    });
  }
}
