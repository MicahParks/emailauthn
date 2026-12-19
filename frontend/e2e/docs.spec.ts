import { expect, test } from "@playwright/test";

import { openPage, sidewaysScroll, trackErrors } from "./pages";

test("search finds a section and goes to it", async ({ page }) => {
  const errors = trackErrors(page);
  await openPage(page, "/docs");
  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog", { name: "Search the docs" });
  await expect(dialog).toBeVisible();
  await page.getByRole("searchbox", { name: "Search" }).fill("verify the signature");
  const result = page
    .getByRole("list", { name: "Results" })
    .getByRole("link", { name: /Webhooks › Verify the signature/ });
  await expect(result).toBeVisible();
  await result.click();
  await expect(page).toHaveURL(/\/docs\/integrate\/webhooks#verify-the-signature$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Webhooks");
  expect(errors).toEqual([]);
});

test("a search whose index did not load says so, and the next keystroke or Try again loads it", async ({
  page,
}) => {
  const index = /docs\/search|\/search-[\w-]+\.js/;
  const failure = () => page.waitForEvent("requestfailed", (request) => index.test(request.url()));
  await page.route(index, (route) => route.abort());
  await openPage(page, "/docs");
  let failed = failure();
  await page.keyboard.press("Control+k");
  const field = page.getByRole("searchbox", { name: "Search" });
  await field.fill("verify the");
  await failed;
  const alert = page.getByRole("alert");
  await expect(alert).toContainText("Search could not load.");
  await expect(page.getByText("Nothing matches.")).toHaveCount(0);

  failed = failure();
  await field.fill("verify the signature");
  await failed;
  await expect(alert).toBeVisible();

  await page.unroute(index);
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(
    page
      .getByRole("list", { name: "Results" })
      .getByRole("link", { name: /Webhooks › Verify the signature/ }),
  ).toBeVisible();
  await expect(alert).toHaveCount(0);
  await expect(field).toBeFocused();
});

test("a chosen language follows the reader to every code sample", async ({ page }) => {
  await openPage(page, "/docs/quickstart");
  const firstGroup = page.locator("wa-tab-group").first();
  await firstGroup.getByRole("tab", { name: "Python" }).click();
  await expect(
    page.locator("wa-tab-group").nth(1).getByRole("tab", { name: "Python" }),
  ).toHaveAttribute("aria-selected", "true");
  await openPage(page, "/docs/integrate/webhooks");
  await expect(
    page.locator("wa-tab-group").first().getByRole("tab", { name: "Python" }),
  ).toHaveAttribute("aria-selected", "true");
});

test("a file chosen in one sample stays chosen when another sample lacks it", async ({ page }) => {
  await openPage(page, "/docs/deploy/kustomize");
  const production = page.locator("wa-tab-group").first();
  const local = page.locator("wa-tab-group").last();
  await production.getByRole("tab", { name: "emailauthn.env" }).click();
  await expect(local.getByRole("tab", { name: "emailauthn.env" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  const ingress = production.getByRole("tab", { name: "ingress.yaml" });
  await ingress.click();
  await expect(local.getByRole("tab", { name: "kustomization.yaml" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(ingress).toHaveAttribute("aria-selected", "true");
  await expect(production.getByRole("tabpanel")).toContainText("kind: Ingress");
});

test("a table keeps a name whole on a wide screen and fits a narrow one", async ({ page }) => {
  await openPage(page, "/docs/sign-in/passwords");
  const table = page.locator(".docs-table").filter({ hasText: "passwordBreachCheck" }).first();
  const name = table.locator("code", { hasText: /^passwordBreachCheck$/ });
  const lines = () => name.evaluate((code) => code.getClientRects().length);
  await page.setViewportSize({ width: 1280, height: 900 });
  expect(await lines()).toBe(1);
  await page.setViewportSize({ width: 375, height: 900 });
  expect(await lines()).toBeGreaterThan(1);
  expect(await table.evaluate((box) => box.scrollWidth - box.clientWidth)).toBe(0);
});

test("a long name in a heading or over a code sample wraps on a narrow screen", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 900 });
  await openPage(page, "/docs/integrate/openid-connect/troubleshooting");
  expect(await sidewaysScroll(page)).toBe(0);
  const heading = page.getByRole("heading", { name: "OIDC_RESPONSE_MODE_UNSUPPORTED" });
  const lines = await heading.evaluate((element) =>
    [...element.childNodes]
      .filter((node) => node.nodeType === Node.TEXT_NODE)
      .map((part) => {
        const range = document.createRange();
        range.selectNodeContents(part);
        return range.getClientRects().length;
      }),
  );
  expect(lines, "each part of the name is whole on its line").toEqual([1, 1, 1, 1]);
  expect(await heading.evaluate((element) => element.getClientRects()[0]!.height)).toBeGreaterThan(
    40,
  );

  for (const path of ["/docs/deploy/linux", "/docs/reference/password-service"]) {
    await openPage(page, path);
    expect(await sidewaysScroll(page), `${path} scrolls sideways`).toBe(0);
  }
});
