import type { Page } from "@playwright/test";

import { update, type ProductApi } from "./api";
import { openPage } from "./pages";
import { createUser } from "./scratch";
import {
  capturedEmail,
  expect,
  productApi,
  publishableKey,
  SAMPLE,
  samplePage,
  section,
  SIGN_IN,
  signInElement,
  test,
  type Scratch,
} from "./shots";

const CODE = "\\b\\d{6}\\b";
const LAPTOP = {
  endUserIpAddress: "203.0.113.7",
  endUserAgent:
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
};

async function withProductApi(scratch: Scratch, run: (api: ProductApi) => Promise<unknown>) {
  const api = await productApi(scratch);
  try {
    await run(api);
  } finally {
    await api.dispose();
  }
}

function startSignIn(scratch: Scratch, email: string) {
  return withProductApi(scratch, (api) =>
    api.call("FlowService/CreateFlow", { intent: "FLOW_INTENT_SIGN_IN", email, ...LAPTOP }),
  );
}

async function openEmail(page: Page, scratch: Scratch, to: string) {
  await capturedEmail(scratch.admin, scratch.name, to);
  await openPage(page, scratch.path("/emails"));
  await page
    .getByRole("list", { name: "Captured emails" })
    .getByRole("button")
    .filter({ hasText: to })
    .click();
  const email = page.getByRole("article", { name: `Email to ${to}` });
  await expect(email).toBeVisible();
  await expect(email.locator("iframe")).toBeVisible();
  return email;
}

test("the Sign-in methods page, its sign-ups switch, and where passkeys work", async ({
  page,
  scratch,
  shoot,
}) => {
  await page.setViewportSize({ width: 1280, height: 1400 });
  await openPage(page, scratch.path("/sign-in"));
  await shoot(
    [page.locator("main header").first(), section(page, "Email")],
    "sign-in/policy/methods",
  );
  await shoot(section(page, "Sign-ups and accounts"), "sign-in/sign-ups/switch");

  await update(scratch, "project", {
    allowedOrigins: ["http://localhost:3000", "https://app.example.com"],
  });
  await update(scratch, "signInPolicy", { passkeyEnabled: true });
  await openPage(page, scratch.path("/sign-in"));
  const origins = page.getByRole("list", { name: "Passkey origins" });
  await expect(origins.getByRole("listitem")).toHaveCount(3);
  const where = page
    .locator("div")
    .filter({ has: page.getByRole("heading", { name: "Where passkeys work" }) })
    .filter({ has: origins })
    .last();
  await shoot(where, "sign-in/policy/passkey-origins", { pad: 16 });
});

test("the redirect URIs and a sign-in email with its code and link", async ({
  page,
  scratch,
  shoot,
}) => {
  await page.setViewportSize({ width: 1280, height: 1400 });
  await openPage(page, scratch.path("/keys"));
  const uris = section(page, "Redirect URIs");
  for (const uri of [
    "https://app.example.com/auth/callback",
    "http://localhost:3000/auth/callback",
  ]) {
    await uris.getByLabel("Add a redirect URI").fill(uri);
    await uris.getByRole("button", { name: "Add" }).click();
    await expect(uris.getByText(uri, { exact: true })).toBeVisible();
  }
  await shoot(uris, "sign-in/email/redirect-uris");

  await createUser(scratch, { email: "ada@example.com", displayName: "Ada Lovelace" });
  await startSignIn(scratch, "ada@example.com");
  const email = await openEmail(page, scratch, "ada@example.com");
  await expect(email.getByText(/token=ea_lt_/).first()).toBeVisible();
  await shoot(email, "sign-in/email/email", { pad: 0, patterns: [CODE] });
});

test("an invitation email", async ({ page, scratch, shoot }) => {
  await page.setViewportSize({ width: 1280, height: 1400 });
  await update(scratch, "project", { redirectUris: ["https://app.example.com/auth/callback"] });
  await withProductApi(scratch, (api) =>
    api.call("UserService/CreateUser", {
      user: { displayName: "Grace Hopper" },
      email: "grace@example.com",
      sendInvitation: true,
      invitationUri: "https://app.example.com/welcome",
    }),
  );
  const email = await openEmail(page, scratch, "grace@example.com");
  await shoot(email, "sign-in/sign-ups/invitation", { pad: 0 });
});

test("a link opened in another browser asks to approve the sign-in", async ({
  page,
  scratch,
  shoot,
}) => {
  const key = await publishableKey(scratch);
  await update(scratch, "project", { redirectUris: [`${SAMPLE}/auth/callback`] });
  await createUser(scratch, { email: "ada@example.com" });
  await startSignIn(scratch, "ada@example.com");
  const { link } = await capturedEmail(scratch.admin, scratch.name, "ada@example.com");
  expect(link).toContain(`${SAMPLE}/auth/callback?token=`);
  const phone = await samplePage(page, key, SIGN_IN);
  await phone.goto(link);
  await expect(phone.getByRole("button", { name: "Approve" })).toBeVisible();
  await expect(phone.getByText("203.0.113.7")).toBeVisible();
  await shoot(signInElement(phone), "sign-in/email/approval", { pad: 24 });
  await phone.close();
});
