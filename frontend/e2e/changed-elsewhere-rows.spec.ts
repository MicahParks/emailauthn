import { admin, lastSegment } from "./api";
import {
  changedElsewhere,
  expectSaveRefused,
  expectStaleDeleteWaits,
  reload,
  UNCHANGED,
} from "./changed";
import {
  accessibilityFailures,
  addTo,
  flip,
  openDialog,
  openPage,
  toast,
  trackErrors,
} from "./pages";
import { expect, test, type Scratch } from "./scratch";
import { memberRole, world, type Role } from "./world";

async function createGitHub(scratch: Scratch, extra: Record<string, unknown> = {}) {
  const { socialProvider } = await admin<{ socialProvider: { name: string } }>(
    scratch.admin,
    "SocialProviderService/CreateSocialProvider",
    {
      parent: scratch.name,
      socialProvider: {
        id: "github",
        kind: "SOCIAL_PROVIDER_KIND_GITHUB",
        displayName: "GitHub",
        ...extra,
        clientId: "Iv1.0123456789abcdef",
        clientSecret: "0123456789abcdefghij",
      },
    },
  );
  return (allowSignUp: boolean) =>
    admin(scratch.admin, "SocialProviderService/UpdateSocialProvider", {
      socialProvider: { name: socialProvider.name, allowSignUp },
      updateMask: "allowSignUp",
    });
}

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    test("a webhook endpoint changed elsewhere is neither saved over nor deleted until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const uri = "https://api.example.com/hooks";
      const { webhookEndpoint } = await admin<{ webhookEndpoint: { name: string } }>(
        scratch.admin,
        "WebhookService/CreateWebhookEndpoint",
        { parent: scratch.name, webhookEndpoint: { uri } },
      );
      const changeElsewhere = (disabled: boolean) =>
        admin(scratch.admin, "WebhookService/UpdateWebhookEndpoint", {
          webhookEndpoint: { name: webhookEndpoint.name, disabled },
          updateMask: "disabled",
        });
      await openPage(page, scratch.path("/webhooks"));
      const act = async (target: string, action: string) => {
        await page.getByRole("button", { name: `More actions for ${target}` }).click();
        await page.getByRole("menuitem", { name: action }).click();
      };
      await act(uri, "Edit");
      const dialog = openDialog(page);
      const url = dialog.getByRole("textbox", { name: /^URL/ });
      const save = dialog.getByRole("button", { name: "Save" });
      await url.fill(`${uri}/v2`);
      await changeElsewhere(true);
      const inDialog = changedElsewhere(dialog, "This endpoint");
      await expectSaveRefused(inDialog, save);

      await reload(inDialog);
      await expect(url).toHaveValue(uri);
      await expect(dialog.getByRole("switch", { name: "Enabled" })).not.toBeChecked();
      await url.fill(`${uri}/v2`);
      await save.click();
      await expect(toast(page, "Endpoint saved.")).toBeVisible();
      await expect(page.getByRole("row").filter({ hasText: `${uri}/v2` })).toContainText(
        "Disabled",
      );

      await changeElsewhere(false);
      const remove = async () => {
        await act(`${uri}/v2`, "Delete");
        await openDialog(page).getByRole("button", { name: "Delete endpoint" }).click();
      };
      await expectStaleDeleteWaits(changedElsewhere(page, "This endpoint"), remove);
      await remove();
      await expect(toast(page, "Endpoint deleted.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("a social provider changed elsewhere is not switched, saved over, or deleted until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const changeElsewhere = await createGitHub(scratch, { enabled: false });
      await openPage(page, scratch.path("/social-providers"));
      const row = page.getByRole("row").filter({ hasText: "github" });
      const notice = changedElsewhere(page, "This provider");

      await changeElsewhere(false);
      await flip(row, /GitHub/);
      await expect(notice).toContainText(UNCHANGED);
      await expect(row.getByRole("switch", { name: /GitHub/ })).not.toBeChecked();
      expect(await accessibilityFailures(page)).toEqual([]);
      await reload(notice);
      await expect(row).toContainText("Existing users only");
      await flip(row, /GitHub/);
      await expect(toast(page, "GitHub is on.")).toBeVisible();

      await row.getByRole("button", { name: "Edit" }).click();
      const dialog = openDialog(page);
      const label = dialog.getByRole("textbox", { name: "Button label" });
      const save = dialog.getByRole("button", { name: "Save" });
      await expect(dialog.getByText("Stored: …ghij. Leave this blank to keep it.")).toBeVisible();
      await label.fill("Hub");
      await changeElsewhere(true);
      const inDialog = changedElsewhere(dialog, "This provider");
      await expectSaveRefused(inDialog, save);
      await reload(inDialog);
      await expect(label).toHaveValue("GitHub");
      await expect(
        dialog.getByRole("switch", { name: "New users may sign up with it" }),
      ).toBeChecked();
      await label.fill("Hub");
      await save.click();
      await expect(toast(page, "Provider saved.")).toBeVisible();

      await changeElsewhere(false);
      const remove = async () => {
        await row.getByRole("button", { name: "More actions for Hub" }).click();
        await page.getByRole("menuitem", { name: "Delete" }).click();
        await openDialog(page).getByRole("button", { name: "Delete provider" }).click();
      };
      await expectStaleDeleteWaits(notice, remove);
      await remove();
      await expect(toast(page, "Provider deleted.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("a group changed elsewhere is neither saved over nor deleted until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const { group } = await admin<{ group: { name: string } }>(
        scratch.admin,
        "ProjectGroupService/CreateProjectGroup",
        { parent: scratch.name, group: { displayName: "Staff" } },
      );
      const changeElsewhere = (description: string) =>
        admin(scratch.admin, "ProjectGroupService/UpdateProjectGroup", {
          group: { name: group.name, description },
          updateMask: "description",
        });
      await openPage(page, scratch.path(`/groups/${lastSegment(group.name)}`));
      await page.getByRole("button", { name: "Edit" }).click();
      const dialog = openDialog(page);
      const name = dialog.getByRole("textbox", { name: /^Name/ });
      const save = dialog.getByRole("button", { name: "Save" });
      await name.fill("Employees");
      await changeElsewhere("Everyone on the payroll.");
      const inDialog = changedElsewhere(dialog, "This group");
      await expectSaveRefused(inDialog, save);
      await reload(inDialog);
      await expect(name).toHaveValue("Staff");
      await expect(dialog.getByRole("textbox", { name: "Description" })).toHaveValue(
        "Everyone on the payroll.",
      );
      await name.fill("Employees");
      await save.click();
      await expect(toast(page, "Group saved.")).toBeVisible();

      await changeElsewhere("Everyone.");
      const remove = async () => {
        await page.getByRole("button", { name: "Delete" }).click();
        await openDialog(page).getByRole("button", { name: "Delete group" }).click();
      };
      await expectStaleDeleteWaits(changedElsewhere(page, "This group"), remove);
      await expect(page.getByText("Everyone.", { exact: true })).toBeVisible();
      await remove();
      await expect(toast(page, "Employees deleted.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("an OpenID Connect client changed elsewhere is not changed, renamed, or deleted until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const { oidcClient } = await admin<{ oidcClient: { name: string } }>(
        scratch.admin,
        "OidcClientService/CreateOidcClient",
        {
          parent: scratch.name,
          oidcClient: {
            displayName: "Grafana",
            kind: "OIDC_CLIENT_KIND_PUBLIC",
            redirectUris: ["https://grafana.example.com/callback"],
          },
        },
      );
      const changeElsewhere = (alwaysReauthenticate: boolean) =>
        admin(scratch.admin, "OidcClientService/UpdateOidcClient", {
          oidcClient: { name: oidcClient.name, alwaysReauthenticate },
          updateMask: "alwaysReauthenticate",
        });
      await openPage(page, scratch.path(`/oidc/${lastSegment(oidcClient.name)}`));
      const notice = changedElsewhere(page, "This client");
      const bye = "https://grafana.example.com/bye";

      await changeElsewhere(true);
      await addTo(page, "Add a post-logout redirect URI", bye);
      await expect(notice).toContainText(UNCHANGED);
      await expect(page.getByRole("button", { name: `Remove ${bye}` })).toHaveCount(0);
      expect(await accessibilityFailures(page)).toEqual([]);
      await reload(notice);
      await expect(
        page.getByRole("switch", { name: "Always ask the user to sign in" }),
      ).toBeChecked();
      await addTo(page, "Add a post-logout redirect URI", bye);
      await expect(page.getByRole("button", { name: `Remove ${bye}` })).toBeVisible();

      await page.getByRole("button", { name: "Rename" }).click();
      const dialog = openDialog(page);
      const name = dialog.getByRole("textbox", { name: /^Name/ });
      const save = dialog.getByRole("button", { name: "Save" });
      await name.fill("Dashboards");
      await changeElsewhere(false);
      const inDialog = changedElsewhere(dialog, "This client");
      await expectSaveRefused(inDialog, save);
      await reload(inDialog);
      await expect(name).toHaveValue("Grafana");
      await name.fill("Dashboards");
      await save.click();
      await expect(toast(page, "Client saved.")).toBeVisible();

      await changeElsewhere(true);
      const remove = async () => {
        await page.getByRole("button", { name: "Delete", exact: true }).click();
        await openDialog(page).getByRole("button", { name: "Delete client" }).click();
      };
      await expectStaleDeleteWaits(notice, remove);
      await remove();
      await expect(toast(page, "Dashboards deleted.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("a member changed elsewhere keeps their role and their place until the team is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const email = world().emails.viewer;
      const { member } = await admin<{ member: { name: string } }>(
        scratch.admin,
        "MemberService/CreateMember",
        { parent: scratch.name, member: { email, role: memberRole("viewer") } },
      );
      const changeElsewhere = (role: Role) =>
        admin(scratch.admin, "MemberService/UpdateMember", {
          member: { name: member.name, role: memberRole(role) },
          updateMask: "role",
        });
      await openPage(page, scratch.path("/team"));
      const row = page.getByRole("row").filter({ hasText: email });
      const role = row.getByRole("combobox", { name: `Role of ${email}` });
      const choose = async (name: string) => {
        await role.click();
        await page.getByRole("option", { name }).click();
      };
      const notice = changedElsewhere(page, "This member");

      await changeElsewhere("developer");
      await choose("Admin");
      await expect(notice).toContainText(UNCHANGED);
      expect(await accessibilityFailures(page)).toEqual([]);
      await reload(notice);
      await expect(role).toHaveValue("Developer");
      await choose("Admin");
      await expect(toast(page, `${email} now has the Admin role.`)).toBeVisible();

      await changeElsewhere("viewer");
      const remove = async () => {
        await row.getByRole("button", { name: "Remove" }).click();
        await openDialog(page).getByRole("button", { name: "Remove member" }).click();
      };
      await expectStaleDeleteWaits(notice, remove);
      await remove();
      await expect(toast(page, "Member removed.")).toBeVisible();
      await expect(row).toHaveCount(0);
      expect(errors).toEqual([]);
    });
  });
}

test.describe("on a phone", () => {
  test.use({ viewport: { width: 375, height: 667 } });

  test("a notice under a dialog's fold, and one above the page's, is scrolled into view", async ({
    page,
    scratch,
  }) => {
    const errors = trackErrors(page);
    const changeElsewhere = await createGitHub(scratch);
    await openPage(page, scratch.path("/social-providers"));
    const row = page.getByRole("row").filter({ hasText: "github" });

    await row.getByRole("button", { name: "Edit" }).click();
    const dialog = openDialog(page);
    await dialog.getByRole("textbox", { name: "Button label" }).fill("Hub");
    await changeElsewhere(false);
    await dialog.getByRole("button", { name: "Save" }).click();
    const inDialog = changedElsewhere(dialog, "This provider");
    await expect(inDialog.getByRole("button", { name: "Reload" })).toBeInViewport({ ratio: 1 });
    await dialog.getByRole("button", { name: "Cancel" }).click();

    await row.getByRole("button", { name: "More actions for GitHub" }).click();
    await page.getByRole("menuitem", { name: "Delete" }).click();
    await openDialog(page).getByRole("button", { name: "Delete provider" }).click();
    const notice = changedElsewhere(page, "This provider");
    await expect(notice).toContainText(UNCHANGED);
    await expect(notice.getByRole("button", { name: "Reload" })).toBeInViewport({ ratio: 1 });
    expect(errors).toEqual([]);
  });
});
