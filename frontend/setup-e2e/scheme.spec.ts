import { expect, test } from "@playwright/test";

import { start } from "./steps";

test("the toggle is at the top right at every width, and switches the scheme", async ({ page }) => {
  await start(page);
  const html = page.locator("html");
  await page.getByRole("button", { name: "Dark mode" }).click();
  await expect(html).toHaveClass(/\bwa-dark\b/);
  const button = page.getByRole("button", { name: "Light mode" });
  for (const width of [320, 360, 390, 410, 420, 640, 1020, 1030, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    const box = (await button.boundingBox())!;
    expect(width - (box.x + box.width), `at ${width} px`).toBeGreaterThanOrEqual(12);
    expect(width - (box.x + box.width), `at ${width} px`).toBeLessThanOrEqual(24);
    expect(box.y, `at ${width} px`).toBeLessThan(20);
  }
  await button.click();
  await expect(html).toHaveClass(/\bwa-light\b/);
});
