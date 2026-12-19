import { resolve } from "node:path";

import {
  request,
  type APIRequestContext,
  type Browser,
  type BrowserContext,
} from "@playwright/test";

import { logOffset, sentCode } from "./mail";

export const ORIGIN = "http://localhost:5176";
export const INSTANCE_ADMIN = "owner@example.com";
export const REPO_ROOT = resolve(import.meta.dirname, "../..");

export type ProjectAccess = { admin: APIRequestContext; name: string };

export function dashboardContext(storageState?: string): Promise<APIRequestContext> {
  return request.newContext({
    baseURL: ORIGIN,
    extraHTTPHeaders: { Origin: ORIGIN },
    storageState,
  });
}

export function bearerContext(secret: string): Promise<APIRequestContext> {
  return request.newContext({
    baseURL: ORIGIN,
    extraHTTPHeaders: { Authorization: `Bearer ${secret}` },
  });
}

async function call<T>(
  context: APIRequestContext,
  method: string,
  body: object,
  headers?: Record<string, string>,
): Promise<T> {
  const response = await context.post(`/api/${method}`, { data: body, headers });
  if (!response.ok()) throw new Error(`${method}: ${response.status()} ${await response.text()}`);
  return (await response.json()) as T;
}

export function dashboard<T>(context: APIRequestContext, method: string, body: object = {}) {
  return call<T>(context, `emailauthn.dashboard.v1.${method}`, body);
}

export function admin<T>(context: APIRequestContext, method: string, body: object = {}) {
  return call<T>(context, `emailauthn.admin.v1.${method}`, body);
}

const SETTINGS = {
  project: "ProjectService/UpdateProject",
  signInPolicy: "SignInPolicyService/UpdateSignInPolicy",
  branding: "BrandingService/UpdateBranding",
  abuseRules: "AbuseRulesService/UpdateAbuseRules",
} as const;

export async function update(
  project: ProjectAccess,
  setting: keyof typeof SETTINGS,
  fields: Record<string, unknown>,
): Promise<void> {
  const name = setting === "project" ? project.name : `${project.name}/${setting}`;
  await admin(project.admin, SETTINGS[setting], {
    [setting]: { name, ...fields },
    updateMask: Object.keys(fields).join(","),
  });
}

const LIFTED = 10000;
const HOURLY_LIMITS = [
  "challengesPerEmailPerHour",
  "challengesPerIpPerHour",
  "failedSignInsPerIpPerHour",
] as const;

export async function liftLimits(context: APIRequestContext, project: string): Promise<void> {
  const { abuseRules } = await admin<{
    abuseRules: Record<(typeof HOURLY_LIMITS)[number], number>;
  }>(context, "AbuseRulesService/GetAbuseRules", { name: `${project}/abuseRules` });
  if (HOURLY_LIMITS.every((limit) => abuseRules[limit] === LIFTED)) return;
  await update(
    { admin: context, name: project },
    "abuseRules",
    Object.fromEntries(HOURLY_LIMITS.map((limit) => [limit, LIFTED])),
  );
}

export type ProductApi = {
  call: <T>(method: string, body: object) => Promise<T>;
  dispose: () => Promise<void>;
};

export async function productApi(project: ProjectAccess, displayName = "e2e"): Promise<ProductApi> {
  const { apiKey } = await admin<{ apiKey: { secret: string } }>(
    project.admin,
    "ApiKeyService/CreateApiKey",
    { parent: project.name, apiKey: { displayName, kind: "API_KEY_KIND_SECRET" } },
  );
  const backend = await bearerContext(apiKey.secret);
  return {
    call: <T>(method: string, body: object) => call<T>(backend, `emailauthn.v1.${method}`, body),
    dispose: () => backend.dispose(),
  };
}

export async function signIn(context: APIRequestContext, email: string): Promise<void> {
  const offset = await logOffset();
  const { signIn } = await dashboard<{ signIn: { name: string } }>(
    context,
    "SignInService/CreateSignIn",
    { intent: "FLOW_INTENT_SIGN_IN", email, locale: "en" },
  );
  const code = await sentCode(email, offset);
  await dashboard(context, "SignInService/AdvanceSignIn", {
    name: signIn.name,
    input: { emailCode: code },
  });
}

export async function signedInBrowserContext(
  browser: Browser,
  email: string,
): Promise<BrowserContext> {
  const account = await dashboardContext();
  await signIn(account, email);
  const context = await browser.newContext({ storageState: await account.storageState() });
  await account.dispose();
  return context;
}

export async function acceptInvitations(context: APIRequestContext): Promise<string> {
  const { account, invitations } = await dashboard<{
    account: { name: string };
    invitations: { name: string }[];
  }>(context, "AccountService/GetAccount");
  for (const invitation of invitations) {
    await dashboard(context, "InvitationService/AcceptInvitation", { name: invitation.name });
  }
  return account.name;
}

export async function deleteProjectsNamed(
  instanceAdmin: APIRequestContext,
  displayName: string,
): Promise<void> {
  let pageToken = "";
  do {
    const page = await admin<{
      projects?: { name: string; displayName: string }[];
      nextPageToken?: string;
    }>(instanceAdmin, "ProjectService/ListProjects", { pageSize: 200, pageToken });
    for (const project of page.projects ?? []) {
      if (project.displayName === displayName) {
        await admin(instanceAdmin, "ProjectService/DeleteProject", { name: project.name });
      }
    }
    pageToken = page.nextPageToken ?? "";
  } while (pageToken !== "");
}

export function lastSegment(name: string): string {
  return name.slice(name.lastIndexOf("/") + 1);
}
