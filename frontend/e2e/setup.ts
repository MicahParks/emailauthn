import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";

import { test as setup, type APIRequestContext } from "@playwright/test";

import {
  acceptInvitations,
  admin,
  dashboard,
  dashboardContext,
  INSTANCE_ADMIN,
  lastSegment,
  liftLimits,
  productApi,
  REPO_ROOT,
  signIn,
} from "./api";
import { hostedClient, nativeClient } from "./hosted";
import { uniqueEmail } from "./mail";
import { signedInContext, signOut } from "./session";
import {
  memberRole,
  ROLES,
  world,
  WORLD_PATH,
  type Hosted,
  type Role,
  type Workspace,
} from "./world";

async function reusable(instanceAdmin: APIRequestContext): Promise<boolean> {
  if (!existsSync(WORLD_PATH)) return false;
  const { emails, workspace, hosted } = world();
  if (!workspace?.group || !hosted) return false;
  try {
    const { members = [] } = await admin<{ members?: { email: string; role: string }[] }>(
      instanceAdmin,
      "MemberService/ListMembers",
      { parent: `projects/${workspace.project}` },
    );
    return ROLES.every((role) =>
      members.some((member) => member.email === emails[role] && member.role === memberRole(role)),
    );
  } catch {
    return false;
  }
}

async function createWorkspace(instanceAdmin: APIRequestContext): Promise<Workspace> {
  const { project } = await dashboard<{ project: { name: string } }>(
    instanceAdmin,
    "ProjectService/CreateProject",
    { project: { displayName: "E2E" } },
  );
  const api = await productApi({ admin: instanceAdmin, name: project.name });
  const email = uniqueEmail("user");
  const { user } = await api.call<{ user: { name: string } }>("UserService/CreateUser", {
    user: {},
    email,
    emailVerified: true,
  });
  await api.call("FlowService/CreateFlow", { intent: "FLOW_INTENT_SIGN_IN", email });
  await api.dispose();
  const { group } = await admin<{ group: { name: string } }>(
    instanceAdmin,
    "ProjectGroupService/CreateProjectGroup",
    {
      parent: project.name,
      group: { displayName: "Staff", description: "Everyone on the payroll." },
    },
  );
  await admin(instanceAdmin, "ProjectGroupService/AddProjectGroupMembers", {
    group: group.name,
    users: [user.name],
  });
  return {
    project: lastSegment(project.name),
    user: lastSegment(user.name),
    group: lastSegment(group.name),
  };
}

async function createHosted(
  instanceAdmin: APIRequestContext,
  workspace: Workspace,
): Promise<Hosted> {
  const name = `projects/${workspace.project}`;
  const { project } = await admin<{ project: { issuer: string } }>(
    instanceAdmin,
    "ProjectService/GetProject",
    { name },
  );
  const access = { admin: instanceAdmin, name, issuer: project.issuer };
  return {
    issuer: project.issuer,
    web: (await hostedClient(access)).id,
    native: (await nativeClient(access)).id,
  };
}

async function join(
  instanceAdmin: APIRequestContext,
  workspace: Workspace,
  role: Role,
  email: string,
) {
  await admin(instanceAdmin, "MemberService/CreateInvitation", {
    parent: `projects/${workspace.project}`,
    invitation: { email, role: memberRole(role) },
  });
  const context = await dashboardContext();
  await signIn(context, email);
  await acceptInvitations(context);
  await signOut(context);
}

async function createWorld(instanceAdmin: APIRequestContext) {
  const emails = Object.fromEntries(ROLES.map((role) => [role, uniqueEmail(role)])) as Record<
    Role,
    string
  >;
  const workspace = await createWorkspace(instanceAdmin);
  const hosted = await createHosted(instanceAdmin, workspace);
  for (const role of ROLES) await join(instanceAdmin, workspace, role, emails[role]);
  mkdirSync(dirname(WORLD_PATH), { recursive: true });
  writeFileSync(WORLD_PATH, JSON.stringify({ emails, workspace, hosted }, null, 2));
}

setup("a project with a member of each role, and no hourly limit in reach", async () => {
  execFileSync("just", ["lift-system-limits"], { cwd: REPO_ROOT, stdio: "inherit" });
  const instanceAdmin = await signedInContext(INSTANCE_ADMIN);
  if (!(await reusable(instanceAdmin))) await createWorld(instanceAdmin);
  await liftLimits(instanceAdmin, `projects/${world().workspace.project}`);
  await signOut(instanceAdmin);
});
