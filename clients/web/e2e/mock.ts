import AxeBuilder from "@axe-core/playwright";
import type { BrowserContext, Locator, Page, Route } from "@playwright/test";

import { EmailauthnError } from "../src/core/errors.js";
import { FakeInstance, errorInfoDetail, retryInfoDetail, rightCode } from "../test/helpers.js";

export { renewedTotpKey, rightCode, rightTotp, totpKey, userName } from "../test/helpers.js";
export const origin = "http://localhost:5196";

export const logoImage =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='120' height='32'%3E%3Ccircle cx='16' cy='16' r='14' fill='%234f46e5'/%3E%3Ctext x='38' y='23' font-family='system-ui' font-size='20' font-weight='700' fill='%234f46e5'%3EAcme%3C/text%3E%3C/svg%3E";
export const iconImage =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='64'%3E%3Crect width='64' height='64' rx='14' fill='%234f46e5'/%3E%3Ctext x='32' y='46' text-anchor='middle' font-family='system-ui' font-size='40' font-weight='700' fill='%23fff'%3EA%3C/text%3E%3C/svg%3E";
export const storageKey = `auth-session:${origin}/api`;

type Method = Parameters<FakeInstance["handle"]>[0];

/** An error the instance answers with, or "offline" for a request that never arrives. */
/** A provider of every brand, and a generic OpenID Connect one. */
export const everyProvider = [
  ...["Google", "Apple", "GitHub", "Microsoft", "GitLab", "Discord"].map((displayName) => ({
    id: displayName.toLowerCase(),
    kind: `SOCIAL_PROVIDER_KIND_${displayName.toUpperCase()}`,
    displayName,
  })),
  { id: "okta", kind: "SOCIAL_PROVIDER_KIND_OIDC", displayName: "Okta" },
];

export type Failure =
  | { reason: string; code?: string; status?: number; retrySeconds?: number; metadata?: Record<string, string> }
  | "offline";

const offline = new Error("offline");
const statuses: Record<string, number> = { unauthenticated: 401, resource_exhausted: 429, unavailable: 503 };

/** The fake instance behind `/api`, answering the page's calls by route interception. */
export class MockInstance {
  readonly fake = new FakeInstance();
  /** Held back until `release()`, to look at a call in flight. */
  hold: Method | null = null;
  readonly authorizations: string[] = [];
  private readonly held: (() => void)[] = [];

  constructor() {
    this.fake.issuer = `${origin}/projects/acme`;
    this.fake.redirectUris = [`${origin}/`];
  }

  static async attach(context: BrowserContext): Promise<MockInstance> {
    const mock = new MockInstance();
    await mock.attach(context);
    return mock;
  }

  /** Answers a second browser from the same instance. */
  async attach(context: BrowserContext): Promise<void> {
    await context.route("**/api/emailauthn.v1.*/*", (route) => this.answer(route));
    // The social provider's own page: one button that sends the user back with what the instance gave it.
    await context.route(`${new URL(this.fake.providerUri).origin}/**`, (route) => {
      const query = new URL(route.request().url()).searchParams;
      const back = `${query.get("return_uri")}?${new URLSearchParams({ flow_result: query.get("flow_result") ?? "" })}`;
      return route.fulfill({
        contentType: "text/html",
        body: `<!doctype html><title>Provider</title><h1>Provider</h1><a href="${back}">Continue as Ada</a>`,
      });
    });
  }

  /** Makes the next calls of a method fail, one failure each. */
  fail(method: Method, ...failures: Failure[]): void {
    this.fake.fail(
      method,
      ...failures.map((failure) =>
        failure === "offline"
          ? offline
          : new EmailauthnError({
              code: failure.code ?? "failed_precondition",
              reason: failure.reason,
              message: `the server says ${failure.reason}`,
              ...(failure.status !== undefined && { status: failure.status }),
              ...(failure.retrySeconds !== undefined && { retryDelayMs: failure.retrySeconds * 1000 }),
              ...(failure.metadata && { metadata: failure.metadata }),
            }),
      ),
    );
  }

  requests(method: Method): Record<string, unknown>[] {
    return this.fake.requests(method);
  }

  get methods(): Method[] {
    return this.fake.calls.map((call) => call.method);
  }

  release(): void {
    this.hold = null;
    for (const release of this.held.splice(0)) release();
  }

  private async answer(route: Route): Promise<void> {
    const request = route.request();
    const method = new URL(request.url()).pathname.split("/").at(-1) as Method;
    const authorization = (await request.headerValue("authorization")) ?? "";
    this.authorizations.push(authorization);
    if (this.hold === method) await new Promise<void>((resolve) => this.held.push(resolve));
    try {
      const asUser = !authorization.startsWith("Bearer ea_pk_");
      const body = request.postDataJSON() as Record<string, unknown>;
      return await route.fulfill({ json: this.fake.handle(method, body, asUser) });
    } catch (error) {
      if (error === offline) return route.abort("internetdisconnected");
      if (!(error instanceof EmailauthnError)) throw error;
      const details = [errorInfoDetail(error.reason, "emailauthn.com", error.metadata)];
      if (error.retryDelayMs !== undefined) details.push(retryInfoDetail(error.retryDelayMs / 1000));
      return route.fulfill({
        status: error.status || statuses[error.code] || 400,
        json: { code: error.code, message: error.message, details },
      });
    }
  }
}

/** A stand-in for Turnstile's script: a button that passes the check, and a new token each time. */
export async function mockCaptcha(context: BrowserContext): Promise<void> {
  await context.route("https://challenges.cloudflare.com/turnstile/**", (route) =>
    route.fulfill({
      contentType: "text/javascript",
      body: `
        let passes = 0;
        window.turnstile = {
          render(container, options) {
            window.captchaOptions = options;
            const button = document.createElement("button");
            button.type = "button";
            button.textContent = "I am human";
            button.addEventListener("click", () => {
              button.disabled = true;
              options.callback("captcha-" + ++passes);
            });
            container.replaceChildren(button);
            return button;
          },
          reset(button) {
            button.disabled = false;
          },
        };
      `,
    }),
  );
}

/**
 * A platform authenticator of the browser's own, through the DevTools protocol: it makes and presents
 * passkeys with no dialog, as a user who always agrees.
 */
export async function virtualAuthenticator(page: Page): Promise<{ credentials(): Promise<number> }> {
  const devtools = await page.context().newCDPSession(page);
  await devtools.send("WebAuthn.enable");
  const { authenticatorId } = await devtools.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
  return {
    credentials: async () => (await devtools.send("WebAuthn.getCredentials", { authenticatorId })).credentials.length,
  };
}

export function open(page: Page, parameters: Record<string, string> = {}): Promise<unknown> {
  return page.goto(`/?${new URLSearchParams(parameters)}`);
}

/** Takes the sign-in element from the email step to the step the email leads to. */
export async function requestEmail(page: Page, email = "ada@example.com"): Promise<void> {
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Email address").press("Enter");
}

export async function signIn(page: Page, email = "ada@example.com"): Promise<void> {
  await requestEmail(page, email);
  await page.getByLabel("Sign-in code").fill(rightCode);
  await page.getByRole("heading", { name: "You're signed in" }).waitFor();
}

/** Opens the page already signed in: the browser holds a refresh token the instance takes. */
export async function openSignedIn(
  page: Page,
  mock: MockInstance,
  parameters: Record<string, string> = {},
): Promise<void> {
  mock.fake.counter = 1;
  await page.addInitScript(
    ([key, token]) => {
      if (sessionStorage.getItem("seeded")) return;
      sessionStorage.setItem("seeded", "1");
      localStorage.setItem(key!, token!);
    },
    [storageKey, mock.fake.refreshToken],
  );
  await open(page, parameters);
}

/** Types a password where the page asks for one and submits it. */
export async function enterPassword(root: Page | Locator, password: string, label = "Password"): Promise<void> {
  const field = root.getByRole("textbox", { name: label, exact: true });
  await field.fill(password);
  await field.press("Enter");
}

export function events(page: Page): Promise<string> {
  return page.locator("#events").innerText();
}

const rules = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa", "best-practice"];
// The playground is a bare page around the elements: its landmarks and headings are not the SDK's.
const playgroundOnly = ["region", "landmark-one-main", "page-has-heading-one"];

/** Every axe violation on the page, shadow trees included. */
export async function accessibilityFailures(page: Page): Promise<string[]> {
  const { violations } = await new AxeBuilder({ page }).withTags(rules).disableRules(playgroundOnly).analyze();
  return violations.map(
    (violation) =>
      `${violation.id}: ${violation.help} at ${violation.nodes.map((node) => node.target.join(" ")).join(", ")}`,
  );
}

/**
 * Every piece of text an end user can meet in the elements: what they show, what they name for assistive
 * technology, and the page's title.
 */
export function endUserSurface(page: Page): Promise<string> {
  return page.evaluate(() => {
    const seen = [document.title];
    const named = ["aria-label", "aria-description", "aria-roledescription", "title", "alt", "placeholder"];
    const walk = (root: Node) => {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        if (node instanceof Text) seen.push(node.data);
        if (!(node instanceof Element)) continue;
        for (const name of named) seen.push(node.getAttribute(name) ?? "");
        if (node.shadowRoot) walk(node.shadowRoot);
      }
    };
    for (const element of document.querySelectorAll(
      "emailauthn-sign-in, emailauthn-user-button, emailauthn-user-profile",
    )) {
      walk(element);
      if (element.shadowRoot) walk(element.shadowRoot);
    }
    return seen.filter((text) => text.trim() !== "").join("\n");
  });
}
