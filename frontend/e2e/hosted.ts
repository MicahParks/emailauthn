import { expect, type APIRequestContext, type Page } from "@playwright/test";

import { admin } from "./api";
import { uniqueEmail } from "./mail";
import { authorizePath } from "./pages";
import type { Scratch } from "./scratch";
import { NATIVE_REDIRECT, WEB_REDIRECT } from "./world";

export const LOGIN_SERVICE = "**/api/emailauthn.hosted.v1.LoginService/";

type Captured = { code: string; link: string; subject: string; html: string; text: string };

async function readEmail(reader: APIRequestContext, name: string): Promise<Captured> {
  const { emailMessage } = await admin<{ emailMessage: Captured }>(
    reader,
    "EmailMessageService/GetEmailMessage",
    { name },
  );
  return emailMessage;
}

export async function capturedEmail(
  reader: APIRequestContext,
  parent: string,
  email: string,
  seen?: Set<string>,
): Promise<Captured> {
  let newest = "";
  let found: Captured | undefined;
  await expect
    .poll(async () => {
      const { emailMessages = [] } = await admin<{ emailMessages?: { name: string }[] }>(
        reader,
        "EmailMessageService/ListEmailMessages",
        { parent, toContains: email },
      );
      if (!seen) return (newest = emailMessages[0]?.name ?? "") !== "";
      for (const { name } of emailMessages) {
        if (seen.has(name)) continue;
        seen.add(name);
        const message = await readEmail(reader, name);
        if (message.code) found ??= message;
      }
      return found !== undefined;
    })
    .toBe(true);
  return found ?? readEmail(reader, newest);
}

export type Client = {
  id: string;
  path: (extra?: Record<string, string>) => string;
  email: (address: string) => Promise<Captured>;
};

export async function hostedClient(
  project: Pick<Scratch, "admin" | "name" | "issuer">,
  client: Record<string, unknown> = {},
  redirectUri = WEB_REDIRECT,
): Promise<Client> {
  const { oidcClient } = await admin<{ oidcClient: { clientId: string } }>(
    project.admin,
    "OidcClientService/CreateOidcClient",
    {
      parent: project.name,
      oidcClient: {
        displayName: "Acme Web",
        kind: "OIDC_CLIENT_KIND_CONFIDENTIAL",
        redirectUris: [redirectUri],
        ...client,
      },
    },
  );
  return {
    id: oidcClient.clientId,
    path: (extra) => authorizePath(project.issuer, oidcClient.clientId, redirectUri, extra),
    email: (address) => capturedEmail(project.admin, project.name, address),
  };
}

export function nativeClient(project: Pick<Scratch, "admin" | "name" | "issuer">): Promise<Client> {
  return hostedClient(
    project,
    { displayName: "Acme iOS", kind: "OIDC_CLIENT_KIND_PUBLIC" },
    NATIVE_REDIRECT,
  );
}

export async function enterAddress(page: Page, email: string): Promise<void> {
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Email address").press("Enter");
}

export async function requestCode(
  page: Page,
  path: string,
  email = uniqueEmail("hosted"),
): Promise<string> {
  await page.goto(path);
  await enterAddress(page, email);
  await expect(page.getByLabel("Sign-in code")).toBeVisible();
  return email;
}

export async function enterCode(page: Page, code: string): Promise<void> {
  const field = page.getByLabel("Sign-in code");
  await field.fill("");
  await field.pressSequentially(code);
}

export async function hostedSignIn(page: Page, client: Client): Promise<string> {
  const email = await requestCode(page, client.path());
  await enterCode(page, (await client.email(email)).code);
  return email;
}

type Landing = { url: () => string };

export function clientLanding(page: Page, origin: string, name: string): Landing {
  let landed = "";
  void page.route(`${origin}/**`, (route) => {
    landed = route.request().url();
    return route.fulfill({ contentType: "text/html", body: `<h1>${name}</h1>` });
  });
  return { url: () => landed };
}

export async function expectCode(page: Page, landing: Landing): Promise<URL> {
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));
  const callback = new URL(landing.url());
  expect(callback.searchParams.get("code")).toMatch(/^ea_ac_/);
  return callback;
}
