import {
  admin,
  dashboard,
  dashboardContext,
  INSTANCE_ADMIN,
  lastSegment,
  liftLimits,
  type ProjectAccess,
} from "./api";
import { uniqueEmail } from "./mail";
import { expect, test as base } from "./world";

export type Scratch = ProjectAccess & {
  issuer: string;
  path: (page: string) => string;
};

export type Limits = "lifted" | "default";

export async function useScratch(
  instanceAdminState: string,
  displayName: string,
  limits: Limits,
  use: (scratch: Scratch) => Promise<void>,
): Promise<void> {
  const context = await dashboardContext(instanceAdminState);
  const { project } = await dashboard<{ project: { name: string; issuer: string } }>(
    context,
    "ProjectService/CreateProject",
    { project: { displayName } },
  );
  if (limits === "lifted") await liftLimits(context, project.name);
  await use({
    admin: context,
    name: project.name,
    issuer: project.issuer,
    path: (page) => `/dashboard/projects/${lastSegment(project.name)}${page}`,
  });
  await admin(context, "ProjectService/DeleteProject", { name: project.name });
  await context.dispose();
}

export const test = base.extend<{ scratch: Scratch; limits: Limits }>({
  actor: "instance-admin",
  limits: ["lifted", { option: true }],
  scratch: async ({ browserName, limits, signedIn }, use) => {
    await useScratch(
      await signedIn(INSTANCE_ADMIN),
      `E2E ${browserName} ${crypto.randomUUID().slice(0, 8)}`,
      limits,
      use,
    );
  },
});

export async function createUser(
  project: ProjectAccess,
  who: string | { email: string; displayName?: string },
): Promise<{ name: string; email: string }> {
  const { email, displayName } =
    typeof who === "string" ? { email: uniqueEmail(who), displayName: undefined } : who;
  const { user } = await admin<{ user: { name: string } }>(
    project.admin,
    "ProjectUserService/CreateProjectUser",
    {
      parent: project.name,
      request: { user: displayName ? { displayName } : {}, email, emailVerified: true },
    },
  );
  return { name: user.name, email };
}

export { expect };
