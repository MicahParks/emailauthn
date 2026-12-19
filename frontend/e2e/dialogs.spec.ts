import { openDialog, openPage } from "./pages";
import { expect, test, workspacePath } from "./world";

const PROJECT = "/dashboard/projects/:project";

const DIALOGS = [
  { path: "/dashboard", button: "New project", field: "Project name", role: "instance-admin" },
  { path: "/dashboard/account", button: "New token", field: "Name" },
  { path: `${PROJECT}/keys`, button: "New key", field: "Name" },
  { path: `${PROJECT}/groups`, button: "New group", field: "Name" },
  { path: `${PROJECT}/team`, button: "Add member", field: "Email" },
  { path: `${PROJECT}/oidc`, button: "New client", field: "Name" },
  { path: `${PROJECT}/webhooks`, button: "New endpoint", field: "URL" },
  { path: `${PROJECT}/social-providers`, button: "Add provider", field: "Provider" },
  { path: `${PROJECT}/provider`, button: "Add address", field: "Email address" },
] as const;

for (const dialog of DIALOGS) {
  test.describe(`${dialog.button} on ${dialog.path}`, () => {
    test.use({ actor: "role" in dialog ? dialog.role : "owner" });

    test("opens with its first field focused", async ({ page }) => {
      await openPage(page, workspacePath(dialog.path));
      await page.getByRole("button", { name: dialog.button, exact: true }).first().click();
      const field = openDialog(page).getByLabel(dialog.field, { exact: true }).first();
      await expect(field).toBeFocused();
      await page.keyboard.press("Escape");
      await expect(openDialog(page)).toHaveCount(0);
    });
  });
}
