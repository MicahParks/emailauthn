import { signedInBrowserContext } from "./api";
import { uniqueEmail } from "./mail";
import { accessibilityFailures, openDialog, openPage, patchAnswer, trackErrors } from "./pages";
import { expect, test } from "./scratch";
import { workspacePath } from "./world";

test.describe("as an instance admin", () => {
  test("a project is created and deleted, and the instance security log keeps both", async ({
    page,
  }) => {
    const errors = trackErrors(page);
    const name = `E2E ${crypto.randomUUID().slice(0, 8)}`;
    await openPage(page, "/dashboard");
    await page.getByRole("button", { name: "New project" }).click();
    await page.getByLabel("Project name").fill(name);
    await page.getByRole("button", { name: "Create project" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
    await expect(page.getByText("This project's emails are logged, not sent.")).toBeVisible();

    await page.getByRole("link", { name: "Settings", exact: true }).click();
    await page.getByRole("button", { name: "Delete project" }).click();
    await page.getByLabel(`Type ${name} to confirm`).fill(name);
    await openDialog(page).getByRole("button", { name: "Delete project" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
    await expect(page.getByRole("link", { name })).toHaveCount(0);

    await openPage(page, "/dashboard/security?scope=projects");
    const rows = page.getByRole("row").filter({ hasText: name });
    await expect(rows.filter({ hasText: "Project created" })).toContainText(`${name} (deleted)`);
    await expect(rows.filter({ hasText: "Project deleted" })).toContainText(`${name} (deleted)`);
    expect(errors).toEqual([]);
  });

  test("a bootstrap token that is still set is warned about", async ({ page }) => {
    await openPage(page, "/dashboard");
    const warning = page.getByText("This instance still accepts its bootstrap token.");
    await expect(warning).toHaveCount(0);

    await patchAnswer(page, "InstanceService/GetInstance", (body) => ({
      ...body,
      instance: { ...body.instance, bootstrapTokenSet: true },
    }));
    await page.reload();
    await expect(warning).toBeVisible();
    await openPage(page, "/dashboard/instance");
    await expect(warning).toBeVisible();
  });
});

test("a project list longer than a page loads the rest when asked", async ({ page, scratch }) => {
  const errors = trackErrors(page);
  await patchAnswer(
    page,
    "ProjectService/ListProjects",
    (body: { projects: { name: string }[] }, request) => {
      const { pageToken } = request.postDataJSON() as { pageToken?: string };
      const second = pageToken === "second";
      const projects = body.projects.filter(
        (project) => (project.name === scratch.name) === second,
      );
      return second ? { projects } : { projects, nextPageToken: "second" };
    },
    { pageSize: 200 },
  );
  await openPage(page, "/dashboard");
  const project = page.locator(`a[href="${scratch.path("")}"]`);
  const more = page.getByRole("button", { name: "Load more" });
  await expect(more).toBeVisible();
  await expect(project).toHaveCount(0);
  expect(await accessibilityFailures(page)).toEqual([]);

  await more.click();
  await expect(project).toBeVisible();
  await expect(more).toHaveCount(0);
  expect(errors).toEqual([]);
});

test.describe("as an owner", () => {
  test.use({ actor: "owner" });

  test("the project list holds the owner's project and no way to create one", async ({ page }) => {
    await openPage(page, "/dashboard");
    await expect(page.getByRole("link", { name: /E2E/ })).toHaveAttribute(
      "href",
      workspacePath("/dashboard/projects/:project"),
    );
    await expect(page.getByRole("button", { name: "New project" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Security" })).toHaveCount(0);
    await openPage(page, "/dashboard/security");
    await expect(
      page.getByRole("heading", { name: "Only an instance admin reads this log" }),
    ).toBeVisible();
  });

  test("a project the owner is not in is a missing page", async ({ page }) => {
    await openPage(page, "/dashboard/projects/00000000-0000-7000-8000-000000000000/keys");
    await expect(
      page.getByRole("heading", { level: 1, name: "This page does not exist" }),
    ).toBeVisible();
  });
});

test("an invitee accepts on the project list, opens the project, and leaves it", async ({
  browser,
  invite,
}) => {
  const email = uniqueEmail("invitee");
  await invite(email, "developer");
  const context = await signedInBrowserContext(browser, email);
  const page = await context.newPage();
  const errors = trackErrors(page);

  await openPage(page, "/dashboard");
  await expect(page.getByText("invited you as developer.")).toBeVisible();
  await page.getByRole("button", { name: "Accept" }).click();
  await expect(page).toHaveURL(new RegExp(`${workspacePath("/dashboard/projects/:project")}$`));
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();

  await page.getByRole("link", { name: "Team" }).click();
  await expect(page.getByRole("row").filter({ hasText: email })).toContainText("You");
  await page.getByRole("button", { name: "Leave project" }).click();
  await openDialog(page).getByRole("button", { name: "Leave project" }).click();
  await expect(page.getByRole("heading", { name: "You are not in a project yet" })).toBeVisible();
  expect(errors).toEqual([]);
  await context.close();
});
