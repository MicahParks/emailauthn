import type { Page } from "@playwright/test";

import { admin, update } from "./api";
import { hostedClient, nativeClient, requestCode } from "./hosted";
import { authorizePath, openPage } from "./pages";
import { each, expect, section, test } from "./shots";

const HINT = "Qx7w";

function hosted(page: Page) {
  return each(page.locator("main > :is(p, div, wa-card)"));
}

test("the OpenID Connect page and a client's page", async ({ page, rewrite, scratch, shoot }) => {
  rewrite(
    "OidcClientService/GetOidcClient",
    (body: { oidcClient: { secrets: { hint: string }[] } }) => {
      for (const secret of body.oidcClient.secrets) secret.hint = HINT;
      return body;
    },
  );
  const { group } = await admin<{ group: { name: string } }>(
    scratch.admin,
    "ProjectGroupService/CreateProjectGroup",
    { parent: scratch.name, group: { displayName: "Admins" } },
  );
  await hostedClient(scratch);
  await nativeClient(scratch);
  await hostedClient(
    scratch,
    {
      displayName: "Grafana",
      postLogoutRedirectUris: ["https://grafana.example.com/login"],
      allowedGroups: [group.name],
    },
    "https://grafana.example.com/login/generic_oauth",
  );

  await openPage(page, scratch.path("/oidc"));
  await expect(page.getByRole("table", { name: "OpenID Connect clients" })).toContainText(
    "Grafana",
  );
  await shoot(section(page, "Provider"), "integrate/openid-connect/provider");
  await shoot(section(page, "Clients"), "integrate/openid-connect/clients");

  await page.getByRole("link", { name: "Grafana" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Grafana" })).toBeVisible();
  await expect(page.getByRole("table", { name: "Client secrets" })).toContainText("ea_cs_");
  const main = page.locator("main");
  await shoot(
    [
      main.getByRole("link", { name: "OpenID Connect" }),
      main.locator("header"),
      section(page, "Details"),
      section(page, "Client secrets"),
    ],
    "integrate/openid-connect/client",
  );
  await shoot(section(page, "Who may sign in"), "integrate/openid-connect/client-access");
});

test.describe("the hosted pages", () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test("the sign-in page, the sign-out confirmation, and the error page", async ({
    page,
    scratch,
    shoot,
  }) => {
    await update(scratch, "branding", {
      productName: "Acme",
      supportUri: "https://acme.example.com/support",
    });
    const web = await hostedClient(scratch);

    await page.goto(web.path());
    await expect(page.getByLabel("Email address")).toBeVisible();
    await shoot(await hosted(page), "integrate/openid-connect/hosted-sign-in", { pad: 32 });

    await page.goto(`${scratch.issuer}/logout?client_id=${web.id}`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Sign out of Acme Web?" }),
    ).toBeVisible();
    await shoot(await hosted(page), "integrate/openid-connect/sign-out", { pad: 32 });

    const response = await page.goto(
      authorizePath(scratch.issuer, web.id, "https://app.example.com/oauth/callback"),
    );
    expect(response?.status()).toBe(400);
    await shoot(page.locator("main"), "integrate/openid-connect/error", { pad: 32 });
  });

  test("the confirmation after a link approved on another device", async ({
    page,
    browser,
    scratch,
    shoot,
  }) => {
    const web = await hostedClient(scratch);
    const email = await requestCode(page, web.path(), "ada@example.com");
    const { link } = await web.email(email);
    const other = await browser.newContext();
    const phone = await other.newPage();
    await phone.goto(link);
    await phone.getByRole("button", { name: "Approve" }).click();
    await expect(phone.getByRole("heading", { name: "Sign-in approved" })).toBeVisible();
    await other.close();

    await expect(
      page.getByRole("heading", { level: 1, name: `Continue as ${email}?` }),
    ).toBeVisible();
    await shoot(await hosted(page), "sign-in/email/hosted-confirm", { pad: 32 });
  });
});
