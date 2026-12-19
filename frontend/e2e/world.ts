import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { admin, dashboardContext, INSTANCE_ADMIN } from "./api";
import { test as base } from "./session";

export const ROLES = ["owner", "admin", "developer", "viewer"] as const;
export type Role = (typeof ROLES)[number];
export type Actor = Role | "instance-admin";

export type Workspace = { project: string; user: string; group: string };
export type Hosted = { issuer: string; web: string; native: string };
type World = {
  emails: Record<Role, string>;
  workspace: Workspace;
  hosted: Hosted;
};

export const WEB_REDIRECT = "https://app.example.com/callback";
export const NATIVE_REDIRECT = "com.example.app:/callback";

export const WORLD_PATH = resolve(import.meta.dirname, ".auth/world.json");

export function world(): World {
  return JSON.parse(readFileSync(WORLD_PATH, "utf8")) as World;
}

export function workspacePath(path: string): string {
  const { workspace, hosted } = world();
  return path
    .replace(":project", workspace.project)
    .replace(":user", workspace.user)
    .replace(":group", workspace.group)
    .replace(":client", hosted.web);
}

function emailOf(actor: Actor): string {
  return actor === "instance-admin" ? INSTANCE_ADMIN : world().emails[actor];
}

export function memberRole(role: Role): string {
  return `MEMBER_ROLE_${role.toUpperCase()}`;
}

export type Invite = (email: string, role: Role) => Promise<void>;

export const test = base.extend<{ actor: Actor | undefined; invite: Invite }>({
  actor: [undefined, { option: true }],
  storageState: async ({ actor, signedIn }, use) => {
    await use(actor && (await signedIn(emailOf(actor))));
  },
  invite: async ({ signedIn }, use) => {
    await use(async (email, role) => {
      const owner = await dashboardContext(await signedIn(emailOf("owner")));
      try {
        await admin(owner, "MemberService/CreateInvitation", {
          parent: `projects/${world().workspace.project}`,
          invitation: { email, role: memberRole(role) },
        });
      } finally {
        await owner.dispose();
      }
    });
  },
});

export { expect } from "@playwright/test";
