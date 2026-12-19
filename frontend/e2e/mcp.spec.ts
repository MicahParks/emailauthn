import type { Page } from "@playwright/test";

import { signedInBrowserContext } from "./api";
import { sentCode, uniqueEmail } from "./mail";
import {
  accessibilityFailures,
  patchAnswer,
  refusal,
  requestDashboardCode,
  trackErrors,
} from "./pages";
import { expect, test, workspacePath } from "./world";

async function mcpOff(page: Page): Promise<void> {
  await patchAnswer(page, "InstanceService/GetInstance", (body) => {
    body.instance.mcp = {};
    return body;
  });
}

const AGENT = "https://agent.example";
const CONNECTIONS = "**/api/emailauthn.dashboard.v1.ConnectionService";

const STALE_SIGN_IN = refusal(
  "failed_precondition",
  "REAUTHENTICATION_REQUIRED",
  "sign in again first",
  { required_aal: "1", max_age_seconds: "600" },
);

const overview = () => workspacePath("/dashboard/projects/:project");
const agentPanel = (page: Page) => page.getByRole("heading", { name: "Set up a coding agent" });
const mcpUrl = (page: Page) => page.getByText(/^http.*\/mcp$/);

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test.describe("as an instance admin", () => {
  test.use({ actor: "instance-admin" });

  test("the Instance page shows the dev instance's MCP server on, read-only", async ({ page }) => {
    await page.goto("/dashboard/instance");
    await expect(page.getByRole("heading", { name: "MCP server" })).toBeVisible();
    await expect(page.getByText("On", { exact: true })).toBeVisible();
    await expect(mcpUrl(page)).toBeVisible();
    await expect(page.getByText("EMAILAUTHN_MCP_ENABLED", { exact: true })).toBeVisible();
    await expect(page.getByText("to turn the MCP server off.")).toBeVisible();
    await expect(page.getByText("a change takes effect at the next restart").last()).toBeVisible();
    await expect(page.getByRole("switch")).toHaveCount(0);
  });

  test("off, the Instance page says how to turn it on", async ({ page }) => {
    await mcpOff(page);
    await page.goto("/dashboard/instance");
    await expect(page.getByRole("heading", { name: "MCP server" })).toBeVisible();
    await expect(page.getByText("Off", { exact: true })).toBeVisible();
    await expect(page.getByText("/mcp and its OAuth endpoints answer 404")).toBeVisible();
    await expect(page.getByText("to turn the MCP server on.")).toBeVisible();
    await expect(mcpUrl(page)).toHaveCount(0);
    await expect(page.getByRole("switch")).toHaveCount(0);
  });

  test("while it is off, the agent panel names the variable that turns it on", async ({ page }) => {
    await mcpOff(page);
    await page.goto(overview());
    await expect(agentPanel(page)).toBeVisible();
    await expect(page.getByText("This instance's MCP server is off.")).toBeVisible();
    await expect(page.getByText("EMAILAUTHN_MCP_ENABLED=true")).toBeVisible();
    await expect(page.getByText("Starter prompt", { exact: true })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Turn on MCP" })).toHaveCount(0);
  });
});

test.describe("as a member", () => {
  test.use({ actor: "owner" });

  test("while it is off, there is no agent setup", async ({ page }) => {
    await mcpOff(page);
    await page.goto(overview());
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(agentPanel(page)).toHaveCount(0);
    await page.goto("/dashboard/account");
    await expect(page.getByRole("heading", { level: 1, name: "Account" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Connections" })).toHaveCount(0);
  });

  test("while it is on, the agent panel names the server", async ({ page }) => {
    await page.goto(overview());
    await expect(agentPanel(page)).toBeVisible();
    await expect(page.getByText("Starter prompt", { exact: true })).toBeVisible();
    await expect(mcpUrl(page)).toBeVisible();
  });
});

test("an approval refused for an old sign-in leads through a new one and back to the request", async ({
  browser,
  invite,
}) => {
  const email = uniqueEmail("consent");
  await invite(email, "viewer");
  const context = await signedInBrowserContext(browser, email);
  const page = await context.newPage();
  const errors = trackErrors(page);
  const request = crypto.randomUUID();
  let recent = false;
  const approvals: string[] = [];
  await context.route(`${CONNECTIONS}/GetAuthorization`, (route) =>
    route.fulfill({
      json: {
        authorization: {
          name: `authorizations/${request}`,
          clientId: `${AGENT}/client.json`,
          clientName: "Example Agent",
          redirectUri: `${AGENT}/callback`,
          scopes: ["CONNECTION_SCOPE_READ", "CONNECTION_SCOPE_WRITE"],
        },
      },
    }),
  );
  await context.route(`${CONNECTIONS}/ApproveAuthorization`, (route) => {
    approvals.push(route.request().postDataJSON().name);
    return recent
      ? route.fulfill({ json: { redirectUri: `${AGENT}/callback?code=c0de&state=st4te` } })
      : route.fulfill({ status: 400, json: STALE_SIGN_IN });
  });
  await context.route(`${AGENT}/**`, (route) =>
    route.fulfill({ contentType: "text/html", body: "<title>Example Agent</title>" }),
  );

  await page.goto(`/dashboard/connect?request=${request}`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Connect Example Agent" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Allow" }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "Sign in again first. Example Agent is connected only within 10 minutes of signing in, so a browser left open cannot do it.",
  );
  await expect(page.getByText("Signing in brings you back to this request")).toBeVisible();
  await expect(page.getByRole("button", { name: "Allow" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Deny" })).toBeEnabled();
  await expect(page.getByRole("button", { name: "Sign in again" })).toBeFocused();
  expect(await accessibilityFailures(page)).toEqual([]);

  await page.getByRole("button", { name: "Sign in again" }).click();
  await expect(page).toHaveURL(
    new RegExp(`/login\\?next=%2Fdashboard%2Fconnect%3Frequest%3D${request}$`),
  );
  const offset = await requestDashboardCode(page, email);
  await expect(page.getByText("a code is in the server's log")).toBeVisible();
  await page.keyboard.type(await sentCode(email, offset));
  await expect(
    page.getByRole("heading", { level: 1, name: "Connect Example Agent" }),
  ).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/dashboard/connect\\?request=${request}$`));
  await expect(page.getByRole("alert")).toHaveCount(0);

  recent = true;
  await page.getByRole("button", { name: "Allow" }).click();
  await page.waitForURL(`${AGENT}/callback?code=c0de&state=st4te`);
  expect(approvals).toEqual([`authorizations/${request}`, `authorizations/${request}`]);
  expect(errors).toEqual([]);
  await context.close();
});
