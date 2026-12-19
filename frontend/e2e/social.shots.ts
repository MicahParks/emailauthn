import type { Locator, Page } from "@playwright/test";

import { admin } from "./api";
import { startProvider } from "./oidc-provider";
import { openDialog, openPage } from "./pages";
import { dialog, expect, NOW, section, test, type Scratch } from "./shots";

const NONCE = '(?<="nonce": ")[^"]+';

type Form = {
  kind: string;
  slug: string;
  id?: string;
  fields: [string, string][];
  last?: string;
};

const FORMS: Form[] = [
  {
    kind: "Google",
    slug: "google",
    fields: [
      ["Client ID", "1234567890-abc123def456.apps.googleusercontent.com"],
      ["Client secret", "GOCSPX-your-client-secret"],
    ],
  },
  {
    kind: "Apple",
    slug: "apple",
    fields: [
      ["Services ID", "com.example.signin"],
      [
        "Private key (.p8)",
        "-----BEGIN PRIVATE KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBHkwdwIBAQQg...\n-----END PRIVATE KEY-----",
      ],
      ["Team ID", "A1B2C3D4E5"],
      ["Key ID", "F6G7H8J9K0"],
    ],
  },
  {
    kind: "GitHub",
    slug: "github",
    fields: [
      ["Client ID", "Ov23liAbCdEf123456"],
      ["Client secret", "your-client-secret"],
    ],
  },
  {
    kind: "Microsoft",
    slug: "microsoft",
    fields: [
      ["Application (client) ID", "6f1e8b2a-3c4d-4e5f-8a9b-0c1d2e3f4a5b"],
      ["Client secret", "your-client-secret-value"],
      ["Tenant", "organizations"],
    ],
  },
  {
    kind: "GitLab",
    slug: "gitlab",
    fields: [
      ["Application ID", "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9"],
      ["Secret", "gloas-your-application-secret"],
    ],
    last: "GitLab URL",
  },
  {
    kind: "Discord",
    slug: "discord",
    fields: [
      ["Client ID", "1234567890123456789"],
      ["Client secret", "your-client-secret"],
    ],
  },
  {
    kind: "OpenID Connect",
    slug: "oidc",
    id: "corp-sso",
    fields: [
      ["Client ID", "emailauthn"],
      ["Client secret", "your-client-secret"],
      ["Issuer", "https://sso.acme.example"],
      ["Extra scopes", "profile"],
      ["Button label", "Acme SSO"],
    ],
  },
];

async function openAddForm(page: Page, scratch: Scratch): Promise<Locator> {
  await openPage(page, scratch.path("/social-providers"));
  await page.getByRole("button", { name: "Add provider" }).first().click();
  const form = openDialog(page);
  await expect(form.getByRole("textbox", { name: /^ID/ })).toHaveValue("google");
  return form;
}

function callbackUrl(page: Page): Locator[] {
  return [
    dialog(page).locator('[part~="header"]'),
    openDialog(page).getByText(/\/social\/[a-z-]+\/callback$/),
  ];
}

function field(page: Page, label: string): Locator {
  return openDialog(page)
    .locator("wa-input, wa-textarea")
    .filter({ has: page.getByLabel(label, { exact: true }) });
}

async function fitDialog(page: Page) {
  const height = await dialog(page).evaluate((panel) => {
    const body = panel.querySelector('[part~="body"]') ?? panel;
    return panel.scrollHeight + body.scrollHeight - body.clientHeight;
  });
  await page.setViewportSize({ width: 1280, height: Math.max(900, height + 96) });
}

test("the add form, with the callback URL shown before saving", async ({
  page,
  scratch,
  shoot,
}) => {
  const form = await openAddForm(page, scratch);
  await expect(form.getByText(`${scratch.issuer}/social/google/callback`)).toBeVisible();
  await fitDialog(page);
  await shoot(callbackUrl(page), "sign-in/social/add-form", { pad: 0 });
});

for (const { kind, slug, id, fields, last } of FORMS) {
  test(`the ${kind} form`, async ({ page, scratch, shoot }) => {
    const form = await openAddForm(page, scratch);
    await form.getByRole("combobox", { name: "Provider" }).click();
    await form.getByRole("option", { name: kind, exact: true }).click();
    if (id) await form.getByRole("textbox", { name: /^ID/ }).fill(id);
    const callback = `${scratch.issuer}/social/${id ?? slug}/callback`;
    await expect(form.getByText(callback)).toBeVisible();
    for (const [label, value] of fields) await form.getByLabel(label, { exact: true }).fill(value);
    await fitDialog(page);
    await shoot(
      [...callbackUrl(page), field(page, last ?? fields[fields.length - 1][0])],
      `sign-in/social/${slug}/form`,
      { pad: 0 },
    );
  });
}

test("the providers list and a test result", async ({ page, scratch, shoot }) => {
  const provider = await startProvider();
  try {
    for (const [id, kind, clientId, enabled, allowSignUp] of [
      [
        "google",
        "SOCIAL_PROVIDER_KIND_GOOGLE",
        "1234567890-abc123def456.apps.googleusercontent.com",
        true,
        true,
      ],
      ["github", "SOCIAL_PROVIDER_KIND_GITHUB", "Ov23liAbCdEf123456", true, false],
    ] as const) {
      await admin(scratch.admin, "SocialProviderService/CreateSocialProvider", {
        parent: scratch.name,
        socialProvider: {
          id,
          kind,
          clientId,
          clientSecret: "your-client-secret",
          enabled,
          allowSignUp,
        },
      });
    }
    await admin(scratch.admin, "SocialProviderService/CreateSocialProvider", {
      parent: scratch.name,
      socialProvider: {
        id: "corp-sso",
        kind: "SOCIAL_PROVIDER_KIND_OIDC",
        displayName: "Acme SSO",
        clientId: provider.clientId,
        clientSecret: provider.clientSecret,
        enabled: false,
        oidc: { issuer: provider.issuer },
      },
    });
    await openPage(page, scratch.path("/social-providers"));
    const list = section(page, "Providers");
    await expect(list.getByRole("row")).toHaveCount(4);
    await shoot(list, "sign-in/social/providers");

    provider.answer({
      claims: {
        sub: "248289761001",
        email: "ada@example.com",
        email_verified: true,
        name: "Ada Lovelace",
      },
    });
    await list
      .getByRole("row")
      .filter({ hasText: "Acme SSO" })
      .getByRole("button", { name: "Test" })
      .click();
    await expect(page).toHaveURL(/social-providers\?test=/);
    const result = section(page, "Test result: Acme SSO");
    await expect(result).toContainText("Acme SSO answered.");
    const claims = (await result.locator("pre").textContent()) ?? "";
    const time = (claim: string) => claims.match(new RegExp(`"${claim}": (\\d+)`))?.[1] ?? "";
    const issued = time("iat");
    const expires = time("exp");
    expect(issued).not.toBe("");
    expect(expires).not.toBe("");
    const now = String(Math.floor(NOW.getTime() / 1000));
    await shoot(result, "sign-in/social/test-result", {
      replace: [
        [provider.issuer, "https://sso.acme.example"],
        [provider.clientId, "emailauthn"],
        [issued, now],
        [expires, String(Number(now) + Number(expires) - Number(issued))],
      ],
      patterns: [NONCE],
    });
  } finally {
    await provider.close();
  }
});
