import type { Page } from "@playwright/test";

import { openPage, patchAnswer } from "./pages";
import { expect, test, workspacePath } from "./world";

type Scheme = "light" | "dark";

const NAMES = { light: "Light mode", dark: "Dark mode" };

async function expectScheme(page: Page, scheme: Scheme): Promise<void> {
  await expect(page.locator("html")).toHaveClass(new RegExp(`\\bwa-${scheme}\\b`));
}

async function toggle(page: Page, to: Scheme): Promise<void> {
  await page.getByRole("button", { name: NAMES[to] }).click();
  await expectScheme(page, to);
}

const stored = (page: Page) => page.evaluate(() => localStorage.getItem("theme"));

for (const [device, other] of [
  ["light", "dark"],
  ["dark", "light"],
] as const) {
  test.describe(`on a device preferring ${device}`, () => {
    test.use({ colorScheme: device });

    test(`the docs toggle to ${other}, sign-in and an open tab follow, and toggling back forgets it`, async ({
      page,
      context,
    }) => {
      await openPage(page, "/docs");
      await expectScheme(page, device);
      const tab = await context.newPage();
      await openPage(tab, "/login");
      await toggle(page, other);
      expect(await stored(page)).toBe(other);
      await expectScheme(tab, other);
      await tab.reload();
      await expectScheme(tab, other);
      await toggle(tab, device);
      expect(await stored(tab)).toBeNull();
      await expectScheme(page, device);
      await page.emulateMedia({ colorScheme: other });
      await expectScheme(page, other);
    });

    test("the hosted page follows the device whatever was picked", async ({ page }) => {
      await openPage(page, "/login");
      await toggle(page, other);
      await page.goto("/auth/login");
      await expectScheme(page, device);
      await expect(page.getByRole("button", { name: /mode$/ })).toHaveCount(0);
    });
  });
}

test("the docs header ends with the dashboard and the toggle, at the page's margin from 320 px", async ({
  page,
}) => {
  await openPage(page, "/docs");
  const header = page.getByRole("banner");
  await expect(header.getByRole("navigation").locator("a, button")).toHaveText([
    "Docs",
    "Dashboard",
    /Dark mode/,
  ]);
  const home = header.getByRole("link", { name: "EmailAuthn home" });
  const button = header.getByRole("button", { name: NAMES.dark });
  for (let width = 320; width <= 700; width += 10) {
    await page.setViewportSize({ width, height: 900 });
    const logo = (await home.boundingBox())!;
    const box = (await button.boundingBox())!;
    expect(width - (box.x + box.width), `at ${width} px`).toBeCloseTo(logo.x, 0);
  }
});

test.describe("in the dashboard", () => {
  test.use({ actor: "owner" });

  for (const width of [320, 1280]) {
    test(`the toggle is at the top right at ${width} px, with a license badge or none, and keeps its pick`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      const keys = workspacePath("/dashboard/projects/:project/keys");
      await openPage(page, keys);
      await expect(page.getByRole("button", { name: /^License/ })).toBeVisible();
      await toggle(page, "dark");
      await patchAnswer(page, "InstanceService/GetInstance", (body) => {
        body.instance.license = { state: "LICENSE_STATE_LICENSED", license: { licensee: "Acme" } };
        return body;
      });
      await openPage(page, keys);
      await expectScheme(page, "dark");
      await expect(page.getByRole("button", { name: /^License/ })).toHaveCount(0);
      const box = (await page.getByRole("button", { name: NAMES.light }).boundingBox())!;
      expect(box.x + box.width).toBeCloseTo(width - (width < 640 ? 16 : 24), 0);
      expect(box.y).toBeLessThan(100);
    });
  }
});
