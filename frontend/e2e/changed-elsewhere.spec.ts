import type { Page } from "@playwright/test";

import { admin, lastSegment, update } from "./api";
import {
  changedElsewhere,
  expectSaveRefused,
  expectStaleDeleteWaits,
  reload,
  UNCHANGED,
} from "./changed";
import {
  accessibilityFailures,
  addTo,
  flip,
  openDialog,
  openPage,
  toast,
  trackErrors,
  uploadLogo,
} from "./pages";
import { expect, test } from "./scratch";

async function returnToTab(page: Page): Promise<void> {
  await page.clock.fastForward(60_000);
  await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
}

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`in the ${colorScheme} theme`, () => {
    test.use({ colorScheme });

    test("a sign-in policy changed elsewhere refuses a save until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await openPage(page, scratch.path("/sign-in"));
      await flip(page, "Sign in with a password");
      await update(scratch, "signInPolicy", { signUpsEnabled: false });

      const save = page.getByRole("button", { name: "Save changes" });
      const notice = changedElsewhere(page, "This sign-in policy");
      await expectSaveRefused(notice, save);

      await expect(notice.getByRole("button", { name: "Reload" })).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(notice).toHaveCount(0);
      await expect(page.getByRole("switch", { name: "Allow sign-ups" })).not.toBeChecked();
      await expect(page.getByRole("switch", { name: "Sign in with a password" })).not.toBeChecked();
      await flip(page, "Sign in with a password");
      await save.click();
      await expect(toast(page, "Sign-in methods saved.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("branding changed elsewhere refuses a save, and the page's own logo upload does not", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await openPage(page, scratch.path("/design"));
      const product = page.getByRole("textbox", { name: /^Product name/ });
      const save = page.getByRole("button", { name: "Save branding" });
      await product.fill("Acme");
      await uploadLogo(page.locator("wa-file-input").first());
      await expect(toast(page, "Light logo saved.")).toBeVisible();
      await save.click();
      await expect(toast(page, "Branding saved.")).toBeVisible();

      await product.fill("Acme Two");
      await update(scratch, "branding", { footerText: "Acme, Inc." });
      const notice = changedElsewhere(page, "This branding");
      await expectSaveRefused(notice, save);

      await reload(notice);
      await expect(product).toHaveValue("Acme");
      await expect(page.getByRole("textbox", { name: /^Footer text/ })).toHaveValue("Acme, Inc.");
      await product.fill("Acme Two");
      await save.click();
      await expect
        .poll(async () => {
          const { branding } = await admin<{ branding: { productName: string } }>(
            scratch.admin,
            "BrandingService/GetBranding",
            { name: `${scratch.name}/branding` },
          );
          return branding.productName;
        })
        .toBe("Acme Two");
      await expect(save).toBeDisabled();
      expect(errors).toEqual([]);
    });

    test("abuse rules changed elsewhere wait for a reload, and a change made on the page keeps its unsaved limits", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      await openPage(page, scratch.path("/abuse"));
      await update(scratch, "abuseRules", { blockDisposableEmails: true });

      await addTo(page, "Add an allowed domain", "example.com");
      const notice = changedElsewhere(page, "These abuse rules");
      await expect(notice).toContainText(UNCHANGED);
      await expect(page.getByRole("button", { name: "Remove example.com" })).toHaveCount(0);
      expect(await accessibilityFailures(page)).toEqual([]);

      await reload(notice);
      await expect(page.getByRole("switch", { name: "Block disposable addresses" })).toBeChecked();
      await page.getByRole("spinbutton", { name: /^Failed sign-ins per IP address/ }).fill("40");
      await addTo(page, "Add an allowed domain", "example.com");
      await expect(page.getByRole("button", { name: "Remove example.com" })).toBeVisible();
      await page.getByRole("button", { name: "Save changes" }).click();
      await expect(toast(page, "Abuse rules saved.")).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("an email provider changed elsewhere is neither saved over nor removed until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const name = `${scratch.name}/emailProvider`;
      const changeElsewhere = (replyTo: string) =>
        admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
          emailProvider: { name, replyTo },
          updateMask: "replyTo",
        });
      await admin(scratch.admin, "EmailProviderService/UpdateEmailProvider", {
        emailProvider: {
          name,
          fromAddress: "auth@example.com",
          postmark: { serverToken: "0123456789abcdef" },
        },
      });
      await openPage(page, scratch.path("/provider"));
      const fromName = page.getByRole("textbox", { name: /^From name/ });
      const save = page.getByRole("button", { name: "Save provider" });
      await fromName.fill("Acme");
      await changeElsewhere("help@example.com");
      const notice = changedElsewhere(page, "This email provider");
      await expectSaveRefused(notice, save);

      await reload(notice);
      await expect(page.getByRole("textbox", { name: /^Reply-to/ })).toHaveValue(
        "help@example.com",
      );
      await expect(fromName).toHaveValue("");
      await fromName.fill("Acme");
      await save.click();
      await expect(toast(page, /^Provider saved\./)).toBeVisible();

      await changeElsewhere("support@example.com");
      const remove = async () => {
        await page.getByRole("button", { name: "Remove provider" }).click();
        await openDialog(page).getByRole("button", { name: "Remove provider" }).click();
      };
      await expectStaleDeleteWaits(notice, remove);
      await remove();
      await expect(toast(page, /^Provider removed\./)).toBeVisible();
      expect(errors).toEqual([]);
    });

    test("a first email provider saved in another page refuses this page's first save until it is reloaded", async ({
      page,
      scratch,
    }) => {
      const errors = trackErrors(page);
      const other = await page.context().newPage();
      await page.clock.install();
      await openPage(page, scratch.path("/provider"));
      await openPage(other, scratch.path("/provider"));
      const draft = async (on: Page, kind: string, secret: RegExp, from: string) => {
        await on.getByRole("radio", { name: kind }).click();
        await on.getByRole("textbox", { name: /^From address/ }).fill(from);
        await on.getByRole("textbox", { name: secret }).fill("0123456789abcdef");
      };
      const from = page.getByRole("textbox", { name: /^From address/ });
      const save = page.getByRole("button", { name: "Save provider" });

      await draft(page, "Resend", /^API key/, "second@example.com");
      await draft(other, "Postmark", /^Server API token/, "first@example.com");
      await other.getByRole("button", { name: "Save provider" }).click();
      await expect(toast(other, /^Provider saved\./)).toBeVisible();
      await other.close();

      await returnToTab(page);
      await expect(page.getByRole("button", { name: "Remove provider" })).toBeVisible();
      await expect(page.getByRole("radio", { name: "Resend" })).toBeChecked();
      await expect(from).toHaveValue("second@example.com");
      const notice = changedElsewhere(page, "This email provider");
      await expectSaveRefused(notice, save);

      await reload(notice);
      await expect(page.getByRole("radio", { name: "Postmark" })).toBeChecked();
      await expect(from).toHaveValue("first@example.com");
      await expect(page.getByText("Stored: …cdef. Leave this blank to keep it.")).toBeVisible();
      await page.getByRole("textbox", { name: /^From name/ }).fill("Acme");
      await save.click();
      await expect(toast(page, /^Provider saved\./)).toBeVisible();
      expect(errors).toEqual([]);
    });
  });
}

test("a logo written after its branding or client changed elsewhere waits for a reload", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  await openPage(page, scratch.path("/design"));
  const logo = page.locator("wa-file-input").first();
  await update(scratch, "branding", { footerText: "Acme, Inc." });
  await uploadLogo(logo);
  const branding = changedElsewhere(page, "This branding");
  await expect(branding).toContainText(UNCHANGED);
  await reload(branding);
  await uploadLogo(logo);
  await expect(toast(page, "Light logo saved.")).toBeVisible();

  const { oidcClient } = await admin<{ oidcClient: { name: string } }>(
    scratch.admin,
    "OidcClientService/CreateOidcClient",
    {
      parent: scratch.name,
      oidcClient: {
        displayName: "Grafana",
        kind: "OIDC_CLIENT_KIND_PUBLIC",
        redirectUris: ["https://grafana.example.com/callback"],
      },
    },
  );
  await openPage(page, scratch.path(`/oidc/${lastSegment(oidcClient.name)}`));
  await admin(scratch.admin, "OidcClientService/UpdateOidcClient", {
    oidcClient: { name: oidcClient.name, alwaysReauthenticate: true },
    updateMask: "alwaysReauthenticate",
  });
  const clientLogo = page.locator("wa-file-input").first();
  await uploadLogo(clientLogo);
  const client = changedElsewhere(page, "This client");
  await expect(client).toContainText(UNCHANGED);
  await reload(client);
  await uploadLogo(clientLogo);
  await expect(toast(page, "Logo saved.")).toBeVisible();
  expect(errors).toEqual([]);
});
