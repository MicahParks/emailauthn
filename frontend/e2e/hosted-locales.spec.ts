import { clientLanding, hostedClient, nativeClient } from "./hosted";
import { uniqueEmail } from "./mail";
import { accessibilityFailures, authorizePath, trackErrors } from "./pages";
import { expect, test } from "./scratch";
import { WEB_REDIRECT } from "./world";

const CLIENT_ORIGIN = new URL(WEB_REDIRECT).origin;

test.use({ storageState: { cookies: [], origins: [] } });

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test("ui_locales sets the language of the sign-in, its email, and the sign-out", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  clientLanding(page, CLIENT_ORIGIN, "Acme Web");
  const web = await hostedClient(scratch);
  const email = uniqueEmail("hosted");
  await page.goto(web.path({ ui_locales: "xx de" }));
  await expect(
    page.getByRole("heading", { level: 1, name: "Bei Acme Web anmelden" }),
  ).toBeVisible();
  await expect(page).toHaveTitle("Bei Acme Web anmelden");
  await expect(page.locator("html")).toHaveAttribute("lang", "de");
  await expect(page.locator("emailauthn-sign-in")).toHaveAttribute("locale", "de");
  await expect(
    page.getByText(`Nach der Anmeldung kehren Sie zu ${CLIENT_ORIGIN} zurück.`),
  ).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);

  await page.getByLabel("E-Mail-Adresse").fill(email);
  await page.getByLabel("E-Mail-Adresse").press("Enter");
  const code = page.getByLabel("Anmeldecode");
  await expect(code).toBeVisible();
  const sent = await web.email(email);
  expect(sent.subject).toMatch(/^(Bei .+ anmelden|Willkommen bei .+)$/);
  await code.pressSequentially("000000");
  await expect(
    page.getByRole("alert").filter({ hasText: "Dieser Code stimmt nicht." }),
  ).toBeVisible();
  await code.fill("");
  await code.pressSequentially(sent.code);
  await expect(page).toHaveURL(new RegExp(`^${WEB_REDIRECT}\\?`));

  const app = await nativeClient(scratch);
  await page.goto(app.path({ ui_locales: "de" }));
  await expect(
    page.getByRole("heading", { level: 1, name: `Als ${email} weiter zu Acme iOS?` }),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "de");
  await expect(page.getByRole("button", { name: "Weiter", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Anderes Konto verwenden" }).click();
  await expect(page.getByLabel("E-Mail-Adresse")).toHaveValue("");

  const logout = new URLSearchParams({ client_id: web.id, ui_locales: "de" });
  await page.goto(`${scratch.issuer}/logout?${logout}`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Von Acme Web abmelden?" }),
  ).toBeVisible();
  await expect(page).toHaveTitle(/^Von .+ abmelden$/);
  await expect(page.locator("html")).toHaveAttribute("lang", "de");
  await expect(page.getByRole("button", { name: "Angemeldet bleiben" })).toBeVisible();
  await page.getByRole("button", { name: "Abmelden", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Sie sind abgemeldet" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("the server's error page speaks the language ui_locales asks for", async ({
  page,
  scratch,
}) => {
  const unknown = (extra: Record<string, string>) =>
    authorizePath(scratch.issuer, "no-such-client", WEB_REDIRECT, extra);
  const german = await page.goto(unknown({ ui_locales: "de" }));
  expect(german?.status()).toBe(400);
  await expect(
    page.getByRole("heading", { level: 1, name: "Dieser Anmeldelink funktioniert nicht" }),
  ).toBeVisible();
  await expect(page).toHaveTitle("Dieser Anmeldelink funktioniert nicht");
  await expect(page.locator("html")).toHaveAttribute("lang", "de");
  await expect(page.getByText("OIDC_CLIENT_UNKNOWN")).toBeVisible();

  const english = await page.goto(unknown({ ui_locales: "xx" }));
  expect(english?.status()).toBe(400);
  await expect(
    page.getByRole("heading", { level: 1, name: "This sign-in link does not work" }),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
});

test.describe("in a French browser", () => {
  test.use({ locale: "fr-FR" });

  test("a page asked for no language follows the browser's, and ui_locales comes first", async ({
    page,
    scratch,
  }) => {
    await page.goto(authorizePath(scratch.issuer, "no-such-client", WEB_REDIRECT));
    await expect(
      page.getByRole("heading", { level: 1, name: "Ce lien de connexion ne fonctionne pas" }),
    ).toBeVisible();

    await page.goto("/auth/login?login=nope");
    await expect(
      page.getByRole("heading", { level: 1, name: "Cette connexion n'existe pas" }),
    ).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "fr");

    const web = await hostedClient(scratch);
    await page.goto(web.path());
    await expect(
      page.getByRole("heading", { level: 1, name: "Connexion à Acme Web" }),
    ).toBeVisible();
    await expect(page.getByLabel("Adresse e-mail")).toBeVisible();

    await page.goto(web.path({ ui_locales: "de" }));
    await expect(
      page.getByRole("heading", { level: 1, name: "Bei Acme Web anmelden" }),
    ).toBeVisible();
  });
});
