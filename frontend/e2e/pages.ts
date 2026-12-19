import { createHash, randomBytes } from "node:crypto";

import AxeBuilder from "@axe-core/playwright";
import { create, toBinary } from "@bufbuild/protobuf";
import { expect, type Locator, type Page, type Request } from "@playwright/test";

import { ErrorInfoSchema } from "../app/gen/google/rpc/error_details_pb";
import { logOffset } from "./mail";
import { WEB_REDIRECT, world } from "./world";

export const PUBLIC_PAGES = [
  "/login",
  "/no-such-page",
  "/docs",
  "/docs/integrate/webhooks",
  "/docs/reference/flow-service",
];

const PROJECT_PAGES = [
  "",
  "/users",
  "/users/:user",
  "/groups",
  "/groups/:group",
  "/security",
  "/emails",
  "/keys",
  "/webhooks",
  "/oidc",
  "/oidc/:client",
  "/signing-keys",
  "/sign-in",
  "/social-providers",
  "/provider",
  "/design",
  "/abuse",
  "/settings",
  "/team",
];

export const DASHBOARD_PAGES = [
  "/dashboard",
  "/dashboard/security",
  "/dashboard/system-email",
  "/dashboard/account",
  "/dashboard/connect",
  "/dashboard/instance",
  ...PROJECT_PAGES.map((page) => `/dashboard/projects/:project${page}`),
];

export async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.waitForLoadState("networkidle");
}

export async function expectRenders(page: Page, path: string): Promise<void> {
  const errors = trackErrors(page);
  await openPage(page, path);
  expect(errors).toEqual([]);
}

export function openDialog(page: Page): Locator {
  return page.locator("wa-dialog[open]");
}

export async function staysOpenOnEscape(page: Page, dialog: Locator): Promise<void> {
  await expect(dialog.getByRole("button", { name: "Close" })).toHaveCount(0);
  for (let presses = 0; presses < 3; presses++) await page.keyboard.press("Escape");
  await expect(dialog.locator("wa-button[slot=footer]")).toBeVisible();
}

export function toast(page: Page, text: string | RegExp): Locator {
  return page.locator("wa-toast-item").filter({ hasText: text });
}

export async function flip(scope: Page | Locator, name: string | RegExp): Promise<void> {
  const control = scope.getByRole("switch", { name });
  await expect(async () => {
    await control.focus();
    await expect(control).toBeFocused({ timeout: 250 });
  }).toPass();
  await control.press("Space");
}

export function securityEvents(page: Page): Locator {
  return page.getByRole("table", { name: "Security events" }).locator("tbody tr");
}

export function imageSlot(page: Page, title: string): Locator {
  return page.getByRole("heading", { name: title, exact: true }).locator("xpath=../..");
}

export async function addTo(page: Page, list: string, value: string): Promise<void> {
  await page.getByRole("textbox", { name: list }).fill(value);
  await page.getByRole("textbox", { name: list }).press("Enter");
}

const PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==",
  "base64",
);

export async function uploadLogo(field: Locator): Promise<void> {
  await field.locator('input[type="file"]').setInputFiles({
    name: "logo.png",
    mimeType: "image/png",
    buffer: PNG,
  });
}

export async function patchAnswer(
  page: Page,
  method: string,
  edit: (body: any, request: Request) => unknown,
  sent?: object,
): Promise<void> {
  await page.route(`**/api/emailauthn.*.${method}`, async (route) => {
    const response = await route.fetch(sent && { postData: sent });
    await route.fulfill({ response, json: edit(await response.json(), route.request()) });
  });
}

export function refusal(
  code: string,
  reason: string,
  message: string,
  metadata: Record<string, string> = {},
): object {
  const info = create(ErrorInfoSchema, { reason, domain: "emailauthn.com", metadata });
  return {
    code,
    message,
    details: [
      {
        type: "google.rpc.ErrorInfo",
        value: Buffer.from(toBinary(ErrorInfoSchema, info)).toString("base64"),
      },
    ],
  };
}

export type Held = { count: () => number; release: () => void };

export async function holdCalls(page: Page, method: string): Promise<Held> {
  let count = 0;
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route(`**/api/emailauthn.*.${method}`, async (route) => {
    count++;
    await released;
    await route.continue();
  });
  return { count: () => count, release };
}

export async function requestDashboardCode(page: Page, email: string): Promise<number> {
  await page.getByLabel("Email address").fill(email);
  const offset = await logOffset();
  await page.getByRole("button", { name: "Get a code" }).click();
  return offset;
}

const CONNECT_ERROR_STATUS = "Failed to load resource";
const WEB_AWESOME_REFLECTS_BEFORE_HYDRATION = "A tree hydrated but some attributes";
const TRACE_SNAPSHOT_IN_SANDBOX = "Blocked script execution in 'about:srcdoc'";
const EXPECTED = [
  CONNECT_ERROR_STATUS,
  WEB_AWESOME_REFLECTS_BEFORE_HYDRATION,
  TRACE_SNAPSHOT_IN_SANDBOX,
];

export function trackErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    const text = message.text();
    if (message.type() !== "error" || EXPECTED.some((expected) => text.startsWith(expected)))
      return;
    errors.push(`${text.split("\n")[0]} (${message.location().url})`);
  });
  page.on("response", (response) => {
    const api = new URL(response.url()).pathname.startsWith("/api/");
    if (response.status() >= (api ? 500 : 400))
      errors.push(`${response.status()} ${response.url()}`);
  });
  return errors;
}

export function authorizePath(
  issuer: string,
  client: string,
  redirectUri: string,
  extra: Record<string, string> = {},
): string {
  const challenge = createHash("sha256").update(randomBytes(32).toString("base64url"));
  const query = new URLSearchParams({
    response_type: "code",
    client_id: client,
    redirect_uri: redirectUri,
    scope: "openid email",
    state: "e2e-state",
    code_challenge: challenge.digest("base64url"),
    code_challenge_method: "S256",
    ...extra,
  });
  return `${issuer}/authorize?${query}`;
}

export function hostedPath(): string {
  const { issuer, web } = world().hosted;
  return authorizePath(issuer, web, WEB_REDIRECT);
}

const WCAG_22_AA = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa"];
const FAILING_IMPACTS = ["serious", "critical"];

async function animationsEnd(page: Page): Promise<void> {
  await page.evaluate(async () => {
    const finite = document
      .getAnimations()
      .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity);
    await Promise.all(finite.map((animation) => animation.finished.catch(() => undefined)));
  });
}

export async function accessibilityFailures(page: Page): Promise<string[]> {
  await animationsEnd(page);
  const { violations } = await new AxeBuilder({ page })
    .withTags(WCAG_22_AA)
    .exclude("iframe[sandbox]")
    .analyze();
  return violations
    .filter((violation) => FAILING_IMPACTS.includes(violation.impact ?? ""))
    .map(
      (violation) =>
        `${violation.id}: ${violation.help} at ${violation.nodes.map((node) => node.target.join(" ")).join(", ")}`,
    );
}

export async function expectAccessibleInBothSchemes(page: Page): Promise<void> {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    expect(await accessibilityFailures(page), `in the ${colorScheme} theme`).toEqual([]);
  }
}

export function sidewaysScroll(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}

export const CODE_WIDTHS = [320, 390, 768, 1280];

export async function codeBoxesOverflow(page: Page): Promise<number> {
  const boxes = await page.evaluate(() => {
    const root = document.querySelector("emailauthn-sign-in")!.shadowRoot!;
    const strip = root.querySelector("[part~=code]")!.getBoundingClientRect();
    const boxes = [...root.querySelectorAll("[part~=code-slot]")].map((box) =>
      box.getBoundingClientRect(),
    );
    const outside = Math.max(...boxes.map((box) => box.right - strip.right), 0);
    const narrow = boxes.some((box) => box.width < 24) ? 1 : 0;
    return Math.max(outside, narrow);
  });
  return Math.max(boxes, await sidewaysScroll(page));
}
