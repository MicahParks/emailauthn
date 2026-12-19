import {
  acceptInvitations,
  admin,
  bearerContext,
  dashboard,
  dashboardContext,
  signedInBrowserContext,
  signIn,
} from "./api";
import { uniqueEmail } from "./mail";
import { openDialog, openPage, staysOpenOnEscape, toast, trackErrors } from "./pages";
import { expect, test } from "./scratch";
import { memberRole } from "./world";

test("an access token is created read-only, shown once, used, and revoked", async ({
  browser,
  invite,
}) => {
  const email = uniqueEmail("tokens");
  await invite(email, "viewer");
  const context = await signedInBrowserContext(browser, email);
  const page = await context.newPage();
  const errors = trackErrors(page);

  await openPage(page, "/dashboard/account");
  const tokens = page.locator("wa-card").filter({ hasText: "A personal access token lets" });
  await expect(tokens.getByRole("heading", { name: "No access tokens" })).toBeVisible();

  await tokens.getByRole("button", { name: "New token" }).click();
  const dialog = openDialog(page);
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("CI");
  await dialog.getByRole("radio", { name: /^Read only/ }).click();
  await dialog.getByRole("combobox", { name: "Expires after" }).click();
  await dialog.getByRole("option", { name: "30 days" }).click();
  await dialog.getByRole("button", { name: "Create token" }).click();

  await expect(page.getByRole("heading", { name: "Token “CI” created" })).toBeVisible();
  const secret = (await dialog.locator("code").first().innerText()).trim();
  expect(secret).toMatch(/^ea_pat_/);
  await staysOpenOnEscape(page, dialog);
  await expect(dialog.locator("code").first()).toHaveText(secret);
  await dialog.getByRole("button", { name: "I have copied it" }).click();

  const row = tokens.getByRole("row").filter({ hasText: "CI" });
  await expect(row).toContainText("Read only");
  await expect(row).toContainText("ea_pat_");
  await expect(row).not.toContainText(secret);

  const api = await bearerContext(secret);
  const list = "/api/emailauthn.admin.v1.ProjectService/ListProjects";
  expect((await api.post(list, { data: {} })).status()).toBe(200);

  await row.getByRole("button", { name: "Revoke CI" }).click();
  await dialog.getByRole("button", { name: "Revoke token" }).click();
  await expect(toast(page, "Token revoked.")).toBeVisible();
  await expect(tokens.getByRole("heading", { name: "No access tokens" })).toBeVisible();
  expect((await api.post(list, { data: {} })).status()).toBe(401);
  await api.dispose();
  expect(errors).toEqual([]);
  await context.close();
});

test("a key made with an access token names the token", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  const email = uniqueEmail("tool");
  await admin(scratch.admin, "MemberService/CreateInvitation", {
    parent: scratch.name,
    invitation: { email, role: memberRole("developer") },
  });
  const account = await dashboardContext();
  await signIn(account, email);
  const accountName = await acceptInvitations(account);
  const { personalAccessToken: token } = await dashboard<{
    personalAccessToken: { name: string; secret: string };
  }>(account, "PersonalAccessTokenService/CreatePersonalAccessToken", {
    parent: accountName,
    personalAccessToken: { displayName: "Terraform" },
  });
  const tool = await bearerContext(token.secret);
  await admin(tool, "ApiKeyService/CreateApiKey", {
    parent: scratch.name,
    apiKey: { displayName: "Provisioned", kind: "API_KEY_KIND_SECRET" },
  });
  await tool.dispose();
  await admin(account, "PersonalAccessTokenService/DeletePersonalAccessToken", {
    name: token.name,
  });
  await account.dispose();

  await openPage(page, scratch.path("/keys"));
  await expect(page.getByRole("row").filter({ hasText: "Provisioned" })).toContainText(
    "Access token: Terraform",
  );
  expect(errors).toEqual([]);
});
