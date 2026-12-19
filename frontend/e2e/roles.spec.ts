import type { Locator, Page } from "@playwright/test";

import { DASHBOARD_PAGES, expectRenders, openPage } from "./pages";
import { expect, ROLES, test, workspacePath, type Role } from "./world";

type Gate = {
  path: string;
  shown: (page: Page) => Locator;
  roles: Role[];
};

const PROJECT = "/dashboard/projects/:project";
const ADMIN_NOTE = "You can view these settings. A project admin can change them.";
const BELOW_ADMIN: Role[] = ["developer", "viewer"];
const DEVELOPERS: Role[] = ["owner", "admin", "developer"];

const GATES: Record<string, Gate> = {
  "deleting the project": {
    path: `${PROJECT}/settings`,
    shown: (page) => page.getByRole("button", { name: "Delete project" }),
    roles: ["owner"],
  },
  "adding a member": {
    path: `${PROJECT}/team`,
    shown: (page) => page.getByRole("button", { name: "Add member" }).first(),
    roles: ["owner", "admin"],
  },
  "the read-only note on the provider": {
    path: `${PROJECT}/provider`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "the read-only note on the design": {
    path: `${PROJECT}/design`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "the read-only note on the abuse rules": {
    path: `${PROJECT}/abuse`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "the read-only note on the settings": {
    path: `${PROJECT}/settings`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "the read-only note on the sign-in methods": {
    path: `${PROJECT}/sign-in`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "adding a social provider": {
    path: `${PROJECT}/social-providers`,
    shown: (page) => page.getByRole("button", { name: "Add provider" }).first(),
    roles: ["owner", "admin"],
  },
  "the read-only note on the social providers": {
    path: `${PROJECT}/social-providers`,
    shown: (page) => page.getByText(ADMIN_NOTE),
    roles: BELOW_ADMIN,
  },
  "a new OpenID Connect client": {
    path: `${PROJECT}/oidc`,
    shown: (page) => page.getByRole("button", { name: "New client" }).first(),
    roles: DEVELOPERS,
  },
  "a new client secret": {
    path: `${PROJECT}/oidc/:client`,
    shown: (page) => page.getByRole("button", { name: "New secret" }),
    roles: DEVELOPERS,
  },
  "a new group": {
    path: `${PROJECT}/groups`,
    shown: (page) => page.getByRole("button", { name: "New group" }).first(),
    roles: DEVELOPERS,
  },
  "editing a group": {
    path: `${PROJECT}/groups/:group`,
    shown: (page) => page.getByRole("button", { name: "Edit" }),
    roles: DEVELOPERS,
  },
  "rotating the signing key": {
    path: `${PROJECT}/signing-keys`,
    shown: (page) => page.getByRole("button", { name: "Rotate key" }),
    roles: ["owner", "admin"],
  },
  "a new API key": {
    path: `${PROJECT}/keys`,
    shown: (page) => page.getByRole("button", { name: "New key" }).first(),
    roles: DEVELOPERS,
  },
  "a new webhook endpoint": {
    path: `${PROJECT}/webhooks`,
    shown: (page) => page.getByRole("button", { name: "New endpoint" }).first(),
    roles: DEVELOPERS,
  },
  "blocking a user": {
    path: `${PROJECT}/users/:user`,
    shown: (page) => page.getByRole("button", { name: "Block" }),
    roles: DEVELOPERS,
  },
  "changing a user's address": {
    path: `${PROJECT}/users/:user`,
    shown: (page) =>
      page.getByRole("list", { name: "Email addresses" }).getByRole("button", { name: "Change" }),
    roles: DEVELOPERS,
  },
  "a captured email's code": {
    path: `${PROJECT}/emails`,
    shown: (page) => page.getByText("Code", { exact: true }),
    roles: DEVELOPERS,
  },
  "the note that a captured email's contents need a developer": {
    path: `${PROJECT}/emails`,
    shown: (page) => page.getByText("The developer role and above can read a captured email"),
    roles: ["viewer"],
  },
};

for (const role of ROLES) {
  test.describe(`as ${role.startsWith("a") || role.startsWith("o") ? "an" : "a"} ${role}`, () => {
    test.use({ actor: role });

    for (const [what, gate] of Object.entries(GATES)) {
      const shown = gate.roles.includes(role);
      test(`${shown ? "shows" : "hides"} ${what}`, async ({ page }) => {
        await openPage(page, workspacePath(gate.path));
        await (shown
          ? expect(gate.shown(page)).toBeVisible()
          : expect(gate.shown(page)).toHaveCount(0));
      });
    }

    if (role !== "owner") {
      for (const path of DASHBOARD_PAGES) {
        test(`${path} renders`, async ({ page }) => expectRenders(page, workspacePath(path)));
      }
    }
  });
}
