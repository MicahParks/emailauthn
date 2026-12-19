import { execFileSync } from "node:child_process";
import { resolve } from "node:path";

import { expect, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import {
  admin,
  dashboard,
  INSTANCE_ADMIN,
  ORIGIN,
  REPO_ROOT,
  update,
  type ProductApi,
} from "./api";
import {
  capture,
  cropOf,
  isPage,
  SCHEMES,
  setScheme,
  settle,
  targetPage,
  toWebp,
  write,
  type Scheme,
  type Target,
} from "./capture";
import { capturedEmail } from "./hosted";
import { useScratch, type Limits, type Scratch } from "./scratch";
import { scrub, type ScrubOptions } from "./scrub";
import { test as base } from "./session";

const UI_SDK = resolve(REPO_ROOT, "clients/web/src/index.ts");
const STEP = 2_000;

export const PROJECT = "Acme";
export const SAMPLE = "http://localhost:5173";
export const NOW = new Date("2026-12-01T15:04:59Z");

export const SIGN_IN = "<emailauthn-sign-in></emailauthn-sign-in>";
export const USER_BUTTON = "<emailauthn-user-button show-email></emailauthn-user-button>";

const PROVIDERS = [
  ["google", "SOCIAL_PROVIDER_KIND_GOOGLE"],
  ["github", "SOCIAL_PROVIDER_KIND_GITHUB"],
] as const;

const TIMESTAMP = /"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z)"/g;

type ShotOptions = ScrubOptions & {
  pad?: number;
  schemes?: readonly Scheme[];
  keepFocus?: boolean;
};

export type Shoot = (target: Target, name: string, options?: ShotOptions) => Promise<void>;

export type Rewrite = (method: string, edit: (body: any) => unknown) => void;

export type Stamped = { name: string; createTime: string };

export function section(page: Page, title: string): Locator {
  return page
    .locator("wa-card")
    .filter({ has: page.getByRole("heading", { level: 2, name: title, exact: true }) });
}

export function drawer(page: Page): Locator {
  return page.locator("wa-drawer[open]").locator('[part~="dialog"]');
}

export function dialog(page: Page): Locator {
  return page.locator("wa-dialog[open]").locator('[part~="dialog"]');
}

export async function each(locator: Locator, count?: number): Promise<Locator[]> {
  return Array.from({ length: count ?? (await locator.count()) }, (_, i) => locator.nth(i));
}

export function content(page: Page, count?: number): Promise<Locator[]> {
  return each(page.locator("main > *:visible"), count);
}

export async function tall(page: Page): Promise<void> {
  const height = await page.evaluate(() => document.documentElement.scrollHeight);
  await page.setViewportSize({ width: 1280, height: Math.max(900, height) });
}

export function signInElement(sample: Page): Locator {
  return sample.locator("emailauthn-sign-in");
}

export async function publishableKey(scratch: Scratch): Promise<string> {
  const { apiKey } = await admin<{ apiKey: { secret: string } }>(
    scratch.admin,
    "ApiKeyService/CreateApiKey",
    {
      parent: scratch.name,
      apiKey: { displayName: "Web", kind: "API_KEY_KIND_PUBLISHABLE" },
    },
  );
  await update(scratch, "project", { allowedOrigins: [SAMPLE] });
  return apiKey.secret;
}

export async function samplePage(page: Page, key: string, body: string, style = ""): Promise<Page> {
  await page.request.get("/app/signin/SignIn.tsx");
  await page.context().grantPermissions(["local-network-access"], { origin: SAMPLE });
  const sample = await page.context().newPage();
  await sample.route(`${SAMPLE}/**`, (route) =>
    route.fulfill({
      contentType: "text/html",
      body: `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>My app</title>
    <style>
      :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
      body { margin: 0; padding: 2rem; display: flex; flex-direction: column; align-items: center; gap: 1.5rem; }
      emailauthn-sign-in, emailauthn-user-profile { width: 100%; max-width: 24rem; }
      ${style}
    </style>
    <script type="module">
      import { configure } from "${ORIGIN}/@fs${UI_SDK}";
      configure({ baseUrl: "${ORIGIN}/api", publishableKey: "${key}" });
    </script>
  </head>
  <body>
    ${body}
  </body>
</html>`,
    }),
  );
  await sample.goto(`${SAMPLE}/`);
  return sample;
}

export async function customerPage(
  page: Page,
  scratch: Scratch,
  body: string,
  options: { policy?: Record<string, unknown>; providers?: number; style?: string } = {},
): Promise<Page> {
  const policy = options.policy ?? {};
  if (Object.keys(policy).length > 0) await update(scratch, "signInPolicy", policy);
  for (const [id, kind] of PROVIDERS.slice(0, options.providers ?? 0)) {
    await admin(scratch.admin, "SocialProviderService/CreateSocialProvider", {
      parent: scratch.name,
      socialProvider: {
        id,
        kind,
        enabled: true,
        clientId: `acme-${id}`,
        clientSecret: `acme-${id}-client-secret`,
      },
    });
  }
  return samplePage(page, await publishableKey(scratch), body, options.style);
}

async function emailCount(scratch: Scratch, email: string): Promise<number> {
  const { emailMessages } = await admin<{ emailMessages?: unknown[] }>(
    scratch.admin,
    "EmailMessageService/ListEmailMessages",
    { parent: scratch.name, toContains: email },
  );
  return emailMessages?.length ?? 0;
}

export async function signInWithCode(
  scratch: Scratch,
  api: ProductApi,
  email: string,
  origin: { endUserIpAddress: string; endUserAgent: string },
): Promise<string> {
  const before = await emailCount(scratch, email);
  const { flow } = await api.call<{ flow: { name: string } }>("FlowService/CreateFlow", {
    intent: "FLOW_INTENT_SIGN_IN",
    email,
    sendEmail: {},
    ...origin,
  });
  await expect.poll(() => emailCount(scratch, email)).toBe(before + 1);
  const { code } = await capturedEmail(scratch.admin, scratch.name, email);
  const { result } = await api.call<{ result: { user: { name: string } } }>(
    "FlowService/AdvanceFlow",
    { name: flow.name, input: { emailCode: code }, ...origin },
  );
  return result.user.name;
}

export async function systemEmailsTo(
  instanceAdmin: APIRequestContext,
  email: string,
): Promise<Stamped[]> {
  const { emailMessages } = await dashboard<{ emailMessages?: Stamped[] }>(
    instanceAdmin,
    "EmailMessageService/ListSystemEmailMessages",
    { toContains: email },
  );
  return emailMessages ?? [];
}

export function pinByRank<T extends Stamped>(items: Stamped[]): (item: T) => T {
  const times = new Map(
    items.map((item, rank) => [
      item.name,
      new Date(NOW.getTime() - (rank + 1) * STEP).toISOString(),
    ]),
  );
  return (item) => ({ ...item, createTime: times.get(item.name) ?? item.createTime });
}

export function pinEmails(
  rewrite: Rewrite,
  [list, get]: [string, string],
  emails: Stamped[],
  keep?: Set<string>,
): void {
  const pin = pinByRank(emails);
  rewrite(list, (body) => ({
    ...body,
    emailMessages: (body.emailMessages ?? [])
      .filter((email: Stamped) => !keep || keep.has(email.name))
      .map(pin),
    nextPageToken: keep ? "" : body.nextPageToken,
  }));
  rewrite(get, (body) => ({ ...body, emailMessage: pin(body.emailMessage) }));
}

function atNow(json: string, now: number): string {
  return json.replace(TIMESTAMP, (_, time: string) => {
    const offset = Date.parse(time) - now;
    const moved =
      offset < 0 ? Math.ceil(offset / 60_000) * 60_000 : Math.round(offset / 1000) * 1000;
    return `"${new Date(NOW.getTime() + moved).toISOString()}"`;
  });
}

function fromNow(json: string, now: number): string {
  return json.replace(
    TIMESTAMP,
    (_, time: string) => `"${new Date(now + Date.parse(time) - NOW.getTime()).toISOString()}"`,
  );
}

type Fixtures = {
  shoot: Shoot;
  rewrite: Rewrite;
  rewrites: Map<string, (body: any) => unknown>;
  adminState: string;
  scratch: Scratch;
  limits: Limits;
};
type WorkerFixtures = {
  encode: (png: Buffer) => Promise<Buffer>;
  adminSession: () => Promise<string>;
};

export const test = base.extend<Fixtures, WorkerFixtures>({
  adminSession: [
    async ({ signedIn }, use) => {
      execFileSync("just", ["lift-system-limits"], { cwd: REPO_ROOT, stdio: "ignore" });
      await use(() => signedIn(INSTANCE_ADMIN));
    },
    { scope: "worker" },
  ],
  adminState: async ({ adminSession }, use) => {
    await use(await adminSession());
  },
  storageState: async ({ adminState }, use) => {
    await use(adminState);
  },
  limits: ["lifted", { option: true }],
  scratch: async ({ adminState, limits }, use) => {
    await useScratch(adminState, PROJECT, limits, use);
  },
  encode: [
    async ({ browser }, use) => {
      const page = await browser.newPage();
      await use((png) => toWebp(page, png));
      await page.close();
    },
    { scope: "worker" },
  ],
  rewrites: async ({}, use) => {
    await use(new Map());
  },
  rewrite: async ({ rewrites }, use) => {
    await use((method, edit) => {
      rewrites.set(method, edit);
    });
  },
  page: async ({ page, rewrites }, use) => {
    await page.clock.setFixedTime(NOW);
    await page.context().routeWebSocket(/^ws:\/\/localhost:5176\//, () => {});
    await page.context().route("**/api/emailauthn.**", async (route) => {
      const sent = route.request().postData();
      const response = await route.fetch(sent ? { postData: fromNow(sent, Date.now()) } : {});
      if (!(response.headers()["content-type"] ?? "").includes("json")) {
        await route.fulfill({ response });
        return;
      }
      let body = atNow(await response.text(), Date.now());
      const method = new URL(route.request().url()).pathname.split(".").pop() ?? "";
      for (const [suffix, edit] of rewrites) {
        if (method.endsWith(suffix) && response.ok()) body = JSON.stringify(edit(JSON.parse(body)));
      }
      await route.fulfill({ response, body });
    });
    await use(page);
  },
  shoot: async ({ encode }, use, info) => {
    const tokens = new Map<string, string>();
    await use(async (target, name, options = {}) => {
      const page = targetPage(target);
      const pad = options.pad ?? 8;
      for (const scheme of options.schemes ?? SCHEMES) {
        await setScheme(page, scheme);
        await settle(page, options.keepFocus);
        await scrub(page, await cropOf(page, target, pad), name, tokens, options);
        const png = await capture(
          page,
          isPage(target) ? undefined : await cropOf(page, target, pad),
        );
        write(name, scheme, await encode(png));
      }
      await setScheme(page, "light");
      info.annotations.push({ type: "shot", description: name });
    });
  },
});

export { productApi } from "./api";
export { capturedEmail, expect, type Scratch };
