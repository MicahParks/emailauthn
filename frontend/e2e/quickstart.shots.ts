import { dashboardContext, deleteProjectsNamed, INSTANCE_ADMIN } from "./api";
import { openPage } from "./pages";
import {
  capturedEmail,
  expect,
  SAMPLE,
  samplePage,
  section,
  SIGN_IN,
  signInElement,
  test,
  USER_BUTTON,
} from "./shots";

const EXAMPLE = "Example";

test("the local-mode sign-in page", async ({ page, shoot }) => {
  await page.context().clearCookies();
  await page.goto("/login");
  await expect(page.getByLabel("Email address")).toHaveValue(INSTANCE_ADMIN);
  await shoot(
    page.locator("main > div").filter({ has: page.getByLabel("Email address") }),
    "quickstart/sign-in",
  );
});

test("the Example project, its keys, its origins, the sample app, and its email", async ({
  page,
  shoot,
  adminState,
}) => {
  const instanceAdmin = await dashboardContext(adminState);
  await deleteProjectsNamed(instanceAdmin, EXAMPLE);
  try {
    await openPage(page, "/dashboard");
    await page.getByRole("button", { name: "Create the Example project" }).click();
    const card = page
      .locator("li")
      .filter({ has: page.getByRole("heading", { name: "Example project created" }) });
    await expect(card.getByText("It is shown this once")).toBeVisible();
    const publishableKey = (await card.getByText(/^ea_pk_/).textContent())!.trim();
    await shoot(card, "quickstart/example-project");

    await card.getByRole("link", { name: /Open the project/ }).click();
    await page.getByRole("link", { name: "API keys" }).click();
    const origins = section(page, "Allowed origins");
    await origins.getByLabel("Add an origin").fill(SAMPLE);
    await origins.getByRole("button", { name: "Add" }).click();
    await expect(origins.getByText(SAMPLE, { exact: true })).toBeVisible();
    await shoot(origins, "quickstart/allowed-origins");

    const project = `projects/${new URL(page.url()).pathname.split("/")[3]}`;
    const sample = await samplePage(page, publishableKey, USER_BUTTON + SIGN_IN);
    await sample.getByLabel("Email address").fill("ada@example.com");
    await sample.getByRole("button", { name: /Email me a code/ }).click();
    await expect(sample.getByLabel("Sign-in code")).toBeVisible();
    await shoot(signInElement(sample), "quickstart/sample-code", { pad: 24 });
    const { code } = await capturedEmail(instanceAdmin, project, "ada@example.com");
    await sample.getByLabel("Sign-in code").fill(code);
    await sample.getByRole("button", { name: "Account menu: ada@example.com" }).click();
    await expect(sample.getByRole("menuitem", { name: "Sign out" })).toBeVisible();
    await shoot(
      [sample.locator("emailauthn-user-button"), sample.getByRole("menu"), signInElement(sample)],
      "quickstart/sample-signed-in",
      { pad: 24, keepFocus: true },
    );
    await sample.close();

    await page.getByRole("link", { name: "Email log" }).first().click();
    await page.getByRole("list", { name: "Captured emails" }).getByRole("button").first().click();
    await expect(page.getByRole("article", { name: "Email to ada@example.com" })).toBeVisible();
    await shoot(page.locator("main"), "quickstart/email-log", { patterns: ["\\b\\d{6}\\b"] });
  } finally {
    await deleteProjectsNamed(instanceAdmin, EXAMPLE);
    await instanceAdmin.dispose();
  }
});
