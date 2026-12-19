import { type Page, expect, test } from "@playwright/test";

import { MockInstance, events, open, rightCode, signIn, storageKey } from "./mock.js";

let mock: MockInstance;

test.beforeEach(async ({ context }) => {
  mock = await MockInstance.attach(context);
});

const trigger = (page: Page) => page.getByRole("button", { name: "Account menu: ada@example.com" });
const item = (page: Page, name: string) => page.getByRole("menuitem", { name });

test.describe("the user button", () => {
  test("shows its signed-out slot until someone signs in", async ({ page }) => {
    await open(page);
    await expect(page.getByText("Signed out", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: /Account menu/ })).toHaveCount(0);
    await signIn(page);
    await expect(trigger(page)).toHaveAttribute("aria-expanded", "false");
    await expect(trigger(page)).toHaveAttribute("aria-haspopup", "menu");
    await expect(trigger(page)).toHaveText("ada@example.com");
    await expect(trigger(page).locator("[part=avatar]")).toHaveAttribute("data-initial", "a");
    await expect(page.getByText("Signed out", { exact: true })).toBeHidden();
  });

  test("is a menu button by keyboard: arrows, Home, End, Escape", async ({ page }) => {
    await open(page, { menu: "1" });
    await signIn(page);
    await trigger(page).focus();
    await page.keyboard.press("Enter");
    await expect(trigger(page)).toHaveAttribute("aria-expanded", "true");
    await expect(page.getByRole("menu", { name: "Account menu" })).toBeVisible();
    await expect(item(page, "Account")).toBeFocused();

    await page.keyboard.press("ArrowDown");
    await expect(item(page, "Billing")).toBeFocused();
    await page.keyboard.press("ArrowDown");
    await expect(item(page, "Sign out")).toBeFocused();
    await page.keyboard.press("ArrowDown");
    await expect(item(page, "Account")).toBeFocused();
    await page.keyboard.press("ArrowUp");
    await expect(item(page, "Sign out")).toBeFocused();
    await page.keyboard.press("Home");
    await expect(item(page, "Account")).toBeFocused();
    await page.keyboard.press("End");
    await expect(item(page, "Sign out")).toBeFocused();

    await page.keyboard.press("Escape");
    await expect(page.getByRole("menu")).toBeHidden();
    await expect(trigger(page)).toBeFocused();
    await expect(trigger(page)).toHaveAttribute("aria-expanded", "false");

    await page.keyboard.press("ArrowUp");
    await expect(item(page, "Sign out")).toBeFocused();
  });

  test("closes when the pointer or the focus goes elsewhere, and when an item is chosen", async ({ page }) => {
    await open(page, { menu: "1" });
    await signIn(page);
    await trigger(page).click();
    await expect(page.getByRole("menu")).toBeVisible();
    await page.locator("#events").click();
    await expect(page.getByRole("menu")).toBeHidden();

    await trigger(page).click();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("menu")).toBeHidden();

    await trigger(page).click();
    await item(page, "Billing").click();
    await expect(page.getByRole("menu")).toBeHidden();

    await trigger(page).click();
    await trigger(page).click();
    await expect(page.getByRole("menu")).toBeHidden();
  });

  test("signs out: the session is revoked, the storage emptied, the page told", async ({ page }) => {
    await open(page);
    await signIn(page);
    const refreshToken = mock.fake.refreshToken;
    await trigger(page).click();
    await item(page, "Sign out").click();

    await expect(page.getByText("Signed out", { exact: true })).toBeVisible();
    await expect(page.getByLabel("Email address")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    await expect.poll(() => mock.requests("RevokeSession")).toEqual([{ refreshToken }]);
    expect(await page.evaluate((key) => localStorage.getItem(key), storageKey)).toBeNull();
    expect(await events(page)).toContain("emailauthn-sign-out null");
  });

  test("signs out here even when the instance cannot be told", async ({ page }) => {
    await open(page);
    await signIn(page);
    mock.fail("RevokeSession", "offline");
    await trigger(page).click();
    await item(page, "Sign out").click();
    await expect(page.getByLabel("Email address")).toBeVisible();
    expect(await page.evaluate(() => localStorage.length)).toBe(0);
  });

  test("goes where after-sign-out-url says", async ({ page }) => {
    await open(page, { "after-sign-out-url": "/?show=sign-in&layout=page" });
    await signIn(page);
    await trigger(page).click();
    await item(page, "Sign out").click();
    await page.waitForURL("/?show=sign-in&layout=page");
    await expect(page.getByRole("heading", { name: "Sign in", level: 1 })).toBeVisible();
  });

  test("speaks its locale and opens where its placement says", async ({ page }) => {
    await open(page, { locale: "fr" });
    await page.getByRole("textbox").fill("ada@example.com");
    await page.getByRole("textbox").press("Enter");
    await page.getByLabel("Code de connexion").fill(rightCode);
    const button = page.getByRole("button", { name: "Menu du compte : ada@example.com" });
    await button.click();
    await expect(page.getByRole("menuitem", { name: "Se déconnecter" })).toBeVisible();

    const below = await page.getByRole("menu").boundingBox();
    const anchor = await button.boundingBox();
    expect(below!.y).toBeGreaterThan(anchor!.y + anchor!.height - 1);
    await page.keyboard.press("Escape");
    await page.locator("emailauthn-user-button").evaluate((element) => element.setAttribute("placement", "top-start"));
    await button.click();
    const above = await page.getByRole("menu").boundingBox();
    expect(above!.y + above!.height).toBeLessThan(anchor!.y + 1);
  });
});

test.describe("the user profile", () => {
  test("shows the account of whoever is signed in, and signs out", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    await signIn(page);
    await expect(page.getByRole("heading", { name: "Account", level: 2 })).toBeVisible();
    const email = page.getByRole("region", { name: "Email addresses" });
    await expect(email).toContainText("ada@example.com");
    await expect(email).toContainText("Verified");

    const devices = page.getByRole("region", { name: "Devices" });
    await expect(devices.getByRole("listitem")).toHaveCount(2);
    await expect(devices.getByRole("listitem").first()).toContainText("This device");
    await devices.getByRole("button", { name: "Sign out", exact: true }).click();
    await expect(page.getByLabel("Email address")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    await expect.poll(() => mock.requests("RevokeSession").length).toBe(1);
  });

  test("shows the sections it is told to, in that order, and its page layout", async ({ page }) => {
    await open(page);
    await signIn(page);
    const profile = page.locator("emailauthn-user-profile");
    await expect(profile.getByRole("heading", { level: 3 })).toHaveText(["Email addresses", "Devices"]);
    await profile.evaluate((element) => element.setAttribute("sections", "session email unknown"));
    await expect(profile.getByRole("heading", { level: 3 })).toHaveText(["This device", "Email addresses"]);
    await profile.evaluate((element) => element.setAttribute("sections", "email"));
    await expect(profile.getByRole("heading", { level: 3 })).toHaveText(["Email addresses"]);
    await profile.evaluate((element) => element.setAttribute("layout", "page"));
    await expect(profile.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  });
});

test.describe("several tabs", () => {
  test("a sign-in and a sign-out in one tab reach the other", async ({ page, context }) => {
    await open(page);
    const other = await context.newPage();
    await open(other);
    await expect(other.getByLabel("Email address")).toBeVisible();

    await signIn(page);
    await expect(other.getByRole("heading", { name: "You're signed in" })).toBeVisible();
    await expect(trigger(other)).toBeVisible();
    expect(mock.requests("RefreshSession")).toEqual([]);

    await trigger(other).click();
    await item(other, "Sign out").click();
    await expect(page.getByLabel("Email address")).toBeVisible();
    await expect(page.getByText("Signed out", { exact: true })).toBeVisible();
    await expect.poll(() => mock.requests("RevokeSession").length).toBe(1);
  });

  test("tabs that open together take turns, and none presents a token twice", async ({ page, context }) => {
    await open(page);
    await signIn(page);
    const tabs = await Promise.all([context.newPage(), context.newPage(), context.newPage()]);
    await Promise.all(tabs.map((tab) => open(tab)));
    for (const tab of tabs) await expect(tab.getByRole("heading", { name: "You're signed in" })).toBeVisible();

    const presented = mock.requests("RefreshSession").map((request) => request["refreshToken"]);
    expect(new Set(presented).size).toBe(presented.length);
    expect(presented.length).toBeLessThanOrEqual(tabs.length);
    expect(mock.fake.revoked).toBe(false);
    expect(await page.evaluate((key) => localStorage.getItem(key), storageKey)).toBe(mock.fake.refreshToken);
  });
});
