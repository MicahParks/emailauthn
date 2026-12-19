import type { Page } from "@playwright/test";

import { DASHBOARD_PAGES, hostedPath, openPage, PUBLIC_PAGES, sidewaysScroll } from "./pages";
import { expect, test, workspacePath } from "./world";

const WIDTHS = [320, 390, 768, 1280, 1920];

async function expectFits(page: Page, path: string) {
  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: 900 });
    await openPage(page, path);
    const overflow = await sidewaysScroll(page);
    expect(overflow, `${path} scrolls sideways at ${width} px`).toBeLessThanOrEqual(0);
    const heading = await page.getByRole("heading", { level: 1 }).first().boundingBox();
    expect(heading, `${path} has no h1 at ${width} px`).not.toBeNull();
    expect(heading!.x, `${path} h1 starts off screen at ${width} px`).toBeGreaterThanOrEqual(0);
    expect(
      heading!.x + heading!.width,
      `${path} h1 ends off screen at ${width} px`,
    ).toBeLessThanOrEqual(width);
  }
}

for (const path of PUBLIC_PAGES) {
  test(path, async ({ page }) => expectFits(page, path));
}

test("the hosted sign-in page", async ({ page }) => expectFits(page, hostedPath()));

test.describe("as an owner", () => {
  test.use({ actor: "owner" });

  for (const path of DASHBOARD_PAGES) {
    test(path, async ({ page }) => expectFits(page, workspacePath(path)));
  }
});
