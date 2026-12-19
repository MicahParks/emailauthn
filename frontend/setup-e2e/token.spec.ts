import { expect, test } from "@playwright/test";

import {
  clickContinue,
  link,
  openWithAnotherRunsLink,
  openWithoutLink,
  pick,
  proceed,
  start,
  title,
  TOKEN,
} from "./steps";

const API = /\/api\/emailauthn\.setup\.v1\.SetupService\//;
const GET_SETUP = "/api/emailauthn.setup.v1.SetupService/GetSetup";

test("the link opens setup, leaves the address bar, and holds through a reload", async ({
  page,
}) => {
  await page.goto(link());
  await expect(title(page, "license")).toBeVisible();
  await expect(page).toHaveURL(/\/setup\/license$/);
  expect(await page.evaluate(() => document.cookie)).toBe("");
  expect(await page.evaluate(() => localStorage.length)).toBe(0);

  await page.reload();
  await expect(title(page, "license")).toBeVisible();
  await page.goto("/setup");
  await expect(title(page, "license")).toBeVisible();

  await page.goBack();
  await page.goBack();
  expect(page.url()).not.toContain(TOKEN);
});

test("the link to a step keeps the rest of its address", async ({ page }) => {
  await page.goto(`/setup/license?from=docs&token=${TOKEN}`);
  await expect(title(page, "license")).toBeVisible();
  await expect(page).toHaveURL(/\/setup\/license\?from=docs$/);
});

test("setup opened without its link asks for the link, and is told nothing", async ({ page }) => {
  const answers: number[] = [];
  page.on("response", (response) => {
    if (API.test(response.url())) answers.push(response.status());
  });
  await openWithoutLink(page);
  await expect(page.getByText("Open that link in this browser.")).toBeVisible();
  await expect(page.getByRole("radio")).toHaveCount(0);
  expect(answers).toEqual([401]);

  await page.goto(link());
  await expect(title(page, "license")).toBeVisible();
});

test("another run's link is refused, and this run's link then opens setup", async ({ page }) => {
  await openWithAnotherRunsLink(page);
  await expect(page).toHaveURL(/\/setup$/);
  await expect(page.getByText("Open the link it printed this time, in this tab")).toBeVisible();

  await page.goto(link());
  await expect(title(page, "license")).toBeVisible();
});

test("a step refused for its token says to open the new link, and the answers stay", async ({
  page,
}) => {
  await start(page);
  await pick(page, "Community");
  await proceed(page, "mode");
  await pick(page, "Local mode");
  await page.route(API, async (route) => {
    const headers = { ...route.request().headers(), authorization: "Bearer an-earlier-runs-token" };
    await route.continue({ headers });
  });
  await clickContinue(page);
  await expect(page.getByRole("alert")).toHaveText(
    "Setup was started again, and each run has its own link. Open the link it printed this time, in this tab: the page keeps your answers, and asks again only for the secrets you entered.",
  );
  await expect(title(page, "mode")).toBeVisible();

  await page.unrouteAll();
  await page.goto(link());
  await expect(title(page, "mode")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Local mode/ })).toBeChecked();
  await proceed(page, "review");
});

test("the API and the MCP server answer only the token", async ({ request }) => {
  const tools = { jsonrpc: "2.0", id: 1, method: "tools/list", params: {} };
  const mcp = {
    Accept: "application/json, text/event-stream",
    "MCP-Protocol-Version": "2025-06-18",
  };
  const bearer = { Authorization: `Bearer ${TOKEN}` };

  expect((await request.post(GET_SETUP, { data: {} })).status()).toBe(401);
  expect((await request.post(`${GET_SETUP}?token=${TOKEN}`, { data: {} })).status()).toBe(401);
  expect((await request.post(GET_SETUP, { data: {}, headers: bearer })).status()).toBe(200);

  const refused = await request.post("/mcp", { data: tools, headers: mcp });
  expect(refused.status()).toBe(401);
  expect(await refused.text()).toContain("claude mcp add");
  const listed = await request.post("/mcp", { data: tools, headers: { ...mcp, ...bearer } });
  expect(listed.status()).toBe(200);
  expect(await listed.text()).toContain("build_files");
});
