import type { Locator, Page } from "@playwright/test";

import { openDialog, patchAnswer, sidewaysScroll } from "./pages";
import { expect, test } from "./world";

const LOCAL_BADGE = "Local mode: no license set";
const NEEDED_OUTSIDE_LOCAL_MODE = "Once this instance leaves local mode it needs one";

type License = {
  state: string;
  license?: { licensee: string; updateEndTime?: string };
  trialStartTime?: string;
  trialEndTime?: string;
  releaseTime?: string;
};

async function licensed(page: Page, describe: () => License): Promise<void> {
  await patchAnswer(page, "InstanceService/GetInstance", (body) => {
    body.instance.license = describe();
    return body;
  });
}

const badge = (page: Page, name: string | RegExp) => page.getByRole("button", { name });
const section = (page: Page) =>
  page
    .locator("wa-card")
    .filter({ has: page.getByRole("heading", { name: "License", exact: true }) });

async function readOnly(panel: Locator): Promise<void> {
  await expect(panel.getByRole("heading", { name: "Set by environment variables" })).toBeVisible();
  await expect(panel.getByText("a change takes effect at the next restart")).toBeVisible();
  for (const variable of [
    "EMAILAUTHN_LICENSE_FREE",
    "EMAILAUTHN_LICENSE_TRIAL_START",
    "EMAILAUTHN_LICENSE_KEY",
  ]) {
    await expect(panel.getByText(variable, { exact: true }).first()).toBeVisible();
  }
  await expect(panel.getByRole("textbox")).toHaveCount(0);
  await expect(panel.getByRole("radio")).toHaveCount(0);
  await expect(panel.getByRole("button", { name: /Choose|Install/ })).toHaveCount(0);
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test.describe("as a member", () => {
  test.use({ actor: "owner" });

  test("the dev instance's badge opens the Community license, read-only", async ({ page }) => {
    await page.goto("/dashboard/account");
    await badge(page, "License: Community").click();
    await expect(
      openDialog(page).getByRole("heading", { name: "Hypoxia Community License 1.0.0" }),
    ).toBeVisible();
    await expect(openDialog(page).getByText("EMAILAUTHN_LICENSE_FREE=community")).toBeVisible();
    await readOnly(openDialog(page));
    await openDialog(page)
      .getByRole("button", { name: "Read the Hypoxia Community License 1.0.0" })
      .click();
    await expect(page.getByText("providing to others any product that competes")).toBeVisible();
  });

  test("with no license chosen the badge names local mode without a warning, and says when a license is needed", async ({
    page,
  }) => {
    await licensed(page, () => ({ state: "LICENSE_STATE_UNLICENSED" }));
    await page.goto("/dashboard/account");
    await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
    await expect(page.locator("wa-button").filter({ hasText: LOCAL_BADGE })).toHaveAttribute(
      "variant",
      "neutral",
    );
    await expect(page.getByRole("button", { name: "Choose a license" })).toHaveCount(0);
    await page.setViewportSize({ width: 320, height: 900 });
    const overflow = await sidewaysScroll(page);
    expect(overflow, "the badge scrolls the page sideways at 320 px").toBeLessThanOrEqual(0);
    await page.setViewportSize({ width: 1280, height: 900 });

    await badge(page, `License: ${LOCAL_BADGE}`).click();
    await expect(
      openDialog(page).getByRole("heading", { name: "No license chosen" }),
    ).toBeVisible();
    await expect(openDialog(page).getByText(NEEDED_OUTSIDE_LOCAL_MODE)).toBeVisible();
    await expect(
      openDialog(page).getByText("To choose one then, set EMAILAUTHN_LICENSE_FREE"),
    ).toBeVisible();
    await expect(openDialog(page).getByText("No license variable is set.")).toBeVisible();
    for (const name of ["Hypoxia Community License 1.0.0", "PolyForm Free Trial License 1.0.0"]) {
      await expect(openDialog(page).getByRole("heading", { name })).toBeVisible();
    }
    await readOnly(openDialog(page));
  });

  test("Free Trial shows its last day, then says it ended", async ({ page }) => {
    let license: License = {
      state: "LICENSE_STATE_FREE_TRIAL",
      trialStartTime: "2026-11-19T00:00:00Z",
      trialEndTime: "2026-12-20T00:00:00Z",
    };
    await licensed(page, () => license);
    await page.goto("/dashboard/account");
    await badge(page, "License: Free Trial until Dec 19").click();
    await expect(openDialog(page).getByText("EMAILAUTHN_LICENSE_FREE=free-trial")).toBeVisible();
    await expect(
      openDialog(page).getByText("EMAILAUTHN_LICENSE_TRIAL_START=2026-11-19"),
    ).toBeVisible();

    license = { ...license, state: "LICENSE_STATE_FREE_TRIAL_ENDED" };
    await page.reload();
    await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
    await badge(page, "License: Free Trial ended").click();
    await expect(openDialog(page).getByText("Set another license.")).toBeVisible();
    await readOnly(openDialog(page));
  });

  test("a revoked key says so and names its variable", async ({ page }) => {
    await licensed(page, () => ({
      state: "LICENSE_STATE_REVOKED",
      license: { licensee: "Refunded Corp", updateEndTime: "2027-11-19T00:00:00Z" },
    }));
    await page.goto("/dashboard/account");
    await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
    await badge(page, "License: License key revoked").click();
    await expect(
      openDialog(page).getByText("revoked the license key for Refunded Corp"),
    ).toBeVisible();
    await expect(openDialog(page).getByText("holds the revoked key.")).toBeVisible();
    await readOnly(openDialog(page));
  });

  test("a key whose updates ended is a reminder", async ({ page }) => {
    await licensed(page, () => ({
      state: "LICENSE_STATE_UPDATES_ENDED",
      license: { licensee: "Example Corp", updateEndTime: "2027-11-19T00:00:00Z" },
      releaseTime: "2027-12-02T15:00:00Z",
    }));
    await page.goto("/dashboard/account");
    await badge(page, "License: Updates ended Nov 19, 2027").click();
    await expect(
      openDialog(page).getByText("Set a renewed key, or run a version released before"),
    ).toBeVisible();
    await readOnly(openDialog(page));
  });
});

test.describe("as an instance admin", () => {
  test.use({ actor: "instance-admin" });

  test("the Instance page shows the dev instance's license, read-only", async ({ page }) => {
    await page.goto("/dashboard/instance");
    await expect(
      page.getByRole("heading", { name: "Hypoxia Community License 1.0.0" }),
    ).toBeVisible();
    await expect(page.getByText("EMAILAUTHN_LICENSE_FREE=community")).toBeVisible();
    await readOnly(section(page));
  });

  test("with no license chosen the Projects page still opens, and the Instance page says when one is needed", async ({
    page,
  }) => {
    await licensed(page, () => ({ state: "LICENSE_STATE_UNLICENSED" }));
    await page.goto("/dashboard");
    await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
    await expect(badge(page, `License: ${LOCAL_BADGE}`)).toBeVisible();
    await page.goto("/dashboard/instance");
    await expect(section(page).getByRole("heading", { name: "No license chosen" })).toBeVisible();
    await expect(section(page).getByText(NEEDED_OUTSIDE_LOCAL_MODE)).toBeVisible();
    await readOnly(section(page));
  });

  test("the Instance page names the licensee, and a covering key has no badge", async ({
    page,
  }) => {
    await licensed(page, () => ({
      state: "LICENSE_STATE_LICENSED",
      license: { licensee: "Example Corp", updateEndTime: "2027-11-19T00:00:00Z" },
    }));
    await page.goto("/dashboard/instance");
    await expect(
      page.getByRole("heading", { name: "Hypoxia Commercial License 1.0.0" }),
    ).toBeVisible();
    await expect(page.getByText("Example Corp").first()).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Read the Hypoxia Builds License 1.0.0" }),
    ).toBeVisible();
    await expect(page.getByText("EMAILAUTHN_LICENSE_KEY sets this license.")).toBeVisible();
    await expect(page.getByRole("button", { name: /^License:/ })).toHaveCount(0);
    await readOnly(section(page));
  });
});
