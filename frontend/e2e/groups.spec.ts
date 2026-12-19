import { admin, lastSegment } from "./api";
import { openDialog, openPage, patchAnswer, toast, trackErrors } from "./pages";
import { createUser, expect, test } from "./scratch";
import { workspacePath } from "./world";

const PROJECT = "/dashboard/projects/:project";

test("a group is created with automatic membership, renamed, and deleted", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/groups"));
  await expect(page.getByRole("heading", { name: "No groups yet" })).toBeVisible();

  await page.getByRole("button", { name: "New group" }).first().click();
  const dialog = openDialog(page);
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("Staff");
  await dialog.getByRole("textbox", { name: "Description" }).fill("Everyone on the payroll.");
  await dialog.getByRole("radio", { name: "New users at certain email domains join" }).click();
  await dialog.getByRole("button", { name: "Create group" }).click();
  await expect(
    dialog.getByRole("alert").filter({ hasText: "List at least one domain" }),
  ).toBeVisible();
  await dialog.getByRole("textbox", { name: /^Domains/ }).fill("example.com");
  await dialog.getByRole("button", { name: "Create group" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Staff" })).toBeVisible();
  await expect(toast(page, "Staff created.")).toBeVisible();
  await expect(page.getByText("New users at example.com, when they are created.")).toBeVisible();

  await page.getByRole("button", { name: "Edit" }).click();
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("Employees");
  await dialog.getByRole("radio", { name: "Every new user joins" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(toast(page, "Group saved.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "Employees" })).toBeVisible();
  await expect(page.getByText("Every new user, when they are created.")).toBeVisible();

  await page.getByRole("link", { name: "Groups" }).first().click();
  const row = page.getByRole("row").filter({ hasText: "Employees" });
  await expect(row).toContainText("Every new user");
  await page.getByRole("button", { name: "New group" }).first().click();
  await dialog.getByRole("textbox", { name: /^Name/ }).fill("employees");
  await dialog.getByRole("button", { name: "Create group" }).click();
  await expect(
    dialog.getByRole("alert").filter({ hasText: "already has a group with this name" }),
  ).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await row.getByRole("link", { name: "Employees" }).click();
  await page.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("heading", { name: "Delete this group?" })).toBeVisible();
  await dialog.getByRole("button", { name: "Delete group" }).click();
  await expect(toast(page, "Employees deleted.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No groups yet" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("group members are found by address, added, and removed", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  const ada = await createUser(scratch, "ada");
  const grace = await createUser(scratch, "grace");
  const { group } = await admin<{ group: { name: string } }>(
    scratch.admin,
    "ProjectGroupService/CreateProjectGroup",
    { parent: scratch.name, group: { displayName: "Staff" } },
  );
  await openPage(page, scratch.path(`/groups/${lastSegment(group.name)}`));
  await expect(page.getByRole("heading", { name: "No group members yet" })).toBeVisible();

  await page.getByRole("button", { name: "Add group members" }).first().click();
  const dialog = openDialog(page);
  const users = dialog.getByRole("combobox", { name: "Users" });
  await users.click();
  await users.pressSequentially("e2e-ada-");
  await expect(dialog.getByRole("option", { name: ada.email })).toBeVisible();
  await expect(dialog.getByRole("option", { name: grace.email })).toHaveCount(0);
  await dialog.getByRole("option", { name: ada.email }).click();
  await dialog.getByRole("button", { name: "Add 1 group member" }).click();
  await expect(toast(page, "Staff now has 1 group member.")).toBeVisible();

  const members = page.getByRole("table", { name: "Group members" });
  await expect(members.getByRole("link", { name: ada.email })).toBeVisible();
  await members.getByRole("button", { name: `Remove ${ada.email}` }).click();
  await expect(toast(page, "Group member removed.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No group members yet" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("every group can be chosen and is named, however many pages they come in", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const create = async (displayName: string) =>
    (
      await admin<{ group: { name: string } }>(
        scratch.admin,
        "ProjectGroupService/CreateProjectGroup",
        { parent: scratch.name, group: { displayName } },
      )
    ).group.name;
  const names = [await create("Alpha"), await create("Omega")];
  const user = await createUser(scratch, "paged");
  for (const group of names) {
    await admin(scratch.admin, "ProjectGroupService/AddProjectGroupMembers", {
      group,
      users: [user.name],
    });
  }
  const { oidcClient } = await admin<{ oidcClient: { name: string } }>(
    scratch.admin,
    "OidcClientService/CreateOidcClient",
    {
      parent: scratch.name,
      oidcClient: { displayName: "Grafana", kind: "OIDC_CLIENT_KIND_PUBLIC" },
    },
  );
  await patchAnswer(
    page,
    "ProjectGroupService/ListProjectGroups",
    (body, request) =>
      request.postDataJSON().pageToken === "rest"
        ? { groups: body.groups.slice(1) }
        : { groups: body.groups.slice(0, 1), nextPageToken: "rest" },
    { parent: scratch.name, pageSize: 200 },
  );

  await openPage(page, scratch.path(`/users/${lastSegment(user.name)}`));
  const joined = page.getByRole("list", { name: "Groups this user is in" });
  await expect(joined.getByRole("link", { name: "Alpha" })).toBeVisible();
  await expect(joined.getByRole("link", { name: "Omega" })).toBeVisible();

  await openPage(page, scratch.path(`/oidc/${lastSegment(oidcClient.name)}`));
  const allowed = page.getByRole("combobox", { name: "Allowed groups" });
  for (const group of ["Alpha", "Omega"]) {
    await expect(allowed).toBeEnabled();
    await allowed.press("ArrowDown");
    await page.getByRole("option", { name: group }).click();
    await page.keyboard.press("Escape");
  }
  await expect(allowed).toBeEnabled();
  await expect
    .poll(async () =>
      (
        await admin<{ oidcClient: { allowedGroups?: string[] } }>(
          scratch.admin,
          "OidcClientService/GetOidcClient",
          { name: oidcClient.name },
        )
      ).oidcClient.allowedGroups?.toSorted(),
    )
    .toEqual(names.toSorted());
  expect(errors).toEqual([]);
});

test.describe("as a viewer", () => {
  test.use({ actor: "viewer" });

  test("a group is read, not changed", async ({ page }) => {
    await openPage(page, workspacePath(`${PROJECT}/groups`));
    await page.getByRole("link", { name: "Staff" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Staff" })).toBeVisible();
    await expect(
      page.getByText("Off. Group members are added by hand or by your backend."),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "Edit" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Delete" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Add group members" })).toHaveCount(0);
  });

  test("a group that does not exist says so", async ({ page }) => {
    await page.goto(workspacePath(`${PROJECT}/groups/00000000-0000-7000-8000-000000000000`));
    await expect(page.getByRole("heading", { name: "Group not found" })).toBeVisible();
  });
});
