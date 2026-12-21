import { admin, update } from "./api";
import {
  clientLanding,
  enterAddress,
  enterCode,
  expectCode,
  hostedClient,
  hostedSignIn,
  LOGIN_SERVICE,
  nativeClient,
  requestCode,
} from "./hosted";
import { uniqueEmail } from "./mail";
import { startProvider } from "./oidc-provider";
import {
  CODE_WIDTHS,
  codeBoxesOverflow,
  expectAccessibleInBothSchemes,
  refusal,
  sidewaysScroll,
  trackErrors,
} from "./pages";
import { expect, test } from "./scratch";
import { NATIVE_REDIRECT, WEB_REDIRECT } from "./world";

const CLIENT_ORIGIN = new URL(WEB_REDIRECT).origin;
const SIGNED_OUT = `${CLIENT_ORIGIN}/signed-out`;
const NATIVE_CALLBACK = new RegExp(
  `^${NATIVE_REDIRECT}\\?code=ea_ac_[^&]+&iss=[^&]+&state=e2e-state$`,
);

test.use({ storageState: { cookies: [], origins: [] } });

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test("the code step fits, is accessible in both themes, and returns the code to the client", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path());
  await expect(page.getByRole("heading", { level: 1, name: "Sign in to Acme Web" })).toBeVisible();
  await expect(
    page.getByText(`You go back to ${CLIENT_ORIGIN} when you are signed in.`),
  ).toBeVisible();
  for (const width of CODE_WIDTHS) {
    await page.setViewportSize({ width, height: 900 });
    expect(await codeBoxesOverflow(page), `the code boxes fit at ${width} px`).toBe(0);
  }
  await expectAccessibleInBothSchemes(page);

  await enterCode(page, "000000");
  await expect(
    page.getByRole("alert").filter({ hasText: "That code is not right." }),
  ).toBeVisible();
  await enterCode(page, (await web.email(email)).code);
  const callback = await expectCode(page, landing);
  expect(callback.searchParams.get("state")).toBe("e2e-state");
  expect(errors).toEqual([]);
});

test("a native app's custom scheme receives the code", async ({ page, scratch }) => {
  const app = await nativeClient(scratch);
  const email = await requestCode(page, app.path());
  await enterCode(page, (await app.email(email)).code);
  const back = page.getByRole("link", { name: "Continue to Acme iOS" });
  await expect(back).toHaveAttribute("href", NATIVE_CALLBACK);
  await expect(page.getByText("Taking you back to Acme iOS")).toBeVisible();
});

test("a native app asks before it uses the browser's session, and another account replaces it", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const app = await nativeClient(scratch);
  const first = await hostedSignIn(page, web);
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));
  const back = page.getByRole("link", { name: "Continue to Acme iOS" });

  await page.goto(app.path());
  const ask = page.getByRole("heading", { level: 1, name: `Continue to Acme iOS as ${first}?` });
  await expect(ask).toBeVisible();
  await expect(page).toHaveTitle("Sign in to Acme iOS");
  await expect(
    page.getByText("Continue only if you are signing in to Acme iOS now."),
  ).toBeVisible();
  await expect(back).toHaveCount(0);
  for (const width of [320, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await sidewaysScroll(page), `the question fits at ${width} px`).toBe(0);
  }
  await expectAccessibleInBothSchemes(page);
  expect(errors).toEqual([]);

  await page.getByRole("button", { name: "Use another account" }).click();
  await expect(page.getByLabel("Email address")).toHaveValue("");
  await page.reload();
  await expect(ask).toBeVisible();
  await page.getByRole("button", { name: "Use another account" }).click();
  const second = uniqueEmail("hosted");
  await enterAddress(page, second);
  await enterCode(page, (await app.email(second)).code);
  await expect(back).toHaveAttribute("href", NATIVE_CALLBACK);

  await page.goto(app.path());
  await expect(
    page.getByRole("heading", { level: 1, name: `Continue to Acme iOS as ${second}?` }),
  ).toBeVisible();
  const question = page.url();
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(back).toHaveAttribute("href", NATIVE_CALLBACK);
  await expect(page.getByText("Taking you back to Acme iOS")).toBeVisible();

  await page.goto(question);
  await expect(page.getByRole("heading", { level: 1, name: "You're signed in" })).toBeVisible();
});

test("a form_post client receives the code in a POST the page submits", async ({
  page,
  scratch,
}) => {
  let posted: { method: string; body: string } | undefined;
  await page.route(`${CLIENT_ORIGIN}/**`, (route) => {
    posted = { method: route.request().method(), body: route.request().postData() ?? "" };
    return route.fulfill({ contentType: "text/html", body: "<h1>Acme Web</h1>" });
  });
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path({ response_mode: "form_post" }));
  await enterCode(page, (await web.email(email)).code);
  await expect(page).toHaveURL(WEB_REDIRECT);
  expect(posted?.method).toBe("POST");
  const fields = new URLSearchParams(posted?.body);
  expect(fields.get("code")).toMatch(/^ea_ac_/);
  expect(fields.get("state")).toBe("e2e-state");
});

test("a redirect the page will not follow says so", async ({ page, scratch }) => {
  const web = await hostedClient(scratch);
  await requestCode(page, web.path());
  await page.route(`${LOGIN_SERVICE}AdvanceLogin`, (route) =>
    route.fulfill({
      json: {
        login: {
          name: `logins/${new URL(page.url()).searchParams.get("login")}`,
          clientName: "Acme Web",
          flow: { state: "FLOW_STATE_COMPLETED", step: "FLOW_STEP_DONE" },
        },
        completion: { redirectUri: "javascript:alert(1)" },
      },
    }),
  );
  await enterCode(page, "123456");
  await expect(page.getByRole("heading", { name: "Sign-in cannot continue" })).toBeVisible();
  await expect(page.getByText("The address Acme Web gave for returning to it")).toBeVisible();
});

test("a reload returns to the code, and another address starts the sign-in over", async ({
  page,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const first = await requestCode(page, web.path());
  await page.reload();
  await expect(page.getByLabel("Sign-in code")).toBeVisible();
  await expect(page.getByText(first)).toBeVisible();

  await page.getByRole("button", { name: "Use another address" }).click();
  const second = uniqueEmail("hosted");
  await enterAddress(page, second);
  await expect(page.getByText(second)).toBeVisible();
  await enterCode(page, (await web.email(second)).code);
  await expectCode(page, landing);
});

test("the email's link finishes the sign-in in the browser that asked, at a second try if need be", async ({
  page,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path());
  const { link } = await web.email(email);
  await page.route(`${LOGIN_SERVICE}ContinueLogin`, (route) => route.abort(), { times: 1 });
  await page.goto(link);
  await expect(page.getByText("This page could not load.")).toBeVisible();
  await expect(page.getByLabel("Email address")).toHaveCount(0);
  await expectAccessibleInBothSchemes(page);
  expect(landing.url()).toBe("");
  await page.getByRole("button", { name: "Try again" }).click();
  await expectCode(page, landing);

  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This link was already used" })).toBeVisible();
  await page.goto("/auth/verify?token=nope");
  await expect(page.getByRole("heading", { name: "This link is not valid" })).toBeVisible();
});

test("a link opened in another browser asks before it signs the first one in", async ({
  page,
  browser,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path());
  const { link } = await web.email(email);
  const context = await browser.newContext();
  const phone = await context.newPage();
  const errors = trackErrors(phone);
  await phone.goto(link);
  await expect(
    phone.getByRole("heading", { level: 1, name: "Approve this sign-in?" }),
  ).toBeVisible();
  await expectAccessibleInBothSchemes(phone);
  await phone.getByRole("button", { name: "Approve" }).click();
  await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
  await expect(phone.getByRole("button", { name: "Start again" })).toHaveCount(0);
  expect(errors).toEqual([]);
  await context.close();

  const ask = page.getByRole("heading", { level: 1, name: `Continue as ${email}?` });
  await expect(ask).toBeVisible();
  await expect(page.getByText("This sign-in was approved on another device.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Use another account" })).toHaveCount(0);
  await expectAccessibleInBothSchemes(page);
  expect(landing.url()).toBe("");
  await page.reload();
  await expect(ask).toBeVisible();
  const proceed = page.getByRole("button", { name: "Continue", exact: true });
  await page.route(`${LOGIN_SERVICE}ContinueLogin`, (route) => route.abort(), { times: 1 });
  await proceed.click();
  await expect(page.getByRole("alert").filter({ hasText: /\S/ })).toBeVisible();
  await proceed.click();
  await expectCode(page, landing);
});

test("a sign-in refused for a blocked user says the account cannot sign in", async ({
  page,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path());
  const { link } = await web.email(email);
  await page.route(`${LOGIN_SERVICE}ContinueLogin`, (route) =>
    route.fulfill({
      status: 403,
      json: refusal("permission_denied", "USER_BLOCKED", "this user is blocked"),
    }),
  );
  await page.goto(link);
  await expect(
    page.getByRole("heading", { level: 1, name: "Sign-in cannot continue" }),
  ).toBeVisible();
  await expect(page.getByText("This account cannot sign in. Contact support.")).toBeVisible();
  await expect(page.getByText("start again")).toHaveCount(0);
  await expectAccessibleInBothSchemes(page);
  expect(landing.url()).toBe("");
});

test("a user blocked after their code was accepted is told so at the next step", async ({
  page,
  scratch,
}) => {
  await update(scratch, "signInPolicy", {
    passwordEnabled: true,
    passwordAtSignUp: "PASSWORD_AT_SIGN_UP_REQUIRED",
  });
  const web = await hostedClient(scratch);
  const email = uniqueEmail("hosted");
  await page.goto(web.path());
  await enterAddress(page, email);
  await page.getByRole("button", { name: "Email me a code instead" }).click();
  await enterCode(page, (await web.email(email)).code);
  await expect(page.getByRole("heading", { name: "Create a password" })).toBeVisible();
  const { users } = await admin<{ users: { name: string }[] }>(
    scratch.admin,
    "ProjectUserService/ListProjectUsers",
    { parent: scratch.name, emailContains: email },
  );
  await admin(scratch.admin, "ProjectUserService/UpdateProjectUser", {
    user: { name: users[0]?.name, blocked: true },
    updateMask: "blocked",
  });
  const password = page.getByLabel("New password");
  await password.fill("correct horse battery staple");
  await password.press("Enter");
  await expect(
    page.getByRole("heading", { level: 1, name: "Sign-in cannot continue" }),
  ).toBeVisible();
  await expect(page.getByText("This account cannot sign in. Contact support.")).toBeVisible();
  await expect(page.getByText("start again")).toHaveCount(0);
});

test("a link denied in another browser ends the sign-in where it began", async ({
  page,
  browser,
  scratch,
}) => {
  const web = await hostedClient(scratch);
  const email = await requestCode(page, web.path());
  const { link } = await web.email(email);
  const context = await browser.newContext();
  const phone = await context.newPage();
  await phone.goto(link);
  await phone.getByRole("button", { name: "Deny" }).click();
  await expect(phone.getByRole("heading", { level: 1, name: "Sign-in denied" })).toBeVisible();
  await expect(phone.getByRole("button", { name: "Start again" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Sign-in could not finish" })).toBeVisible();
  await expect(page.getByText("Go back to Acme Web and start again.")).toBeVisible();
  await context.close();
});

test("a sign-in opens only in the browser that began it", async ({ page, browser, scratch }) => {
  const web = await hostedClient(scratch);
  await page.goto(web.path());
  await expect(page.getByLabel("Email address")).toBeVisible();
  const context = await browser.newContext();
  const other = await context.newPage();
  await other.goto(page.url());
  await expect(
    other.getByRole("heading", { level: 1, name: "This sign-in is not open in this browser" }),
  ).toBeVisible();
  await other.goto("/auth/login");
  await expect(
    other.getByRole("heading", { level: 1, name: "This sign-in does not exist" }),
  ).toBeVisible();
  await context.close();
});

test("a login hint fills the address", async ({ page, scratch }) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const email = uniqueEmail("hint");
  const web = await hostedClient(scratch);
  await page.goto(web.path({ login_hint: email }));
  await expect(page.getByLabel("Email address")).toHaveValue(email);
  await page.getByRole("button", { name: "Email me a code" }).click();
  await enterCode(page, (await web.email(email)).code);
  await expectCode(page, landing);
});

test("a client that always asks says so, with the address of the person signed in", async ({
  page,
  scratch,
}) => {
  clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch, { alwaysReauthenticate: true });
  const email = await hostedSignIn(page, web);
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));

  await page.goto(web.path());
  await expect(
    page.getByText("Acme Web asks you to confirm it's you before you go on."),
  ).toBeVisible();
  await expect(page.getByLabel("Email address")).toHaveValue(email);
});

test("a user outside the client's groups is told, and returns to the client with the error", async ({
  page,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const { group } = await admin<{ group: { name: string } }>(
    scratch.admin,
    "ProjectGroupService/CreateProjectGroup",
    { parent: scratch.name, group: { displayName: "Staff" } },
  );
  const web = await hostedClient(scratch, { allowedGroups: [group.name] });
  await hostedSignIn(page, web);
  await expect(
    page.getByRole("heading", { level: 1, name: "You cannot sign in to this application" }),
  ).toBeVisible();
  await expectAccessibleInBothSchemes(page);
  await page.route(`${LOGIN_SERVICE}ContinueLogin`, (route) => route.abort(), { times: 2 });
  await page.reload();
  await expect(
    page.getByRole("heading", { level: 1, name: "You cannot sign in to this application" }),
  ).toBeVisible();
  const back = page.getByRole("button", { name: "Back to Acme Web" });
  await back.click();
  await expect(page.getByRole("alert")).toContainText("That did not work.");
  await back.click();
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));
  const callback = new URL(landing.url());
  expect(callback.searchParams.get("error")).toBe("access_denied");
  expect(callback.searchParams.get("state")).toBe("e2e-state");
});

test("signing out asks first, then returns to the client", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch, { postLogoutRedirectUris: [SIGNED_OUT] });
  await hostedSignIn(page, web);
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));

  const logout = new URLSearchParams({
    client_id: web.id,
    post_logout_redirect_uri: SIGNED_OUT,
    state: "bye",
  });
  await page.goto(`${scratch.issuer}/logout?${logout}`);
  await expect(page).toHaveURL(/\/auth\/logout\?logout=/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Sign out of Acme Web?" }),
  ).toBeVisible();
  await expect(page).toHaveTitle(/^Sign out of /);
  await expectAccessibleInBothSchemes(page);
  const confirmation = page.url();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(`${SIGNED_OUT}?state=bye`);
  expect(landing.url()).toBe(`${SIGNED_OUT}?state=bye`);
  expect(errors).toEqual([]);

  await page.goto(confirmation);
  await expect(
    page.getByRole("heading", { name: "This sign-out was already answered" }),
  ).toBeVisible();
  await page.goto(web.path());
  await expect(page.getByLabel("Email address")).toHaveValue("");
});

test("a sign-out with nowhere to return says how it ended", async ({ page, browser, scratch }) => {
  const { issuer } = scratch;
  await page.goto(`${issuer}/logout`);
  await expect(page.getByRole("heading", { level: 1, name: "Sign out?" })).toBeVisible();
  const confirmation = page.url();
  await page.getByRole("button", { name: "Stay signed in" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "You're still signed in" }),
  ).toBeVisible();

  await page.goto(`${issuer}/logout`);
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "You're signed out" })).toBeVisible();

  const context = await browser.newContext();
  const other = await context.newPage();
  await other.goto(confirmation);
  await expect(
    other.getByRole("heading", { level: 1, name: "This sign-out is not open in this browser" }),
  ).toBeVisible();
  await context.close();
});

test("a social provider signs in and comes back through the page to the client", async ({
  page,
  scratch,
}) => {
  const landing = clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const provider = await startProvider();
  try {
    await admin(scratch.admin, "SocialProviderService/CreateSocialProvider", {
      parent: scratch.name,
      socialProvider: {
        id: "acme",
        kind: "SOCIAL_PROVIDER_KIND_OIDC",
        displayName: "Acme ID",
        enabled: true,
        allowSignUp: true,
        clientId: provider.clientId,
        clientSecret: provider.clientSecret,
        oidc: { issuer: provider.issuer },
      },
    });
    const email = uniqueEmail("social");
    provider.answer({ claims: { sub: "acme-user-1", email, email_verified: true } });
    const web = await hostedClient(scratch);
    await page.goto(web.path());
    await page.getByRole("button", { name: "Continue with Acme ID" }).click();
    await expectCode(page, landing);

    provider.answer({ error: "access_denied" });
    await page.goto(web.path({ prompt: "login" }));
    await page.getByRole("button", { name: "Continue with Acme ID" }).click();
    await expect(page.getByRole("alert")).not.toBeEmpty();
    await expect(page.getByLabel("Email address")).toBeVisible();
  } finally {
    await provider.close();
  }
});
