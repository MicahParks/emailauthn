import { expect, type Page } from "@playwright/test";

import { admin, update } from "./api";
import { startProvider, type Provider } from "./oidc-provider";
import { accessibilityFailures, flip, openDialog, openPage, toast, trackErrors } from "./pages";
import { test, type Scratch } from "./scratch";

async function addOidcProvider(page: Page, scratch: Scratch, provider: Provider) {
  await openPage(page, scratch.path("/social-providers"));
  await page.getByRole("button", { name: "Add provider" }).first().click();
  const dialog = openDialog(page);
  await dialog.getByRole("combobox", { name: "Provider" }).click();
  await dialog.getByRole("option", { name: "OpenID Connect" }).click();
  await dialog.getByRole("textbox", { name: /^ID/ }).fill("acme");
  await expect(dialog.getByText(`${scratch.issuer}/social/acme/callback`)).toBeVisible();
  await dialog.getByRole("textbox", { name: "Client ID" }).fill(provider.clientId);
  await dialog.getByLabel("Client secret").fill(provider.clientSecret);
  await dialog.getByRole("textbox", { name: "Issuer" }).fill(provider.issuer);
  await dialog.getByRole("textbox", { name: "Button label" }).fill("Acme SSO");
  await dialog.getByRole("button", { name: "Add provider" }).click();
  await expect(toast(page, "Acme SSO added, switched off.")).toBeVisible();
  return page.getByRole("row").filter({ hasText: "Acme SSO" });
}

test("a provider is added switched off, tested against the provider, and shows what it sent", async ({
  page,
  scratch,
}) => {
  const provider = await startProvider();
  try {
    const errors = trackErrors(page);
    const row = await addOidcProvider(page, scratch, provider);
    await expect(row).toContainText(`${scratch.issuer}/social/acme/callback`);
    await expect(row.getByRole("switch", { name: /Acme SSO/ })).not.toBeChecked();

    provider.answer({
      claims: {
        sub: "acme-user-1",
        email: "ada@example.com",
        email_verified: true,
        groups: ["staff"],
      },
    });
    await row.getByRole("button", { name: "Test" }).click();
    await expect(page).toHaveURL(/social-providers\?test=/);
    const result = page.locator("wa-card").filter({ hasText: "Test result: Acme SSO" });
    await expect(result).toContainText("Acme SSO answered.");
    await expect(result).toContainText("A real sign-in with this account would go through.");
    await expect(result).toContainText("acme-user-1");
    await expect(result).toContainText("ada@example.com");
    await expect(result).toContainText("Verified by the provider");
    await expect(result).toContainText('"staff"');

    provider.answer({ claims: { sub: "acme-user-2", email: "grace@example.com" } });
    await result.getByRole("button", { name: "Test again" }).click();
    await expect(result).toContainText("acme-user-2");
    await expect(result).toContainText("Not verified");
    await expect(result).toContainText("A real sign-in would ask this user for a code");

    provider.answer({ error: "access_denied" });
    await result.getByRole("button", { name: "Test again" }).click();
    await expect(result).toContainText("Acme SSO refused the sign-in.");
    await expect(result).toContainText("access_denied");

    await result.getByRole("button", { name: "Dismiss" }).click();
    await expect(page).not.toHaveURL(/test=/);
    await expect(result).toHaveCount(0);
    expect(errors).toEqual([]);
  } finally {
    await provider.close();
  }
});

test("a test result that is gone says so", async ({ page, scratch }) => {
  await openPage(
    page,
    scratch.path(
      `/social-providers?test=${scratch.name}/socialProviders/acme/tests/00000000-0000-7000-8000-000000000000`,
    ),
  );
  await expect(page.getByText("This test result is gone.")).toBeVisible();
});

test("the only way to sign in is neither switched off nor deleted, and a provider is edited and deleted", async ({
  page,
  scratch,
}) => {
  const provider = await startProvider();
  try {
    const errors = trackErrors(page);
    const row = await addOidcProvider(page, scratch, provider);

    await flip(row, /Acme SSO/);
    await expect(toast(page, "Acme SSO is on.")).toBeVisible();
    await update(scratch, "signInPolicy", { emailEnabled: false });

    await flip(row, /Acme SSO/);
    const refusal = page.getByRole("alert").filter({ hasText: "Acme SSO stays on." });
    await expect(refusal).toContainText("It is the only way to sign in to this project.");
    await expect(row.getByRole("switch", { name: /Acme SSO/ })).toBeChecked();

    await row.getByRole("button", { name: "More actions for Acme SSO" }).click();
    await page.getByRole("menuitem", { name: "Delete" }).click();
    const deleting = openDialog(page);
    await expect(page.getByRole("heading", { name: "Delete Acme SSO?" })).toBeVisible();
    await deleting.getByRole("button", { name: "Delete provider" }).click();
    await expect(deleting).toContainText("Acme SSO cannot be deleted yet.");
    await expect(deleting.getByRole("link", { name: "Sign-in methods" })).toBeVisible();
    await expect(deleting.getByRole("button", { name: "Delete provider" })).toHaveCount(0);
    await deleting.getByRole("button", { name: "Close" }).last().click();

    await update(scratch, "signInPolicy", { emailEnabled: true });
    await row.getByRole("button", { name: "Edit" }).click();
    const editing = openDialog(page);
    await expect(page.getByRole("heading", { name: "Edit Acme SSO" })).toBeVisible();
    await expect(editing.getByRole("combobox", { name: "Provider" })).toHaveCount(0);
    await editing.getByRole("textbox", { name: "Button label" }).fill("Acme");
    await flip(page, "New users may sign up with it");
    await editing.getByRole("button", { name: "Save" }).click();
    await expect(toast(page, "Provider saved.")).toBeVisible();
    const renamed = page.getByRole("row").filter({ hasText: "acme" });
    await expect(renamed).toContainText("Acme");

    await renamed.getByRole("button", { name: "More actions for Acme" }).click();
    await page.getByRole("menuitem", { name: "Delete" }).click();
    await openDialog(page).getByRole("button", { name: "Delete provider" }).click();
    await expect(toast(page, "Provider deleted.")).toBeVisible();
    await expect(page.getByRole("heading", { name: "No social providers yet" })).toBeVisible();
    expect(errors).toEqual([]);
  } finally {
    await provider.close();
  }
});

test("a provider moved to another issuer needs its client secret again", async ({
  page,
  scratch,
}) => {
  const provider = await startProvider();
  const other = await startProvider();
  try {
    const errors = trackErrors(page);
    const issuer = async () => {
      const { socialProvider } = await admin<{ socialProvider: { oidc: { issuer: string } } }>(
        scratch.admin,
        "SocialProviderService/GetSocialProvider",
        { name: `${scratch.name}/socialProviders/acme` },
      );
      return socialProvider.oidc.issuer;
    };
    const row = await addOidcProvider(page, scratch, provider);
    await row.getByRole("button", { name: "Edit" }).click();
    const dialog = openDialog(page);
    const secret = dialog.getByRole("textbox", { name: /^Client secret/ });
    const kept = dialog.getByText("Leave this blank to keep it.");
    const again = dialog.getByText("The issuer changed, so enter the client secret again.");
    await expect(kept).toBeVisible();
    await expect(secret).toHaveJSProperty("required", false);

    await dialog.getByRole("textbox", { name: "Issuer" }).fill(other.issuer);
    await expect(again).toBeVisible();
    await expect(kept).toHaveCount(0);
    await expect(secret).toHaveJSProperty("required", true);
    expect(await accessibilityFailures(page)).toEqual([]);
    await dialog.getByRole("button", { name: "Save" }).click();
    await expect(secret).toBeFocused();
    expect(await issuer()).toBe(provider.issuer);

    await dialog.getByRole("textbox", { name: "Issuer" }).fill(provider.issuer);
    await expect(kept).toBeVisible();
    await expect(secret).toHaveJSProperty("required", false);

    await dialog.getByRole("textbox", { name: "Issuer" }).fill(other.issuer);
    await secret.fill(other.clientSecret);
    await dialog.getByRole("button", { name: "Save" }).click();
    await expect(toast(page, "Provider saved.")).toBeVisible();
    expect(await issuer()).toBe(other.issuer);
    expect(errors).toEqual([]);
  } finally {
    await provider.close();
    await other.close();
  }
});

test("each kind asks only for its own settings", async ({ page, scratch }) => {
  await openPage(page, scratch.path("/social-providers"));
  await page.getByRole("button", { name: "Add provider" }).first().click();
  const dialog = openDialog(page);
  const choose = async (kind: string) => {
    await dialog.getByRole("combobox", { name: "Provider" }).click();
    await dialog.getByRole("option", { name: kind, exact: true }).click();
  };
  await expect(dialog.getByRole("textbox", { name: /^ID/ })).toHaveValue("google");
  await expect(dialog.getByRole("textbox", { name: "Issuer" })).toHaveCount(0);

  await choose("Apple");
  await expect(dialog.getByRole("textbox", { name: /^ID/ })).toHaveValue("apple");
  await expect(dialog.getByRole("textbox", { name: "Services ID" })).toBeVisible();
  await dialog.getByRole("textbox", { name: "Team ID" }).fill("abc");
  await expect(
    dialog.getByRole("alert").filter({ hasText: "Apple's IDs are 10 capital letters and digits." }),
  ).toBeVisible();

  await choose("Microsoft");
  await expect(dialog.getByRole("textbox", { name: "Tenant" })).toBeVisible();
  await expect(dialog.getByRole("textbox", { name: "Team ID" })).toHaveCount(0);

  await choose("GitHub");
  await expect(dialog.getByRole("textbox", { name: "Tenant" })).toHaveCount(0);
  await dialog.getByRole("textbox", { name: /^ID/ }).fill("Git Hub");
  await expect(
    dialog.getByRole("alert").filter({ hasText: "Use 1 to 32 lowercase letters" }),
  ).toBeVisible();
});
