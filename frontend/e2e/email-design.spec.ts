import type { Locator, Page } from "@playwright/test";

import { admin, update } from "./api";
import { hostedClient } from "./hosted";
import {
  accessibilityFailures,
  imageSlot,
  openDialog,
  openPage,
  toast,
  trackErrors,
} from "./pages";
import { expect, test, type Scratch } from "./scratch";

type Branding = {
  branding: {
    productName: string;
    footerText?: string;
    termsUri?: string;
    privacyUri?: string;
    supportUri?: string;
    logoUri?: string;
    iconUri?: string;
  };
};

async function squarePng(page: Page, side: number): Promise<Buffer> {
  const url = await page.evaluate((size) => {
    const canvas = document.createElement("canvas");
    canvas.width = size;
    canvas.height = size;
    const context = canvas.getContext("2d")!;
    context.fillStyle = "#6d28d9";
    context.fillRect(0, 0, size, size);
    return canvas.toDataURL("image/png");
  }, side);
  return Buffer.from(url.slice(url.indexOf(",") + 1), "base64");
}

async function upload(page: Page, title: string, side: number): Promise<void> {
  await imageSlot(page, title)
    .locator('input[type="file"]')
    .setInputFiles({
      name: `${side}.png`,
      mimeType: "image/png",
      buffer: await squarePng(page, side),
    });
}

async function pick(section: Locator, select: string, option: string | RegExp): Promise<void> {
  await section.getByRole("combobox", { name: select }).click();
  await section.getByRole("option", { name: option }).click();
}

function saved(scratch: Scratch) {
  return admin<Branding>(scratch.admin, "BrandingService/GetBranding", {
    name: `${scratch.name}/branding`,
  });
}

test("the terms, privacy, and support links are saved, and one that is not https is refused", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/design"));
  const terms = page.getByRole("textbox", { name: "Terms of service" });
  const save = page.getByRole("button", { name: "Save branding" });
  await terms.fill("https://example.com/terms");
  await page.getByRole("textbox", { name: "Privacy policy" }).fill("https://example.com/privacy");
  await page.getByRole("textbox", { name: /^Support/ }).fill("https://example.com/support");
  await save.click();
  await expect(toast(page, "Branding saved.")).toBeVisible();
  expect((await saved(scratch)).branding).toMatchObject({
    termsUri: "https://example.com/terms",
    privacyUri: "https://example.com/privacy",
    supportUri: "https://example.com/support",
  });

  await page.reload();
  await expect(terms).toHaveValue("https://example.com/terms");
  await terms.fill("http://example.com/terms");
  await save.click();
  await expect(page.getByText("The terms URI must be an https URL.")).toBeVisible();
  expect(await accessibilityFailures(page)).toEqual([]);
  expect((await saved(scratch)).branding.termsUri).toBe("https://example.com/terms");
  expect(errors).toEqual([]);
});

test("an icon is a square PNG of 32 px or more, is the hosted page's icon, and is removed in its own slot", async ({
  page,
  browser,
  scratch,
}) => {
  const errors = trackErrors(page);
  const client = await hostedClient(scratch);
  const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  const hosted = await visitor.newPage();
  const favicon = hosted.locator('link[rel="icon"]');
  await openPage(page, scratch.path("/design"));
  const icon = imageSlot(page, "Icon");
  await expect(icon).toContainText("No icon");

  await upload(page, "Icon", 16);
  await expect(icon.getByText("An icon is a square PNG of 32 to 512 pixels")).toBeVisible();
  await upload(page, "Icon", 64);
  await expect(toast(page, "Icon saved.")).toBeVisible();
  await expect(icon.getByRole("img", { name: "Icon" })).toBeVisible();
  const { iconUri } = (await saved(scratch)).branding;
  expect(iconUri).toContain("/icon");
  expect(await accessibilityFailures(page)).toEqual([]);
  await hosted.goto(client.path());
  await expect(hosted.getByLabel("Email address")).toBeVisible();
  await expect(favicon).toHaveAttribute("href", iconUri ?? "");

  await icon.getByRole("button", { name: "Remove" }).click();
  await openDialog(page).getByRole("button", { name: "Remove icon" }).click();
  await expect(toast(page, "Icon removed.")).toBeVisible();
  await expect(icon).toContainText("No icon");
  expect((await saved(scratch)).branding.iconUri ?? "").toBe("");
  await hosted.goto(client.path());
  await expect(hosted.getByLabel("Email address")).toBeVisible();
  await expect(favicon).toHaveAttribute("href", "/sign-in.svg");
  await visitor.close();
  expect(errors).toEqual([]);
});

test("a reset puts the branding back to its defaults and deletes the logos, after a confirmation", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await update(scratch, "branding", {
    productName: "Acme",
    footerText: "Acme, Inc.",
    supportUri: "https://example.com/support",
  });
  await openPage(page, scratch.path("/design"));
  const product = page.getByRole("textbox", { name: /^Product name/ });
  await expect(product).toHaveValue("Acme");
  await upload(page, "Light logo", 64);
  await expect(toast(page, "Light logo saved.")).toBeVisible();
  await product.fill("Acme Two");

  const reset = page.getByRole("button", { name: "Reset to defaults" }).first();
  const dialog = openDialog(page);
  await reset.click();
  await expect(dialog).toContainText("Your unsaved branding is discarded.");
  expect(await accessibilityFailures(page)).toEqual([]);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(product).toHaveValue("Acme Two");

  await reset.click();
  await dialog.getByRole("button", { name: "Reset to defaults" }).click();
  await expect(toast(page, "Branding reset to its defaults.")).toBeVisible();
  await expect(product).toHaveValue(/^E2E /);
  await expect(page.getByRole("textbox", { name: /^Footer text/ })).toHaveValue("");
  await expect(page.getByRole("textbox", { name: /^Support/ })).toHaveValue("");
  await expect(imageSlot(page, "Light logo")).toContainText("No logo");
  await expect(page.getByRole("button", { name: "Save branding" })).toBeDisabled();
  const { branding } = await saved(scratch);
  expect(branding.productName).toMatch(/^E2E /);
  expect(branding.logoUri ?? "").toBe("");
  expect(errors).toEqual([]);
});

test("a security notice is previewed by kind with sample details, and its built-in text is read-only", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await update(scratch, "branding", { productName: "Acme" });
  await openPage(page, scratch.path("/design"));
  const copy = page.locator("wa-card").filter({ hasText: "The words in each email, per language" });
  const preview = page.locator("wa-card").filter({ hasText: "What the server would send" });
  const frame = preview.locator('iframe[title="Email preview"]');
  const subject = copy.getByRole("textbox", { name: "Subject" });
  const presets = preview.getByRole("radio", { name: "Code and link" });
  await expect(presets).toBeVisible();

  await pick(copy, "Email", "Security notice");
  await expect(copy.getByText("A security notice's text can't be customized")).toBeVisible();
  await expect(subject).toHaveValue("Your {product} password was changed");
  await expect(subject).not.toBeEditable();
  await expect(copy.getByRole("textbox", { name: "Body" })).toHaveValue(
    "The password for your {product} account was just changed.",
  );
  await expect(copy.getByRole("button", { name: "Save copy" })).toHaveCount(0);
  await expect(preview.getByText("Your Acme password was changed")).toBeVisible();
  await expect(frame).toHaveAttribute(
    "srcdoc",
    /The password for your Acme account was just changed\./,
  );
  await expect(frame).toHaveAttribute("srcdoc", /Safari on macOS/);
  await expect(frame).toHaveAttribute("srcdoc", /203\.0\.113\.7/);
  await expect(presets).toHaveCount(0);
  expect(await accessibilityFailures(page)).toEqual([]);

  await pick(preview, "Notice", "Passkey added");
  await expect(subject).toHaveValue("A passkey was added to your {product} account");
  await expect(preview.getByText("A passkey was added to your Acme account")).toBeVisible();
  await expect(frame).toHaveAttribute("srcdoc", /MacBook Pro/);

  await page.getByRole("textbox", { name: /^Support/ }).fill("https://example.com/support");
  await expect(frame).toHaveAttribute("srcdoc", /Contact Acme support right away\./);

  await pick(copy, "Language", /\(de\)/);
  await expect(subject).toHaveValue("Ihrem Konto bei {product} wurde ein Passkey hinzugefügt");
  await expect(frame).toHaveAttribute("srcdoc", /<html lang="de"/);
  expect(errors).toEqual([]);
});

test("a fixed-shape email is previewed in its one preset, and its copy has only the fields it shows", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/design"));
  const copy = page.locator("wa-card").filter({ hasText: "The words in each email, per language" });
  const preview = page.locator("wa-card").filter({ hasText: "What the server would send" });
  const frame = preview.locator('iframe[title="Email preview"]');
  const preset = (name: string) => preview.getByRole("radio", { name, exact: true });
  await preset("Link").click();
  await expect(preset("Link")).toBeChecked();

  await pick(copy, "Email", "Link social account");
  await expect(preset("Code")).toBeChecked();
  await expect(preset("Code")).toBeDisabled();
  await expect(preset("Link")).toBeDisabled();
  await expect(preview.getByText("This email is always code only.")).toBeVisible();
  await expect(copy.getByText("so the fields it never shows are left out")).toBeVisible();
  await expect(copy.getByRole("textbox", { name: "Code caption" })).toBeVisible();
  await expect(copy.getByRole("textbox", { name: "Button label" })).toHaveCount(0);
  await expect(frame).toHaveAttribute("srcdoc", /Your confirmation code/);
  expect(await accessibilityFailures(page)).toEqual([]);

  await pick(preview, "Email", "Invitation");
  await expect(preset("Link")).toBeChecked();
  await expect(preset("Link")).toBeDisabled();
  await expect(preview.getByText("This email is always link only.")).toBeVisible();
  await expect(copy.getByRole("textbox", { name: "Code caption" })).toHaveCount(0);
  await expect(frame).toHaveAttribute("srcdoc", /Accept invitation/);

  await copy.getByRole("textbox", { name: "Button label" }).fill("Join the team");
  await expect(frame).toHaveAttribute("srcdoc", /Join the team/);
  await copy.getByRole("button", { name: "Save copy" }).click();
  await expect(toast(page, "Copy saved.")).toBeVisible();
  await expect(copy.locator("form").getByText("Customized", { exact: true })).toBeVisible();
  const { templateCopies } = await admin<{
    templateCopies: { name: string; customized?: boolean; buttonLabel: string }[];
  }>(scratch.admin, "BrandingService/ListTemplateCopies", { parent: scratch.name, locale: "en" });
  expect(templateCopies.find((saved) => saved.name.endsWith("/en.invitation"))).toMatchObject({
    customized: true,
    buttonLabel: "Join the team",
  });

  await pick(copy, "Email", "Sign in");
  await expect(preset("Link")).toBeChecked();
  await expect(preset("Code")).toBeEnabled();
  expect(errors).toEqual([]);
});
