import { readFileSync } from "node:fs";

import { expect, type Download, type Locator, type Page } from "@playwright/test";

import { flip } from "../e2e/pages";
import { ORIGIN } from "../playwright.setup.config";

export const LOADED_ORIGIN = ORIGIN.replace("127.0.0.1", "loaded.localhost");
export const TRIAL_ORIGIN = ORIGIN.replace("127.0.0.1", "trial.localhost");
export const TOKEN = "e2e-setup-token";
export const RESEND_KEY = "re_e2e_not_a_real_key";
export const ADMIN = "ada@example.com";
export const PUBLIC_URL = "https://auth.example.com";

type Keys = {
  valid: string;
  updatesEnded: string;
  revoked: string;
  licensee: string;
  updateEnd: string;
};

const TITLES = {
  license: "Choose your license",
  mode: "Where will it run?",
  path: "How do you want to set it up?",
  agent: "Hand setup to your agent",
  url: "Public URL and HTTPS",
  database: "Database",
  email: "System email",
  admin: "Instance admin",
  security: "Security log",
  review: "Review",
  files: "Your files",
} as const;

type Step = keyof typeof TITLES;

export function title(page: Page, step: Step): Locator {
  return page.getByRole("heading", { level: 1, name: TITLES[step], exact: true });
}

export function link(path = "/setup", token = TOKEN): string {
  return `${path}?token=${token}`;
}

export async function start(page: Page, origin = ""): Promise<void> {
  await page.goto(`${origin}${link()}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
}

export async function openWithoutLink(page: Page): Promise<void> {
  await page.goto("/setup");
  await expect(
    page.getByRole("heading", { level: 1, name: "Open setup with its link" }),
  ).toBeVisible();
}

export async function openWithAnotherRunsLink(page: Page): Promise<void> {
  await page.goto(link("/setup", "another-runs-token"));
  await expect(page.getByRole("heading", { level: 1, name: "Setup has a new link" })).toBeVisible();
}

const GET_SETUP = /SetupService\/GetSetup$/;

export async function openOnInstance(page: Page): Promise<void> {
  await page.route(GET_SETUP, (route) =>
    route.fulfill({ status: 404, contentType: "text/plain", body: "404 page not found" }),
  );
  await page.goto("/setup");
  await expect(
    page.getByRole("heading", { level: 1, name: "Setup is not running here" }),
  ).toBeVisible();
}

export async function openStopped(page: Page): Promise<void> {
  await page.route(GET_SETUP, (route) => route.abort());
  await page.goto(link());
  await expect(page.getByRole("heading", { level: 1, name: "Setup did not answer" })).toBeVisible({
    timeout: 15_000,
  });
}

export async function clickContinue(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Continue", exact: true }).click();
}

export async function proceed(page: Page, to: Step): Promise<void> {
  const action = to === "files" ? "Get the files" : "Continue";
  await page.getByRole("button", { name: action, exact: true }).click();
  await expect(title(page, to)).toBeVisible();
}

export async function pick(page: Page, name: string): Promise<void> {
  await page.getByRole("radio", { name: new RegExp(`^${name}`) }).click();
}

export async function tick(page: Page, name: string): Promise<void> {
  const box = page.getByRole("checkbox", { name, exact: true });
  await box.focus();
  await box.press("Space");
  await expect(box).toBeChecked();
}

export async function withBootstrapToken(page: Page): Promise<void> {
  await flip(page, "Add a bootstrap token and a starter Terraform file");
  await expect(row(page, "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256")).toContainText("Generated");
  await built(page);
}

export function panel(page: Page, name: string): Locator {
  return page.locator("section").filter({
    has: page.getByRole("heading", { level: 2, name, exact: true }),
  });
}

export function nextSteps(page: Page): Locator {
  return panel(page, "Next steps");
}

export function stepLink(page: Page, name: string): Locator {
  return page.locator("aside wa-stepper").getByRole("button", { name });
}

export function field(page: Page, name: string): Locator {
  return page.locator(`[data-setting="EMAILAUTHN_${name}"]`);
}

export async function type(page: Page, name: string, value: string): Promise<void> {
  await field(page, name).locator("input").fill(value);
}

export async function toPath(page: Page, license = "Community"): Promise<void> {
  await start(page);
  await pick(page, license);
  await proceed(page, "mode");
  await pick(page, "Production or staging");
  await proceed(page, "path");
}

export async function fillUrl(page: Page): Promise<void> {
  await type(page, "PUBLIC_URL", PUBLIC_URL);
}

export async function fillEmail(page: Page, key = RESEND_KEY): Promise<void> {
  await pick(page, "Resend");
  await type(page, "SYSTEM_EMAIL_FROM_ADDRESS", "auth@example.com");
  if (key !== "") await type(page, "SYSTEM_EMAIL_RESEND_API_KEY", key);
}

export async function fromUrlToReview(page: Page, key = RESEND_KEY): Promise<void> {
  await fillUrl(page);
  await proceed(page, "database");
  await proceed(page, "email");
  await fillEmail(page, key);
  await proceed(page, "admin");
  await type(page, "ADMINS", ADMIN);
  await proceed(page, "security");
  await proceed(page, "review");
  await built(page);
}

export async function built(page: Page): Promise<void> {
  await expect(page.getByRole("button", { name: "Get the files", exact: true })).toBeEnabled();
}

export async function fromModeToLocalReview(page: Page): Promise<void> {
  await pick(page, "Local mode");
  await proceed(page, "review");
  await built(page);
}

export async function toLocalReview(page: Page): Promise<void> {
  await start(page);
  await pick(page, "Community");
  await proceed(page, "mode");
  await fromModeToLocalReview(page);
}

export async function revealEnv(page: Page, whileHidden?: () => Promise<void>): Promise<Locator> {
  await page.getByText(".env", { exact: true }).click();
  await whileHidden?.();
  await page.getByRole("button", { name: "Show the contents of .env" }).click();
  return page.getByLabel(".env", { exact: true });
}

export function row(page: Page, name: string): Locator {
  return page.locator("dl > div").filter({ hasText: name });
}

export async function save(page: Page): Promise<Download> {
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: /^Download( again)?$/ }).click();
  return download;
}

export async function entries(download: Download): Promise<string[]> {
  const zip = readFileSync(await download.path());
  const end = zip.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  const count = zip.readUInt16LE(end + 10);
  let offset = zip.readUInt32LE(end + 16);
  const names: string[] = [];
  for (let index = 0; index < count; index++) {
    const name = zip.readUInt16LE(offset + 28);
    const extra = zip.readUInt16LE(offset + 30);
    const comment = zip.readUInt16LE(offset + 32);
    names.push(zip.toString("utf8", offset + 46, offset + 46 + name));
    offset += 46 + name + extra + comment;
  }
  return names;
}

export async function keys(page: Page): Promise<Keys> {
  const response = await page.request.get("/e2e/keys");
  return (await response.json()) as Keys;
}

async function settled(page: Page): Promise<void> {
  await page.evaluate(() => {
    const scopes = (root: Document | ShadowRoot): (Document | ShadowRoot)[] => [
      root,
      ...[...root.querySelectorAll("*")].flatMap((element) =>
        element.shadowRoot ? scopes(element.shadowRoot) : [],
      ),
    ];
    return Promise.all(
      scopes(document)
        .flatMap((scope) => scope.getAnimations())
        .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity)
        .map((animation) => animation.finished.catch(() => undefined)),
    );
  });
}

export async function tour(page: Page, look: (state: string) => Promise<void>): Promise<void> {
  const visit = async (state: string) => {
    await settled(page);
    await look(state);
  };
  const issued = await keys(page);
  await start(page);
  await visit("license");
  await pick(page, "Commercial");
  await page.getByLabel("License key").fill(issued.valid);
  await page.getByRole("button", { name: "Verify the key" }).click();
  await expect(page.getByText(`Licensed to ${issued.licensee}`)).toBeVisible();
  await visit("license-commercial");
  await pick(page, "Free Trial");
  await expect(page.getByText("It starts today")).toBeVisible();
  await visit("license-free-trial");
  await pick(page, "Community");
  await proceed(page, "mode");
  await visit("mode");
  await pick(page, "Production or staging");
  await proceed(page, "path");
  await visit("path-manual");
  await pick(page, "Infrastructure as code");
  await tick(page, "Helm");
  await tick(page, "Fly.io");
  await visit("path-iac");
  await pick(page, "AI-assisted");
  await proceed(page, "agent");
  await visit("agent");
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await pick(page, "Manual");
  await proceed(page, "url");
  await clickContinue(page);
  await expect(page.getByText("Public URL is required.")).toBeVisible();
  await visit("url-problem");
  await fillUrl(page);
  await visit("url");
  await proceed(page, "database");
  await visit("database");
  await proceed(page, "email");
  await visit("email");
  await fillEmail(page);
  await visit("email-resend");
  await proceed(page, "admin");
  await type(page, "ADMINS", ADMIN);
  await visit("admin");
  await proceed(page, "security");
  await visit("security");
  await proceed(page, "review");
  await built(page);
  await visit("review");
  const steps = page.getByRole("button", { name: /^Step \d+ of \d+$/ });
  if (await steps.isVisible()) {
    await steps.click();
    await expect(page.getByRole("navigation", { name: "Setup steps" })).toBeVisible();
    await visit("steps-drawer");
    await page.keyboard.press("Escape");
    await expect(page.getByRole("navigation", { name: "Setup steps" })).toBeHidden();
  }
  await page.getByRole("button", { name: "Other settings", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Other settings" })).toBeVisible();
  await visit("review-other-settings");
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Other settings" })).toBeHidden();
  await built(page);
  await proceed(page, "files");
  await visit("files");
  await expect(await revealEnv(page)).toContainText("EMAILAUTHN_PUBLIC_URL");
  await visit("files-secret-shown");
}
