import { admin, update } from "./api";
import { changedElsewhere, expectSaveRefused, reload, UNCHANGED } from "./changed";
import {
  accessibilityFailures,
  addTo,
  flip,
  holdCalls,
  openDialog,
  openPage,
  toast,
  trackErrors,
} from "./pages";
import { expect, test, type Scratch } from "./scratch";

function changeElsewhere(scratch: Scratch) {
  return update(scratch, "project", { codeLength: 8 });
}

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    test("a save over settings changed elsewhere is refused until the page reloads them", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await openPage(page, scratch.path("/settings"));
      const name = page.getByRole("textbox", { name: /^Project name/ });
      const codeLength = page.getByRole("spinbutton", { name: /^Code length/ });
      await expect(codeLength).toHaveValue("6");
      await name.fill("Renamed here");
      await changeElsewhere(scratch);

      const save = page.getByRole("button", { name: "Save changes" });
      const notice = changedElsewhere(page, "This project");
      await expectSaveRefused(notice, save);

      await reload(notice);
      await expect(save).toHaveCount(0);
      await expect(codeLength).toHaveValue("8");
      await expect(name).not.toHaveValue("Renamed here");

      await name.fill("Renamed here");
      await save.click();
      await expect(toast(page, "Settings saved.")).toBeVisible();
      const { project } = await admin<{ project: { displayName: string; codeLength: number } }>(
        scratch.admin,
        "ProjectService/GetProject",
        { name: scratch.name },
      );
      expect(project).toMatchObject({ displayName: "Renamed here", codeLength: 8 });
      expect(errors).toEqual([]);
    });

    test("a redirect URI added to a project changed elsewhere waits for a reload", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await openPage(page, scratch.path("/keys"));
      await changeElsewhere(scratch);

      const uri = "https://app.example.com/auth/callback";
      await addTo(page, "Add a redirect URI", uri);
      const notice = changedElsewhere(page, "This project");
      await expect(notice).toContainText(UNCHANGED);
      await expect(page.getByRole("button", { name: `Remove ${uri}` })).toHaveCount(0);
      const field = page.getByRole("textbox", { name: "Add a redirect URI" });
      await expect(field).toHaveValue(uri);
      expect(await accessibilityFailures(page)).toEqual([]);

      await reload(notice);
      await field.press("Enter");
      await expect(page.getByRole("button", { name: `Remove ${uri}` })).toBeVisible();
      await expect(field).toHaveValue("");
      expect(errors).toEqual([]);
    });

    test("an API key is renamed, a revoked one too", async ({ page, scratch }) => {
      const errors = trackErrors(page);
      const { apiKey } = await admin<{ apiKey: { name: string } }>(
        scratch.admin,
        "ApiKeyService/CreateApiKey",
        { parent: scratch.name, apiKey: { displayName: "CI server", kind: "API_KEY_KIND_SECRET" } },
      );
      await openPage(page, scratch.path("/keys"));
      const row = (name: string) => page.getByRole("row").filter({ hasText: name });
      await row("CI server").getByRole("button", { name: "Rename" }).click();
      const dialog = openDialog(page);
      const name = dialog.getByRole("textbox", { name: /^Name/ });
      await expect(name).toHaveValue("CI server");
      expect(await accessibilityFailures(page)).toEqual([]);
      await name.fill("Build pipeline");
      await dialog.getByRole("button", { name: "Rename" }).click();
      await expect(toast(page, "Key renamed.")).toBeVisible();
      await expect(row("Build pipeline")).toBeVisible();
      await expect(row("CI server")).toHaveCount(0);

      await admin(scratch.admin, "ApiKeyService/RevokeApiKey", { name: apiKey.name });
      await page.reload();
      await flip(page, "Show revoked");
      await expect(row("Build pipeline")).toContainText("Revoked");
      await expect(row("Build pipeline").getByRole("button", { name: "Revoke" })).toHaveCount(0);
      await row("Build pipeline").getByRole("button", { name: "Rename" }).click();
      await name.fill("Retired pipeline");
      await dialog.getByRole("button", { name: "Rename" }).click();
      await expect(row("Retired pipeline")).toContainText("Revoked");
      await expect(dialog).toHaveCount(0);

      const { apiKeys } = await admin<{ apiKeys: { displayName: string }[] }>(
        scratch.admin,
        "ApiKeyService/ListApiKeys",
        { parent: scratch.name, showRevoked: true },
      );
      expect(apiKeys.map((key) => key.displayName)).toContain("Retired pipeline");
      expect(errors).toEqual([]);
    });
  });
}

test("what is typed while the settings are saved stays, to be saved next", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/settings"));
  const name = page.getByRole("textbox", { name: /^Project name/ });
  const codeLength = page.getByRole("spinbutton", { name: /^Code length/ });
  const save = page.getByRole("button", { name: "Save changes" });
  const saving = await holdCalls(page, "ProjectService/UpdateProject");
  await name.fill("Renamed here");
  await name.press("Enter");
  await expect(save).toHaveAttribute("aria-busy", "true");
  await name.press("Enter");
  await name.fill("Renamed again");
  await codeLength.fill("8");
  saving.release();
  await expect(toast(page, "Settings saved.")).toBeVisible();
  expect(saving.count()).toBe(1);
  await expect(name).toHaveValue("Renamed again");
  await expect(codeLength).toHaveValue("8");

  await save.click();
  await expect(save).toHaveCount(0);
  const { project } = await admin<{ project: { displayName: string; codeLength: number } }>(
    scratch.admin,
    "ProjectService/GetProject",
    { name: scratch.name },
  );
  expect(project).toMatchObject({ displayName: "Renamed again", codeLength: 8 });
  expect(errors).toEqual([]);
});
