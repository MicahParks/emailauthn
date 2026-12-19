import { admin } from "./api";
import { uniqueEmail } from "./mail";
import {
  accessibilityFailures,
  flip,
  openDialog,
  openPage,
  patchAnswer,
  toast,
  trackErrors,
} from "./pages";
import { expect, test } from "./scratch";
import { memberRole, world } from "./world";
const LONG_AGO = "2020-01-01T00:00:00Z";

type Invitation = { name: string; email: string; expireTime: string };

test("an account that already signs in joins at once, and any other address is invited", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const member = world().emails.viewer;
  const invitee = uniqueEmail("invitee");
  await openPage(page, scratch.path("/team"));
  const dialog = openDialog(page);
  const add = async (email: string, role: RegExp) => {
    await page.getByRole("button", { name: "Add member" }).first().click();
    await dialog.getByRole("textbox", { name: /^Email/ }).fill(email);
    await dialog.getByRole("radio", { name: role }).click();
    await dialog.getByRole("button", { name: "Add member" }).click();
  };
  const members = page.getByRole("table", { name: "Members" }).getByRole("row");
  const invitations = page.getByRole("table", { name: "Invitations" }).getByRole("row");

  await add(member, /^Viewer/);
  await expect(toast(page, `${member} joined as Viewer.`)).toBeVisible();
  await expect(members.filter({ hasText: member })).toBeVisible();
  await expect(invitations.filter({ hasText: member })).toHaveCount(0);

  await add(member, /^Admin/);
  await expect(
    dialog.getByRole("alert").filter({ hasText: "This address is already a member" }),
  ).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await add(invitee, /^Developer/);
  await expect(toast(page, `Invited ${invitee}. The invitation lasts 7 days.`)).toBeVisible();
  await expect(invitations.filter({ hasText: invitee })).toContainText("Developer");
  await expect(
    invitations.filter({ hasText: invitee }).getByRole("button", { name: "Revoke" }),
  ).toBeVisible();
  await expect(members.filter({ hasText: invitee })).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("an expired invitation is listed only when asked for, and is invited again or deleted", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const again = uniqueEmail("again");
  const gone = uniqueEmail("gone");
  const waiting = uniqueEmail("waiting");
  const expired = new Map<string, string>();
  for (const email of [again, gone, waiting]) {
    const { invitation } = await admin<{ invitation: Invitation }>(
      scratch.admin,
      "MemberService/CreateInvitation",
      { parent: scratch.name, invitation: { email, role: memberRole("developer") } },
    );
    if (email !== waiting) expired.set(invitation.name, invitation.expireTime);
  }
  await patchAnswer(
    page,
    "MemberService/ListInvitations",
    (body: { invitations?: Invitation[] }, request) => {
      const { showExpired } = request.postDataJSON() as { showExpired?: boolean };
      const invitations = (body.invitations ?? [])
        .map((invitation) =>
          expired.get(invitation.name) === invitation.expireTime
            ? { ...invitation, expireTime: LONG_AGO }
            : invitation,
        )
        .filter((invitation) => showExpired || invitation.expireTime !== LONG_AGO);
      return { ...body, invitations };
    },
  );

  await openPage(page, scratch.path("/team"));
  const row = (email: string) =>
    page.getByRole("table", { name: "Invitations" }).getByRole("row").filter({ hasText: email });
  await expect(row(waiting)).toBeVisible();
  await expect(row(again)).toHaveCount(0);

  await flip(page, "Show expired");
  await expect(row(again)).toContainText("Expired");
  await expect(row(again).getByRole("button", { name: "Revoke" })).toHaveCount(0);
  await expect(row(waiting)).not.toContainText("Expired");
  await expect(row(waiting).getByRole("button", { name: "Revoke" })).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);

  await row(again).getByRole("button", { name: "Invite again" }).click();
  await expect(toast(page, `Invited ${again} again. The invitation lasts 7 days.`)).toBeVisible();
  await expect(row(again)).not.toContainText("Expired");
  await expect(row(again).getByRole("button", { name: "Revoke" })).toBeVisible();

  await row(gone).getByRole("button", { name: "Delete" }).click();
  await expect(toast(page, "Invitation deleted.")).toBeVisible();
  await expect(row(gone)).toHaveCount(0);

  await flip(page, "Show expired");
  await expect(row(again)).toBeVisible();
  await expect(row(waiting)).toBeVisible();
  expect(errors).toEqual([]);
});
