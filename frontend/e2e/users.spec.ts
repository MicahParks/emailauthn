import { readFile } from "node:fs/promises";

import { admin, lastSegment, productApi, update } from "./api";
import { logOffset, sentCode, uniqueEmail } from "./mail";
import {
  accessibilityFailures,
  flip,
  holdCalls,
  openDialog,
  openPage,
  toast,
  trackErrors,
} from "./pages";
import { createUser, expect, test, type Scratch } from "./scratch";

async function passwordUserPage(scratch: Scratch): Promise<string> {
  await update(scratch, "signInPolicy", { passwordEnabled: true });
  const user = await createUser(scratch, "user");
  const api = await productApi(scratch);
  await api.call("PasswordService/SetUserPassword", {
    user: user.name,
    password: `correct horse ${crypto.randomUUID()}`,
  });
  await api.dispose();
  return scratch.path(`/users/${lastSegment(user.name)}`);
}

async function userWithTwoAddresses(scratch: Scratch) {
  await update(scratch, "signInPolicy", { oneEmailPerUser: false });
  const user = await createUser(scratch, "primary");
  const second = uniqueEmail("second");
  const api = await productApi(scratch);
  await api.call("UserEmailService/CreateUserEmail", {
    parent: user.name,
    address: second,
  });
  return { user, second, api };
}

test("the list names a user's other addresses, finds a user by any of them, and exports every user", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const { user, second, api } = await userWithTwoAddresses(scratch);
  await api.dispose();
  const other = await createUser(scratch, "other");
  await openPage(page, scratch.path("/users"));
  const rows = page.getByRole("table", { name: "Users" }).locator("tbody tr");
  await expect(rows).toHaveCount(2);
  const row = rows.filter({ hasText: user.email });
  await expect(row).toContainText("+1 more address");
  await expect(row).not.toContainText(second);

  await page.getByLabel("Email", { exact: true }).fill(second.slice(0, 24));
  await expect(rows).toHaveCount(1);
  await expect(row).toContainText(second);
  await expect(row.getByRole("link", { name: user.email })).toBeVisible();

  await page.getByLabel("Email", { exact: true }).fill("");
  await expect(rows).toHaveCount(2);
  await flip(page, "More than one address");
  await expect(rows).toHaveCount(1);
  await expect(row).toContainText("+1 more address");
  await page.getByLabel("Email", { exact: true }).fill(other.email);
  await expect(page.getByText("has more than one address.")).toBeVisible();
  await page.getByRole("button", { name: "Clear filters" }).click();
  await expect(rows).toHaveCount(2);

  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export CSV" }).click();
  const file = await download;
  expect(file.suggestedFilename()).toBe("users.csv");
  const csv = await readFile(await file.path(), "utf8");
  expect(csv.split("\n")[0]).toMatch(/^id,email,/);
  expect(csv).toContain(user.email);
  expect(csv).toContain(other.email);
  await expect(toast(page, "Users exported as CSV.")).toBeVisible();
  expect(errors).toEqual([]);
});

test("a user's page lists their addresses, saves their name, and ends a session", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const { user, second, api } = await userWithTwoAddresses(scratch);
  const offset = await logOffset();
  const { flow } = await api.call<{ flow: { name: string } }>("FlowService/CreateFlow", {
    intent: "FLOW_INTENT_SIGN_IN",
    email: user.email,
  });
  await api.call("FlowService/AdvanceFlow", {
    name: flow.name,
    input: { emailCode: await sentCode(user.email, offset) },
  });
  await api.dispose();

  await openPage(page, scratch.path(`/users/${lastSegment(user.name)}`));
  const addresses = page.getByRole("list", { name: "Email addresses" }).getByRole("listitem");
  await expect(addresses).toHaveCount(2);
  await expect(addresses.first()).toContainText(user.email);
  await expect(addresses.first()).toContainText("Primary");
  await expect(addresses.last()).toContainText(second);
  await expect(addresses.last()).toContainText("Added through the API");
  await expect(addresses.last()).not.toContainText("Primary");

  const taken = await createUser(scratch, "taken");
  await addresses.first().getByRole("button", { name: "Change" }).click();
  const change = openDialog(page);
  const field = change.getByLabel("New email address");
  await expect(field).toBeFocused();
  await field.fill(taken.email);
  await field.press("Enter");
  await expect(change.getByRole("alert")).toContainText("Another user already has this address.");
  const moved = uniqueEmail("moved");
  await field.fill(moved);
  expect(await accessibilityFailures(page)).toEqual([]);
  await change.getByRole("button", { name: "Change address" }).click();
  await expect(toast(page, "Email address changed.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(moved);
  await expect(addresses).toHaveCount(2);
  await expect(addresses.first()).toContainText(moved);

  await addresses
    .last()
    .getByRole("button", { name: `Remove ${second}` })
    .click();
  await openDialog(page).getByRole("button", { name: "Remove address" }).click();
  await expect(toast(page, "Email address removed.")).toBeVisible();
  await expect(addresses).toHaveCount(1);

  const name = page.getByRole("textbox", { name: /^Display name/ });
  const externalId = page.getByRole("textbox", { name: /^External ID/ });
  const saving = await holdCalls(page, "ProjectUserService/UpdateProjectUser");
  await name.click();
  await name.fill("Ada Lovelace");
  await page.getByRole("button", { name: "Save changes" }).click();
  await externalId.fill("crm-1815");
  saving.release();
  await expect(toast(page, "User saved.")).toBeVisible();
  await expect(externalId).toHaveValue("crm-1815");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Unsaved changes")).toHaveCount(0);
  await page.reload();
  await expect(name).toHaveValue("Ada Lovelace");
  await expect(externalId).toHaveValue("crm-1815");

  const sessions = page.getByRole("table", { name: "Sessions" }).locator("tbody tr");
  await expect(sessions).toHaveCount(1);
  await expect(sessions).toContainText("Active");
  await sessions.getByRole("button", { name: "Revoke" }).click();
  await openDialog(page).getByRole("button", { name: "Revoke session" }).click();
  await expect(toast(page, "Session revoked.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No active sessions" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Revoke all" })).toHaveCount(0);
  await flip(page, "Show ended");
  await expect(sessions).toHaveCount(1);
  await expect(sessions).toContainText("Revoked");
  expect(errors).toEqual([]);
});

test("a user's credentials are listed, and a password change is required then the password removed", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, await passwordUserPage(scratch));
  const credentials = page.getByRole("list", { name: "Credentials" });
  const password = credentials.getByRole("listitem").filter({ hasText: "Password" });
  await expect(password).toContainText("Set");
  await expect(credentials.getByRole("listitem").filter({ hasText: "Passkeys" })).toContainText(
    "None",
  );
  await expect(
    credentials.getByRole("listitem").filter({ hasText: "Authenticator app" }),
  ).toContainText("None");

  await password.getByRole("button", { name: "Require a new password" }).click();
  const dialog = openDialog(page);
  await expect(dialog).toContainText("they must choose a new password before they get in");
  await dialog.getByRole("button", { name: "Require a change" }).click();
  await expect(toast(page, "They will be asked for a new password")).toBeVisible();
  await expect(password).toContainText("Must change at next sign-in");
  await expect(password.getByRole("button", { name: "Require a new password" })).toHaveCount(0);

  await password.getByRole("button", { name: "Remove the password" }).click();
  await dialog.getByRole("button", { name: "Remove password" }).click();
  await expect(dialog).toContainText("This is their last way in besides email.");
  await dialog.getByRole("checkbox", { name: "Also sign them out everywhere" }).press("Space");
  await dialog.getByRole("button", { name: "Remove password anyway" }).click();
  await expect(toast(page, "Password removed. They are signed out everywhere.")).toBeVisible();
  await expect(password).toContainText("None");
  expect(errors).toEqual([]);
});

test("a user joins a group and leaves it from their page", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  const user = await createUser(scratch, "joiner");
  const path = scratch.path(`/users/${lastSegment(user.name)}`);
  await admin(scratch.admin, "ProjectGroupService/CreateProjectGroup", {
    parent: scratch.name,
    group: { displayName: "Staff" },
  });
  await openPage(page, path);
  const groups = page.locator("wa-card").filter({ hasText: "The groups whose IDs ride" });
  await expect(groups).toContainText("In no group.");

  await groups.getByRole("combobox", { name: "Add to a group" }).click();
  await groups.getByRole("option", { name: "Staff" }).click();
  await groups.getByRole("button", { name: "Add", exact: true }).click();
  await expect(toast(page, "Added to Staff.")).toBeVisible();
  const joined = groups.getByRole("list", { name: "Groups this user is in" });
  await expect(joined.getByRole("link", { name: "Staff" })).toBeVisible();
  await expect(groups.getByRole("combobox", { name: "Add to a group" })).toHaveCount(0);

  await joined.getByRole("button", { name: "Remove from Staff" }).click();
  await expect(toast(page, "Removed from Staff.")).toBeVisible();
  await expect(groups).toContainText("In no group.");
  expect(errors).toEqual([]);
});

test("a deleted user's events stay in the security log, redacted when asked", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const user = await createUser(scratch, "leaver");
  await openPage(page, scratch.path(`/users/${lastSegment(user.name)}`));
  await expect(page.getByRole("heading", { name: "Profile and app data" })).toBeVisible();

  await page.getByRole("button", { name: "Delete user" }).click();
  const dialog = openDialog(page);
  await expect(dialog).toContainText("The security log keeps the events that name them");
  await dialog
    .getByRole("checkbox", { name: "Also redact them in the security log" })
    .press("Space");
  await dialog.getByRole("textbox").fill(user.email);
  await dialog.getByRole("button", { name: "Delete user" }).click();
  await expect(toast(page, `${user.email} deleted.`)).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`${scratch.path("/users")}$`));

  await openPage(page, scratch.path("/security"));
  const rows = page.getByRole("table", { name: "Security events" }).locator("tbody tr");
  await expect(rows.filter({ hasText: "User created" })).toContainText("[redacted]");
  await expect(rows.filter({ hasText: "User's events redacted" })).toHaveCount(1);
  await expect(page.getByText(user.email)).toHaveCount(0);
  expect(errors).toEqual([]);
});
