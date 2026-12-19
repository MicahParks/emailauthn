import { admin } from "./api";
import { changedElsewhere, reload } from "./changed";
import {
  addTo,
  flip,
  holdCalls,
  openDialog,
  openPage,
  toast,
  trackErrors,
  uploadLogo,
} from "./pages";
import { expect, test } from "./scratch";
import { workspacePath } from "./world";

test("a confidential client is created, gains and loses a secret, and is restricted to a group", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await admin(scratch.admin, "ProjectGroupService/CreateProjectGroup", {
    parent: scratch.name,
    group: { displayName: "Staff" },
  });
  await openPage(page, scratch.path("/oidc"));
  await page.getByRole("button", { name: "New client" }).first().click();
  const dialog = openDialog(page);
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("Grafana");
  await dialog
    .getByRole("textbox", { name: "Add a redirect URI" })
    .fill("https://grafana.example.com/login");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await dialog.getByRole("button", { name: "Create client" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Grafana" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your client secret" })).toBeVisible();
  const first = (await dialog.locator("code").first().innerText()).trim();
  expect(first).toMatch(/^ea_cs_/);
  await dialog.getByRole("button", { name: "I have copied it" }).click();

  const secrets = page.getByRole("table", { name: "Client secrets" }).locator("tbody tr");
  await expect(secrets).toHaveCount(1);
  await expect(secrets).toContainText(`ea_cs_…${first.slice(-4)}`);
  await expect(secrets.getByRole("button", { name: /^Delete/ })).toHaveCount(0);

  await page.getByRole("button", { name: "New secret" }).click();
  await expect(page.getByRole("heading", { name: "Your new client secret" })).toBeVisible();
  const second = (await dialog.locator("code").first().innerText()).trim();
  expect(second).not.toBe(first);
  await dialog.getByRole("button", { name: "I have copied it" }).click();
  await expect(secrets).toHaveCount(2);
  await expect(page.getByRole("button", { name: "New secret" })).toBeDisabled();

  await page
    .getByRole("button", { name: `Delete the secret ending in ${first.slice(-4)}` })
    .click();
  await dialog.getByRole("button", { name: "Delete secret" }).click();
  await expect(toast(page, "Secret deleted.")).toBeVisible();
  await expect(secrets).toHaveCount(1);
  await expect(secrets).toContainText(`ea_cs_…${second.slice(-4)}`);

  await page.getByRole("combobox", { name: "Allowed groups" }).click();
  await page.getByRole("option", { name: "Staff" }).click();
  await page.keyboard.press("Escape");
  const always = page.getByRole("switch", { name: "Always ask the user to sign in" });
  const introspect = page.getByRole("switch", { name: "May introspect tokens" });
  await expect(always).toBeEnabled();
  await flip(page, "Always ask the user to sign in");
  await expect(always).toBeChecked();
  await expect(always).toBeEnabled();
  await flip(page, "May introspect tokens");
  await expect(introspect).toBeChecked();
  await expect(introspect).toBeEnabled();
  await addTo(page, "Add a post-logout redirect URI", "https://grafana.example.com/bye");
  await expect(page.getByText("https://grafana.example.com/bye")).toBeVisible();

  await uploadLogo(page.locator("wa-file-input"));
  await expect(toast(page, "Logo saved.")).toBeVisible();
  await expect(page.getByRole("img", { name: "Grafana logo" })).toBeVisible();

  await page.reload();
  await expect(page.getByRole("switch", { name: "May introspect tokens" })).toBeChecked();
  await openPage(page, scratch.path("/oidc"));
  const row = page.getByRole("row").filter({ hasText: "Grafana" });
  await expect(row).toContainText("Users in 1 group");

  await row.getByRole("link", { name: "Grafana" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await dialog.getByRole("button", { name: "Delete client" }).click();
  await expect(toast(page, "Grafana deleted.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No clients yet" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("a client is created once however often Enter is pressed, and its secret is shown once", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/oidc"));
  const creating = await holdCalls(page, "OidcClientService/CreateOidcClient");
  await page.getByRole("button", { name: "New client" }).first().click();
  const dialog = openDialog(page);
  const name = dialog.getByRole("textbox", { name: /^Name/ });
  await name.fill("Grafana");
  await name.press("Enter");
  await expect(dialog.getByRole("button", { name: "Create client" })).toHaveAttribute(
    "aria-busy",
    "true",
  );
  await name.press("Enter");
  creating.release();

  await expect(page.getByRole("heading", { name: "Your client secret" })).toBeVisible();
  expect(creating.count()).toBe(1);
  const secret = (await dialog.locator("code").first().innerText()).trim();
  expect(secret).toMatch(/^ea_cs_/);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(secret);
  await page.reload();
  await expect(page.getByRole("table", { name: "Client secrets" })).toBeVisible();
  await expect(dialog).toHaveCount(0);

  await openPage(page, scratch.path("/oidc"));
  await expect(page.getByRole("link", { name: "Grafana" })).toHaveCount(1);
  expect(errors).toEqual([]);
});

test("a redirect URI typed but not added keeps a new client's dialog open and says so at its field", async ({
  page,
  scratch,
}) => {
  await openPage(page, scratch.path("/oidc"));
  await page.getByRole("button", { name: "New client" }).first().click();
  const dialog = openDialog(page);
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("Grafana");
  const uri = dialog.getByRole("textbox", { name: "Add a redirect URI" });
  await uri.fill("https://grafana.example.com/login");
  await dialog.getByRole("button", { name: "Create client" }).click();
  await expect(uri).toBeFocused();
  await expect(uri).toHaveValue("https://grafana.example.com/login");
  const refusal = dialog.getByRole("alert");
  await expect(refusal).toHaveText("Add this redirect URI, or clear it, then create the client.");
  await uri.press("End");
  await uri.press("Backspace");
  await expect(refusal).toHaveCount(0);
  await dialog.getByRole("button", { name: "Create client" }).click();
  await expect(refusal).toBeVisible();

  await dialog.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "New client" }).first().click();
  await expect(uri).toHaveValue("");
  await expect(refusal).toHaveCount(0);
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("Grafana");
  await uri.fill("https://grafana.example.com/login");
  await uri.press("Enter");
  await expect(uri).toHaveValue("");
  await dialog.getByRole("button", { name: "Create client" }).click();
  await dialog.getByRole("button", { name: "I have copied it" }).click();
  await expect(
    page.getByRole("button", { name: "Remove https://grafana.example.com/login" }),
  ).toBeVisible();
});

test("a change of access the server refuses shows what the client still has", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await admin(scratch.admin, "ProjectGroupService/CreateProjectGroup", {
    parent: scratch.name,
    group: { displayName: "Staff" },
  });
  const { oidcClient } = await admin<{ oidcClient: { name: string } }>(
    scratch.admin,
    "OidcClientService/CreateOidcClient",
    {
      parent: scratch.name,
      oidcClient: { displayName: "Grafana", kind: "OIDC_CLIENT_KIND_CONFIDENTIAL" },
    },
  );
  const renameElsewhere = (displayName: string) =>
    admin(scratch.admin, "OidcClientService/UpdateOidcClient", {
      oidcClient: { name: oidcClient.name, displayName },
      updateMask: "displayName",
    });
  await openPage(page, scratch.path("/oidc"));
  await page.getByRole("link", { name: "Grafana" }).click();
  const always = page.getByRole("switch", { name: "Always ask the user to sign in" });
  const notice = changedElsewhere(page, "This client");
  await expect(always).not.toBeChecked();

  await renameElsewhere("Grafana 2");
  await flip(page, "Always ask the user to sign in");
  await expect(notice).toBeVisible();
  await expect(always).not.toBeChecked();
  await reload(notice);

  await renameElsewhere("Grafana 3");
  const groups = page.getByRole("combobox", { name: "Allowed groups" });
  await groups.click();
  await page.getByRole("option", { name: "Staff" }).click();
  await expect(notice).toBeVisible();
  await page.keyboard.press("Escape");
  await groups.click();
  await expect(page.getByRole("option", { name: "Staff" })).toHaveAttribute(
    "aria-selected",
    "false",
  );
  expect(errors).toEqual([]);
});

test.describe("as a viewer", () => {
  test.use({ actor: "viewer" });

  test("a client is read, not changed", async ({ page }) => {
    await openPage(page, workspacePath("/dashboard/projects/:project/oidc"));
    await page.getByRole("link", { name: "Acme Web" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Acme Web" })).toBeVisible();
    await expect(page.getByRole("table", { name: "Client secrets" })).toBeVisible();
    await expect(page.getByRole("button", { name: "New secret" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Rename" })).toHaveCount(0);
    await expect(
      page.getByRole("switch", { name: "Always ask the user to sign in" }),
    ).toBeDisabled();
  });

  test("a public client has no secrets, and a client that does not exist says so", async ({
    page,
  }) => {
    await openPage(page, workspacePath("/dashboard/projects/:project/oidc"));
    await page.getByRole("link", { name: "Acme iOS" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Acme iOS" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Client secrets" })).toHaveCount(0);
    await expect(page.getByRole("switch", { name: "May introspect tokens" })).toHaveCount(0);

    await page.goto(
      workspacePath("/dashboard/projects/:project/oidc/00000000-0000-7000-8000-000000000000"),
    );
    await expect(page.getByRole("heading", { name: "Client not found" })).toBeVisible();
  });
});
