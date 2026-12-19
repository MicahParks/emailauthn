import { readFile } from "node:fs/promises";

import type { Page } from "@playwright/test";

import { openPage, patchAnswer, securityEvents, toast, trackErrors } from "./pages";
import { expect, test, workspacePath, world } from "./world";

const LOG = "/dashboard/projects/:project/security";

async function exported(page: Page, format: RegExp): Promise<string> {
  await page.getByRole("button", { name: "Export" }).click();
  const download = page.waitForEvent("download");
  await page.getByRole("menuitem", { name: format }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^security-events-.+-\d{4}-\d{2}-\d{2}\.(csv|jsonl)$/);
  return readFile(await file.path(), "utf8");
}

test.describe("as a viewer", () => {
  test.use({ actor: "viewer" });

  test("the log lists the project's events, and a filter narrows it and stays in the address", async ({
    page,
  }) => {
    const errors = trackErrors(page);
    await openPage(page, workspacePath(LOG));
    await expect(securityEvents(page).nth(1)).toBeVisible();
    await expect(page.getByRole("button", { name: "Clear filters" })).toHaveCount(0);

    await page.getByRole("combobox", { name: "Event" }).click();
    await page.getByRole("option", { name: "Group created" }).click();
    await page.keyboard.press("Escape");
    await expect(page).toHaveURL(/types=group\.created/);
    await expect(securityEvents(page)).toHaveCount(1);
    await expect(securityEvents(page)).toContainText("Staff");
    await expect(securityEvents(page)).toContainText("owner@example.com");
    await expect(securityEvents(page)).toContainText("Dashboard");

    await page.reload();
    await expect(securityEvents(page)).toHaveCount(1);
    await page.getByRole("button", { name: "Clear filters" }).click();
    await expect(page).not.toHaveURL(/types=/);
    await expect(securityEvents(page).nth(1)).toBeVisible();
    expect(errors).toEqual([]);
  });

  test("an event opens with who did what from where, and narrows the log to its actor", async ({
    page,
  }) => {
    const errors = trackErrors(page);
    await openPage(page, workspacePath(`${LOG}?types=group.created`));
    await page.getByRole("button", { name: /^Group created.*open details$/ }).click();
    await expect(page).toHaveURL(/event=[0-9a-f-]{36}/);
    const drawer = page.locator("wa-drawer[open]");
    await expect(page.getByRole("heading", { name: "Group created" })).toBeVisible();
    await expect(drawer).toContainText("Succeeded");
    await expect(drawer).toContainText("group.created");
    await expect(drawer).toContainText("owner@example.com");
    await expect(drawer).toContainText(`projects/${world().workspace.project}/groups/`);
    await expect(drawer).toContainText("127.0.0.1");
    await expect(drawer).toContainText("Dashboard");

    await page.reload();
    await expect(drawer).toContainText("group.created");
    await drawer.getByRole("button", { name: "Filter the log by this actor" }).click();
    await expect(page).toHaveURL(/actor_id=[0-9a-f-]{36}/);
    await expect(page).not.toHaveURL(/event=/);
    await expect(page.getByRole("textbox", { name: "Actor ID" })).toHaveValue(/[0-9a-f-]{36}/);
    await expect(securityEvents(page)).toHaveCount(1);
    expect(errors).toEqual([]);
  });

  test("an event outside the filtered list still opens from its link, and an unknown one says so", async ({
    page,
  }) => {
    await openPage(page, workspacePath(`${LOG}?types=group.created`));
    await page.getByRole("button", { name: /open details$/ }).click();
    const id = new URL(page.url()).searchParams.get("event");
    await openPage(page, workspacePath(`${LOG}?types=session.revoked&event=${id}`));
    await expect(page.getByRole("heading", { name: "No events match" })).toBeVisible();
    await expect(page.locator("wa-drawer[open]")).toContainText("group.created");

    await openPage(page, workspacePath(`${LOG}?event=00000000-0000-7000-8000-000000000000`));
    await expect(page.getByRole("heading", { name: "Event not found" })).toBeVisible();
  });

  test("a filter the server would refuse is named at its field and left out", async ({ page }) => {
    const errors = trackErrors(page);
    await openPage(page, workspacePath(`${LOG}?actor_id=owner@example.com&range=custom`));
    await expect(
      page.getByRole("alert").filter({ hasText: "An actor ID is a UUID" }),
    ).toBeVisible();
    await expect(page.getByLabel("From")).toBeVisible();
    await expect(securityEvents(page).first()).toBeVisible();
    expect(errors).toEqual([]);
  });

  test("what is typed while a filter is applied is not undone by it", async ({ page }) => {
    await openPage(page, workspacePath(LOG));
    const field = page.getByRole("searchbox", { name: "Address" });
    await field.evaluate((inner) => {
      const input = (inner.getRootNode() as ShadowRoot).host as HTMLInputElement;
      const replaceState = history.replaceState.bind(history);
      history.replaceState = (...change) => {
        history.replaceState = replaceState;
        replaceState(...change);
        input.value = "ada@example.com";
        input.dispatchEvent(new InputEvent("input", { bubbles: true }));
      };
    });
    await field.fill("ada@");
    await expect(page).toHaveURL(/email=ada%40example\.com/);
    await expect(field).toHaveValue("ada@example.com");
  });

  test("the filtered log exports as CSV and as JSON lines", async ({ page }) => {
    const errors = trackErrors(page);
    await openPage(page, workspacePath(`${LOG}?types=group.created`));
    const csv = (await exported(page, /^CSV/)).trim().split("\n");
    expect(csv[0]).toMatch(/^id,project_id,type,outcome,/);
    expect(csv).toHaveLength(2);
    expect(csv[1]).toContain(",group.created,success,");
    await expect(toast(page, "Events exported as CSV.")).toBeVisible();

    const lines = (await exported(page, /^JSON lines/)).trim().split("\n");
    expect(lines).toHaveLength(1);
    expect(JSON.parse(lines[0])).toMatchObject({
      type: "EVENT_TYPE_GROUP_CREATED",
      target: { label: "Staff" },
    });
    expect(errors).toEqual([]);
  });
});

test.describe("as an instance admin", () => {
  test.use({ actor: "instance-admin" });

  test("each log says how long this instance keeps its events", async ({ page }) => {
    let retention: string | undefined;
    await patchAnswer(page, "InstanceService/GetInstance", (body) => ({
      instance: {
        ...body.instance,
        securityEventRetention: retention ?? body.instance.securityEventRetention,
      },
    }));
    await openPage(page, workspacePath(LOG));
    await expect(page.getByText("This instance keeps them for 365 days.")).toBeVisible();
    retention = `${90 * 86_400}s`;
    await openPage(page, "/dashboard/security");
    await expect(page.getByText("This instance keeps them for 90 days.")).toBeVisible();
  });

  test("the instance log switches between its Dashboard and Projects tabs", async ({ page }) => {
    const errors = trackErrors(page);
    await openPage(page, "/dashboard/security");
    await expect(page.getByRole("radio", { name: "Dashboard" })).toBeChecked();
    await expect(page.getByRole("columnheader", { name: "Project" })).toHaveCount(0);

    await page.getByRole("radio", { name: "Projects" }).click();
    await expect(page).toHaveURL(/scope=projects/);
    await expect(page.getByRole("columnheader", { name: "Project" })).toBeVisible();
    await page.getByRole("combobox", { name: "Event" }).click();
    await page.getByRole("option", { name: "Group created" }).click();
    await page.keyboard.press("Escape");
    await expect(securityEvents(page).filter({ hasText: "Staff" }).first()).toBeVisible();
    await expect(page.getByRole("textbox", { name: "User ID" })).toHaveCount(0);
    expect(errors).toEqual([]);
  });
});
