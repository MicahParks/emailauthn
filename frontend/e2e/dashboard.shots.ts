import { createHash, randomBytes } from "node:crypto";

import { request, type APIRequestContext, type Page } from "@playwright/test";

import { acceptInvitations, admin, dashboard, dashboardContext, ORIGIN, update } from "./api";
import { openDialog, openPage } from "./pages";
import {
  capturedEmail,
  content,
  dialog,
  each,
  expect,
  NOW,
  productApi,
  section,
  systemEmailsTo,
  tall,
  test,
  type Rewrite,
  type Scratch,
} from "./shots";
import { memberRole, type Role } from "./world";

const BROWSER =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36";
const CLAUDE_CODE = "https://claude.ai/oauth/claude-code-client-metadata";
const CALLBACK = "http://localhost:33418/callback";
const HOUR = 3_600_000;
const DAY = 24 * HOUR;
const VERIFY_AFTER_MS = 2_200;

function onlyScratch(rewrite: Rewrite, scratch: Scratch) {
  rewrite("ProjectService/ListProjects", (body) => ({
    ...body,
    projects: (body.projects ?? []).filter(
      (project: { name: string }) => project.name === scratch.name,
    ),
    nextPageToken: "",
  }));
}

async function stillCharts(page: Page) {
  await page
    .locator("wa-line-chart, wa-bar-chart")
    .evaluateAll((charts) =>
      charts.forEach(
        (chart) => ((chart as HTMLElement & { withoutAnimation: boolean }).withoutAnimation = true),
      ),
    );
}

function alignBuckets(body: { points?: { time: string }[] }) {
  const points = body.points ?? [];
  const hourly = points.length === 24 || points.length === 25;
  const step = hourly ? HOUR : DAY;
  const buckets = hourly
    ? 24
    : [7, 30, 90].find((count) => count === points.length || count === points.length - 1);
  const offset = Date.now() % step;
  const current = Math.floor(NOW.getTime() / step) * step;
  const pinned = points
    .map((point) => ({
      ...point,
      time: new Date(
        current + Math.round((Date.parse(point.time) - NOW.getTime() + offset) / step) * step,
      ).toISOString(),
    }))
    .filter((point) => Date.parse(point.time) <= current);
  return { ...body, points: pinned.slice(-(buckets ?? pinned.length)) };
}

async function signInFresh(instanceAdmin: APIRequestContext, email: string) {
  const list = () => systemEmailsTo(instanceAdmin, email);
  const before = (await list()).length;
  const context = await dashboardContext();
  const { signIn } = await dashboard<{ signIn: { name: string } }>(
    context,
    "SignInService/CreateSignIn",
    { intent: "FLOW_INTENT_SIGN_IN", email, locale: "en" },
  );
  let name = "";
  await expect
    .poll(async () => {
      const messages = await list();
      name = messages[0]?.name ?? "";
      return messages.length;
    })
    .toBeGreaterThan(before);
  const { emailMessage } = await dashboard<{ emailMessage: { code: string } }>(
    instanceAdmin,
    "EmailMessageService/GetSystemEmailMessage",
    { name },
  );
  await dashboard(context, "SignInService/AdvanceSignIn", {
    name: signIn.name,
    input: { emailCode: emailMessage.code },
  });
  return context;
}

async function member(scratch: Scratch, email: string, role: Role) {
  try {
    await admin(scratch.admin, "MemberService/CreateMember", {
      parent: scratch.name,
      member: { email, role: memberRole(role) },
    });
    return;
  } catch (error) {
    if (!String(error).includes("404")) throw error;
  }
  await admin(scratch.admin, "MemberService/CreateInvitation", {
    parent: scratch.name,
    invitation: { email, role: memberRole(role) },
  });
  const account = await signInFresh(scratch.admin, email);
  await acceptInvitations(account);
  await account.dispose();
}

test("the Projects page, the Instance page, and the account page", async ({
  page,
  scratch,
  rewrite,
  shoot,
}) => {
  onlyScratch(rewrite, scratch);
  rewrite("PersonalAccessTokenService/ListPersonalAccessTokens", (body) => ({
    ...body,
    personalAccessTokens: [],
  }));
  rewrite("ConnectionService/ListConnections", (body) => ({ ...body, connections: [] }));

  await openPage(page, "/dashboard");
  await expect(page.getByRole("heading", { level: 2, name: "Acme" })).toBeVisible();
  await shoot(await content(page), "manage/dashboard/projects");
  await shoot(
    [page.locator("aside > a").first(), page.getByRole("note"), page.locator("main > header")],
    "manage/dashboard/local-mode",
    { pad: 0 },
  );

  await openPage(page, "/dashboard/instance");
  await expect(page.getByRole("heading", { name: "MCP server" })).toBeVisible();
  await shoot([page.locator("main > header"), section(page, "About")], "manage/dashboard/instance");

  await page.setViewportSize({ width: 1280, height: 900 });
  await openPage(page, "/dashboard/account");
  await expect(section(page, "Projects").getByText("Acme")).toBeVisible();
  await expect(section(page, "Connections").getByText("No agents connected")).toBeVisible();
  await tall(page);
  await shoot((await content(page)).slice(0, 4), "manage/dashboard/account");
});

test("the bootstrap token warning", async ({ page, scratch, rewrite, shoot }) => {
  onlyScratch(rewrite, scratch);
  rewrite("InstanceService/GetInstance", (body) => ({
    ...body,
    instance: { ...body.instance, bootstrapTokenSet: true },
  }));
  await openPage(page, "/dashboard");
  const warning = page.locator("wa-callout").filter({
    hasText: "This instance still accepts its bootstrap token.",
  });
  await expect(warning).toBeVisible();
  await shoot([page.locator("main > header"), warning], "self-hosting/bootstrap-token/warning");
});

test("a project's sidebar and Overview, with a week of sign-ins", async ({
  page,
  scratch,
  rewrite,
  shoot,
}) => {
  onlyScratch(rewrite, scratch);
  rewrite("AnalyticsService/GetAnalytics", alignBuckets);
  await update(scratch, "project", { redirectUris: ["https://app.example.com/callback"] });
  const api = await productApi(scratch, "Backend");
  const origin = { endUserIpAddress: "203.0.113.7", endUserAgent: BROWSER };
  const verified = [
    "ada@example.com",
    "grace@example.com",
    "alan@example.com",
    "margaret@example.com",
    "katherine@example.com",
    "edsger@example.com",
  ];
  const abandoned = ["barbara@example.com", "dennis@example.com"];
  await Promise.all(
    [...verified, ...abandoned].map(async (email) => {
      const started = Date.now();
      const { flow } = await api.call<{ flow: { name: string } }>("FlowService/CreateFlow", {
        intent: "FLOW_INTENT_SIGN_IN",
        email,
        sendEmail: {},
        ...origin,
      });
      const { code } = await capturedEmail(scratch.admin, scratch.name, email);
      if (!verified.includes(email)) return;
      await new Promise((done) => setTimeout(done, started + VERIFY_AFTER_MS - Date.now()));
      await api.call("FlowService/AdvanceFlow", {
        name: flow.name,
        input: { emailCode: code },
        ...origin,
      });
    }),
  );
  await api.dispose();

  await openPage(page, scratch.path(""));
  await expect(page.getByText("6 of 8 challenges verified")).toBeVisible();
  await stillCharts(page);
  await shoot(page, "manage/dashboard/sidebar");
  await tall(page);
  const analytics = page.locator("main > [aria-busy]");
  await shoot(
    [analytics.locator("> div").first(), ...(await each(analytics.locator("wa-card")))],
    "manage/dashboard/overview",
  );
});

test("the Team page and the Add member dialog", async ({ page, scratch, shoot }) => {
  await member(scratch, "margaret@example.com", "owner");
  await member(scratch, "grace@example.com", "admin");
  await member(scratch, "ada@example.com", "developer");
  await admin(scratch.admin, "MemberService/CreateInvitation", {
    parent: scratch.name,
    invitation: { email: "alan@example.com", role: memberRole("viewer") },
  });

  await openPage(page, scratch.path("/team"));
  await expect(page.getByRole("table", { name: "Members" }).locator("tbody tr")).toHaveCount(3);
  await expect(page.getByRole("table", { name: "Invitations" })).toContainText("alan@example.com");
  await shoot(await content(page), "manage/roles/team");

  const open = openDialog(page);
  await expect(async () => {
    await page.getByRole("button", { name: "Add member" }).first().click();
    await expect(open.getByRole("textbox", { name: /^Email/ })).toBeVisible({ timeout: 1000 });
  }).toPass();
  await open.getByRole("textbox", { name: /^Email/ }).fill("katherine@example.com");
  await open.getByRole("radio", { name: /^Developer/ }).click();
  await shoot(dialog(page), "manage/roles/add-member", { pad: 0 });
});

test("a personal access token, created and shown once", async ({ page, scratch, shoot }) => {
  const email = "edsger@example.com";
  await member(scratch, email, "viewer");
  const account = await signInFresh(scratch.admin, email);
  try {
    const { cookies } = await account.storageState();
    await page.context().clearCookies();
    await page.context().addCookies(cookies);
    await openPage(page, "/dashboard/account");
    const tokens = section(page, "Access tokens");
    const open = openDialog(page);
    await expect(async () => {
      await tokens.getByRole("button", { name: "New token" }).click();
      await expect(open.getByRole("textbox", { name: /^Name/ })).toBeVisible({ timeout: 1000 });
    }).toPass();
    await open.getByRole("textbox", { name: /^Name/ }).fill("Terraform");
    await shoot(dialog(page), "manage/management-api/new-token", { pad: 0 });

    await open.getByRole("button", { name: "Create token" }).click();
    await expect(page.getByRole("heading", { name: "Token “Terraform” created" })).toBeVisible();
    await expect(openDialog(page)).toHaveCount(1);
    await shoot(dialog(page), "manage/management-api/token-created", { pad: 0 });
  } finally {
    const me = await dashboard<{ account: { name: string } }>(account, "AccountService/GetAccount");
    const { personalAccessTokens } = await admin<{
      personalAccessTokens?: { name: string }[];
    }>(account, "PersonalAccessTokenService/ListPersonalAccessTokens", {
      parent: me.account.name,
    });
    for (const token of personalAccessTokens ?? []) {
      await admin(account, "PersonalAccessTokenService/DeletePersonalAccessToken", {
        name: token.name,
      });
    }
    await account.dispose();
  }
});

test("connecting Claude Code, and the connection on the account page", async ({
  page,
  scratch,
  rewrite,
  shoot,
}) => {
  const online = await fetch(CLAUDE_CODE).then(
    (response) => response.ok,
    () => false,
  );
  test.skip(!online, "the instance reads Claude Code's client metadata from claude.ai");
  onlyScratch(rewrite, scratch);
  const started = Date.now();
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  const resource = `${ORIGIN}/mcp`;
  const oauth = await request.newContext({ baseURL: ORIGIN });
  let refreshToken = "";
  try {
    const query = new URLSearchParams({
      response_type: "code",
      client_id: CLAUDE_CODE,
      redirect_uri: CALLBACK,
      code_challenge: challenge,
      code_challenge_method: "S256",
      state: "shots",
      scope: "read write",
      resource,
    });
    await page.goto(`/api/oauth/authorize?${query}`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Connect Claude Code" }),
    ).toBeVisible();
    await shoot(page.locator("wa-card"), "manage/mcp/connect");

    await page.route(`${new URL(CALLBACK).origin}/**`, (route) =>
      route.fulfill({
        contentType: "text/html",
        body: "<!doctype html><title>Claude Code</title>",
      }),
    );
    await page.getByRole("button", { name: "Allow" }).click();
    await page.waitForURL(`${CALLBACK}?**`);
    const code = new URL(page.url()).searchParams.get("code") ?? "";
    const response = await oauth.post("/api/oauth/token", {
      form: {
        grant_type: "authorization_code",
        code,
        redirect_uri: CALLBACK,
        client_id: CLAUDE_CODE,
        code_verifier: verifier,
        resource,
      },
    });
    expect(response.ok()).toBe(true);
    refreshToken = ((await response.json()) as { refresh_token: string }).refresh_token;

    rewrite("ConnectionService/ListConnections", (body) => ({
      ...body,
      connections: (body.connections ?? []).filter(
        (connection: { clientId: string }) => connection.clientId === CLAUDE_CODE,
      ),
    }));
    await openPage(page, "/dashboard/account");
    const connections = section(page, "Connections");
    await expect(connections.getByRole("row").filter({ hasText: "Claude Code" })).toBeVisible();
    await shoot(connections, "manage/mcp/connections");
  } finally {
    if (refreshToken) {
      await oauth.post("/api/oauth/revoke", {
        form: { token: refreshToken, client_id: CLAUDE_CODE },
      });
    }
    await oauth.dispose();
    const { connections } = await dashboard<{
      connections?: { name: string; clientId: string; createTime: string }[];
    }>(scratch.admin, "ConnectionService/ListConnections");
    for (const connection of connections ?? []) {
      if (connection.clientId === CLAUDE_CODE && Date.parse(connection.createTime) >= started) {
        await dashboard(scratch.admin, "ConnectionService/DeleteConnection", {
          name: connection.name,
        });
      }
    }
  }
});
