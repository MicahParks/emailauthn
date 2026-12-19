import { expect, test } from "@playwright/test";

import { trackErrors } from "../e2e/pages";
import { ORIGIN } from "../playwright.setup.config";
import {
  ADMIN,
  built,
  entries,
  fillEmail,
  fillUrl,
  fromUrlToReview,
  LOADED_ORIGIN,
  pick,
  proceed,
  PUBLIC_URL,
  RESEND_KEY,
  revealEnv,
  row,
  save,
  start,
  title,
  nextSteps,
  panel,
  tick,
  TOKEN,
  toLocalReview,
  toPath,
  type,
  withBootstrapToken,
} from "./steps";

test("local mode goes from the license to its two files", async ({ page }) => {
  const errors = trackErrors(page);
  await toLocalReview(page);
  await expect(page).toHaveURL(/\/setup\/review$/);
  await expect(row(page, "EMAILAUTHN_PUBLIC_URL")).toContainText("http://localhost:8080");
  await expect(row(page, "EMAILAUTHN_LICENSE_FREE")).toContainText("community");

  await proceed(page, "files");
  await expect(page.getByRole("heading", { name: /^emailauthn-.+-local\.zip$/ })).toBeVisible();
  await expect(nextSteps(page).getByRole("heading", { name: "Start it" })).toBeVisible();
  await expect(nextSteps(page).getByText("docker compose up -d")).toBeVisible();
  await expect(nextSteps(page)).toContainText("every email is kept in the dashboard's email log");

  const download = await save(page);
  expect(download.suggestedFilename()).toMatch(/^emailauthn-.+-local\.zip$/);
  expect(await entries(download)).toEqual(["compose.yaml", ".env", "README.md"]);
  await expect(page.getByRole("status")).toContainText("Downloaded");
  expect(errors).toEqual([]);
});

test("manual Compose with Caddy generates its secrets and keeps them hidden", async ({ page }) => {
  const errors = trackErrors(page);
  const elsewhere: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.protocol.startsWith("http") && url.origin !== ORIGIN) {
      elsewhere.push(request.url());
    }
  });
  await toPath(page);
  await expect(page.getByRole("radio", { name: /^Manual/ })).toBeChecked();
  await expect(page.getByRole("radio", { name: /^Docker Compose/ })).toBeChecked();
  await proceed(page, "url");
  await expect(page.getByRole("radio", { name: /^Caddy/ })).toBeChecked();
  await fromUrlToReview(page);

  await expect(row(page, "EMAILAUTHN_PUBLIC_URL")).toContainText(PUBLIC_URL);
  await expect(row(page, "EMAILAUTHN_ADMINS")).toContainText(ADMIN);
  await expect(row(page, "EMAILAUTHN_ENCRYPTION_KEYS")).toContainText("Generated");
  await expect(row(page, "POSTGRES_PASSWORD")).toContainText("Generated");
  await expect(page.getByText(RESEND_KEY)).toHaveCount(0);
  await page.getByRole("button", { name: "Show Resend API key" }).click();
  await expect(row(page, "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY")).toContainText(RESEND_KEY);

  await proceed(page, "files");
  await expect(nextSteps(page)).toContainText("Point the domain at the server");
  await expect(nextSteps(page)).toContainText("Create a DNS record for auth.example.com");
  await expect(page.getByText(RESEND_KEY)).toHaveCount(0);
  const download = await save(page);
  expect(download.suggestedFilename()).toMatch(/^emailauthn-.+-production\.zip$/);
  expect(await entries(download)).toEqual(["compose.yaml", "Caddyfile", ".env", "README.md"]);

  const env = await revealEnv(page, () =>
    expect(page.getByText("This file holds secrets")).toBeVisible(),
  );
  await expect(env).toContainText(`EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY=${RESEND_KEY}`);
  expect(elsewhere).toEqual([]);
  expect(errors).toEqual([]);
});

test("infrastructure as code builds only the picked targets and leaves secrets to supply", async ({
  page,
}) => {
  const errors = trackErrors(page);
  await toPath(page);
  await pick(page, "Infrastructure as code");
  await tick(page, "Helm");
  await tick(page, "Fly.io");
  await proceed(page, "url");
  await expect(page.getByRole("radio", { name: /^Caddy/ })).toBeDisabled();
  await expect(page.getByRole("radio", { name: /^A reverse proxy I run/ })).toBeChecked();
  await fillUrl(page);
  await proceed(page, "database");
  await expect(page.getByRole("radio", { name: /^PostgreSQL in the Compose file/ })).toBeDisabled();
  await expect(page.getByText("supply it from your secrets manager")).toBeVisible();
  await proceed(page, "email");
  await fillEmail(page, "");
  await proceed(page, "admin");
  await type(page, "ADMINS", ADMIN);
  await proceed(page, "security");
  await proceed(page, "review");
  await built(page);

  await expect(row(page, "EMAILAUTHN_DATABASE_URL")).toContainText("You supply");
  await expect(row(page, "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY")).toContainText("You supply");
  await expect(row(page, "EMAILAUTHN_ENCRYPTION_KEYS")).toContainText("Generated");

  await proceed(page, "files");
  await expect(nextSteps(page)).toContainText("Store the secrets");
  await expect(page.getByText("helm/emailauthn/", { exact: true })).toBeVisible();
  const download = await save(page);
  expect(download.suggestedFilename()).toMatch(/^emailauthn-.+-iac\.zip$/);
  const names = await entries(download);
  expect(names).toEqual(
    expect.arrayContaining([
      "variables.env",
      "secrets.env",
      "helm/values.yaml",
      "helm/emailauthn/Chart.yaml",
      "fly/fly.toml",
      "README.md",
    ]),
  );
  expect(
    names.filter((name) => /^(compose|systemd|kubernetes|render|cloudrun)\//.test(name)),
  ).toEqual([]);
  expect(errors).toEqual([]);
});

test("manual systemd keeps Caddy, and asks for a database it does not run", async ({ page }) => {
  await toPath(page);
  await pick(page, "systemd");
  await proceed(page, "url");
  await expect(page.getByRole("radio", { name: /^Caddy/ })).toBeChecked();
  await fillUrl(page);
  await proceed(page, "database");
  await expect(page.getByRole("radio", { name: /^PostgreSQL in the Compose file/ })).toBeDisabled();
  await expect(page.getByRole("radio", { name: /^A PostgreSQL I run/ })).toBeChecked();
  await type(page, "DATABASE_URL", "postgres://emailauthn:secret@db.example.com:5432/emailauthn");
  await proceed(page, "email");
  await fillEmail(page);
  await proceed(page, "admin");
  await type(page, "ADMINS", ADMIN);
  await proceed(page, "security");
  await proceed(page, "review");
  await built(page);
  await expect(row(page, "POSTGRES_PASSWORD")).toHaveCount(0);
  await proceed(page, "files");
  const names = await entries(await save(page));
  expect(names).toEqual(
    expect.arrayContaining(["emailauthn.service", "emailauthn.env", "Caddyfile", "README.md"]),
  );
  expect(names).not.toContain("compose.yaml");
});

test("the bootstrap token comes with the starter Terraform file", async ({ page }) => {
  await toLocalReview(page);
  await withBootstrapToken(page);
  await proceed(page, "files");
  await expect(nextSteps(page)).toContainText("Create the first project with Terraform");
  const token = panel(page, "Bootstrap token");
  await expect(token).not.toContainText("ea_bt_");
  await token.getByRole("button", { name: "Show the bootstrap token" }).click();
  await expect(token.getByText(/^ea_bt_\S+$/)).toBeVisible();
  expect(await entries(await save(page))).toEqual(
    expect.arrayContaining(["terraform/main.tf", "terraform/provider.env"]),
  );
});

test("flipping the bootstrap token switch leaves it in place", async ({ page }) => {
  await toLocalReview(page);
  const control = page.getByRole("switch", { name: "Add a bootstrap token" });
  const token = row(page, "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256");
  const place = () =>
    control.evaluate((element) => Math.round(element.getBoundingClientRect().top + scrollY));
  const before = await place();

  for (const rows of [1, 0]) {
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route(
      /SetupService\/BuildFiles$/,
      async (route) => {
        await held;
        await route.continue();
      },
      { times: 1 },
    );
    await control.press("Space");
    await expect(page.locator("[aria-busy=true]")).toBeVisible();
    expect(await place()).toBe(before);
    release();
    await expect(token).toHaveCount(rows);
    await built(page);
    expect(await place()).toBe(before);
  }
});

test("AI-assisted hands over the MCP server's command and what to ask", async ({ page }) => {
  await toPath(page, "Free Trial");
  await pick(page, "AI-assisted");
  await proceed(page, "agent");
  const header = `Authorization: Bearer ${TOKEN}`;
  await expect(
    page.getByLabel("the command that adds the setup MCP server", { exact: true }),
  ).toHaveText(
    `claude mcp add --transport http emailauthn-setup ${ORIGIN}/mcp --header "${header}"`,
  );
  await expect(page.getByText(`${ORIGIN}/mcp`, { exact: true })).toBeVisible();
  await expect(page.getByText(header, { exact: true })).toBeVisible();
  await expect(page.getByText(/I chose the Free Trial license\./)).toBeVisible();
  await expect(page.getByRole("button", { name: "Continue", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await expect(title(page, "path")).toBeVisible();
});

test("setup started from a file opens on its review with what the file holds", async ({ page }) => {
  await start(page, LOADED_ORIGIN);
  await expect(title(page, "review")).toBeVisible();
  await built(page);
  await expect(row(page, "EMAILAUTHN_PUBLIC_URL")).toContainText(PUBLIC_URL);
  await expect(row(page, "EMAILAUTHN_ADMINS")).toContainText("ada@example.com,grace@example.com");
  await expect(row(page, "EMAILAUTHN_ADMIN_MFA")).toContainText("required");
  await expect(row(page, "EMAILAUTHN_CLIENT_IP_HEADER")).toContainText("X-Real-IP");
  await expect(row(page, "POSTGRES_PASSWORD")).not.toContainText("Generated");
  await expect(row(page, "EMAILAUTHN_ENCRYPTION_KEYS")).not.toContainText("Generated");
  await expect(page.getByText("e2e-loaded-postmark-token")).toHaveCount(0);

  await page.getByRole("button", { name: "Change License" }).click();
  await expect(title(page, "license")).toBeVisible();
  await expect(page.getByText("Setup started from production.env")).toBeVisible();
  await expect(page.getByText("EMAILAUTHN_OLD_SETTING")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Community/ })).toBeChecked();
});
