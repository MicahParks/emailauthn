import { describe, expect, test } from "vitest";
import { defaultProjectConfig, mergeProjectConfig, projectConfigFromWire } from "../src/core/config.js";
import { enumText } from "../src/core/wire.js";

describe("projectConfigFromWire", () => {
  test("reads GetProjectConfig into what the UI uses", () => {
    const config = projectConfigFromWire({
      name: "projects/acme/projectConfig",
      productName: "Acme",
      brandColor: "#4f46e5",
      brandTextColor: "#ffffff",
      logoUri: "https://auth.example.com/logos/acme.png",
      logoDarkUri: "https://auth.example.com/logos/acme-dark.png",
      iconUri: "https://auth.example.com/logos/acme-icon.png",
      firstFactors: ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR_EMAIL_LINK", "AUTH_FACTOR_PASSWORD", "AUTH_FACTOR_SOCIAL"],
      emailPreset: "EMAIL_PRESET_CODE_AND_LINK",
      password: { minLength: 10, maxLength: 128 },
      passkeys: { enabled: true, rpId: "example.com" },
      socialProviders: [{ id: "google", kind: "SOCIAL_PROVIDER_KIND_GOOGLE", displayName: "Google" }],
      mfa: "MFA_MODE_OPTIONAL",
      secondFactors: ["AUTH_FACTOR_TOTP", "AUTH_FACTOR_RECOVERY_CODE"],
      signUpsEnabled: true,
      captcha: { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "0x4AAA" },
      links: { termsUri: "https://example.com/terms", privacyUri: "https://example.com/privacy" },
      locales: ["en", "de"],
      reauthenticationWindow: "600s",
      oneEmailPerUser: true,
    });

    expect(config).toEqual({
      firstFactors: ["email-code", "email-link", "password", "social"],
      secondFactors: ["totp", "recovery-code"],
      emailPreset: "code-and-link",
      mfa: "optional",
      signUpsEnabled: true,
      oneEmailPerUser: true,
      password: { minLength: 10, maxLength: 128 },
      passkeys: { enabled: true, rpId: "example.com" },
      socialProviders: [{ id: "google", kind: "google", displayName: "Google" }],
      captcha: { provider: "turnstile", siteKey: "0x4AAA" },
      branding: {
        productName: "Acme",
        logoUrl: "https://auth.example.com/logos/acme.png",
        logoDarkUrl: "https://auth.example.com/logos/acme-dark.png",
        iconUrl: "https://auth.example.com/logos/acme-icon.png",
        brandColor: "#4f46e5",
        brandTextColor: "#ffffff",
      },
      links: { termsUrl: "https://example.com/terms", privacyUrl: "https://example.com/privacy", supportUrl: "" },
      locales: ["en", "de"],
    });
  });

  const captchas: Record<string, { captcha: { provider?: string; siteKey?: string } | undefined; want: unknown }> = {
    "no CAPTCHA message": { captcha: undefined, want: null },
    "the provider NONE": { captcha: { provider: "CAPTCHA_PROVIDER_NONE", siteKey: "k" }, want: null },
    "a provider with no site key": { captcha: { provider: "CAPTCHA_PROVIDER_TURNSTILE" }, want: null },
    "a provider this version does not know": {
      captcha: { provider: "CAPTCHA_PROVIDER_FRIENDLY", siteKey: "k" },
      want: null,
    },
    reCAPTCHA: {
      captcha: { provider: "CAPTCHA_PROVIDER_RECAPTCHA", siteKey: "k" },
      want: { provider: "recaptcha", siteKey: "k" },
    },
  };
  for (const [name, { captcha, want }] of Object.entries(captchas)) {
    test(`${name} is ${JSON.stringify(want)}`, () => {
      expect(projectConfigFromWire({ ...(captcha && { captcha }) }).captcha).toEqual(want);
    });
  }

  test("an empty answer enables nothing and brands nothing", () => {
    expect(projectConfigFromWire({})).toEqual({
      ...defaultProjectConfig,
      firstFactors: [],
      signUpsEnabled: false,
      oneEmailPerUser: false,
    });
  });
});

describe("mergeProjectConfig", () => {
  test("replaces field by field and leaves what an override does not name", () => {
    const merged = mergeProjectConfig(
      defaultProjectConfig,
      { branding: { productName: "Acme", logoUrl: undefined, iconUrl: "/icon.png" }, links: { termsUrl: "/terms" } },
      undefined,
      { emailPreset: "link", captcha: undefined, branding: { iconUrl: undefined } },
    );
    expect(merged).toEqual({
      ...defaultProjectConfig,
      emailPreset: "link",
      branding: { ...defaultProjectConfig.branding, productName: "Acme", iconUrl: "/icon.png" },
      links: { ...defaultProjectConfig.links, termsUrl: "/terms" },
    });
  });
});

describe("enumText", () => {
  const cases: Record<string, [string | undefined, string, string]> = {
    "a step": ["FLOW_STEP_FIRST_FACTOR", "FLOW_STEP", "first-factor"],
    "a factor": ["AUTH_FACTOR_EMAIL_CODE", "AUTH_FACTOR", "email-code"],
    "a value of another enum keeps its prefix": ["FLOW_STATE_ACTIVE", "FLOW_STEP", "flow-state-active"],
    nothing: [undefined, "FLOW_STEP", ""],
  };
  for (const [name, [value, prefix, want]] of Object.entries(cases)) {
    test(name, () => {
      expect(enumText(value, prefix)).toBe(want);
    });
  }
});
