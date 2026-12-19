import { type ProjectConfig as WireProjectConfig, enumText } from "./wire.js";

/** One way to prove identity, as `AuthFactor` names it: `email-code`, `email-link`, `password`, `passkey`, `social`, `totp`, `recovery-code`. */
export type Factor =
  "email-code" | "email-link" | "password" | "passkey" | "social" | "totp" | "recovery-code" | (string & {});

export type CaptchaProvider = "turnstile" | "hcaptcha" | "recaptcha";

export interface CaptchaConfig {
  provider: CaptchaProvider;
  siteKey: string;
}

export interface Branding {
  productName: string;
  logoUrl: string;
  logoDarkUrl: string;
  /** A square mark: the sign-in form shows it in place of the logo where it is narrow, and alone with no logo. */
  iconUrl: string;
  /** `#rrggbb`, or "" for the theme's own. */
  brandColor: string;
  brandTextColor: string;
}

export interface ProjectLinks {
  termsUrl: string;
  privacyUrl: string;
  supportUrl: string;
}

export interface SocialProvider {
  /** Such as `google`. */
  id: string;
  kind: string;
  displayName: string;
}

/** What a project lets its sign-in UI do and how it looks: `GetProjectConfig`, in the shape the UI reads. */
export interface ProjectConfig {
  firstFactors: readonly Factor[];
  secondFactors: readonly Factor[];
  /** What a sign-in email carries unless the element asks otherwise. */
  emailPreset: "code" | "link" | "code-and-link";
  /** `off`, `optional`, or `required`. */
  mfa: string;
  signUpsEnabled: boolean;
  /** A user has one address, which a change replaces, rather than several. */
  oneEmailPerUser: boolean;
  /** Null when the project has no password factor. */
  password: { minLength: number; maxLength: number } | null;
  passkeys: { enabled: boolean; rpId: string };
  socialProviders: readonly SocialProvider[];
  /** Set when the project requires a CAPTCHA of publishable keys. */
  captcha: CaptchaConfig | null;
  branding: Branding;
  links: ProjectLinks;
  /** BCP 47 tags the project's emails are written in. */
  locales: readonly string[];
}

export type ProjectConfigOverrides = Partial<Omit<ProjectConfig, "branding" | "links">> & {
  branding?: Partial<Branding>;
  links?: Partial<ProjectLinks>;
};

/** What the UI assumes until the instance answers, and when it cannot: email codes, no CAPTCHA, no branding. */
export const defaultProjectConfig: ProjectConfig = {
  firstFactors: ["email-code"],
  secondFactors: [],
  emailPreset: "code",
  mfa: "off",
  signUpsEnabled: true,
  oneEmailPerUser: true,
  password: null,
  passkeys: { enabled: false, rpId: "" },
  socialProviders: [],
  captcha: null,
  branding: { productName: "", logoUrl: "", logoDarkUrl: "", iconUrl: "", brandColor: "", brandTextColor: "" },
  links: { termsUrl: "", privacyUrl: "", supportUrl: "" },
  locales: [],
};

const captchaProviders: readonly string[] = ["turnstile", "hcaptcha", "recaptcha"] satisfies CaptchaProvider[];
const presets = { "code-only": "code", "link-only": "link", "code-and-link": "code-and-link" } as const;

export function projectConfigFromWire(wire: WireProjectConfig): ProjectConfig {
  const provider = enumText(wire.captcha?.provider, "CAPTCHA_PROVIDER");
  const preset = enumText(wire.emailPreset, "EMAIL_PRESET") as keyof typeof presets;
  const firstFactors = (wire.firstFactors ?? []).map((factor) => enumText(factor, "AUTH_FACTOR"));
  return {
    firstFactors,
    secondFactors: (wire.secondFactors ?? []).map((factor) => enumText(factor, "AUTH_FACTOR")),
    emailPreset: presets[preset] ?? "code",
    mfa: enumText(wire.mfa, "MFA_MODE") || "off",
    signUpsEnabled: wire.signUpsEnabled === true,
    oneEmailPerUser: wire.oneEmailPerUser === true,
    password: firstFactors.includes("password")
      ? { minLength: wire.password?.minLength ?? 0, maxLength: wire.password?.maxLength ?? 0 }
      : null,
    passkeys: { enabled: wire.passkeys?.enabled === true, rpId: wire.passkeys?.rpId ?? "" },
    socialProviders: (wire.socialProviders ?? []).map((social) => ({
      id: social.id ?? "",
      kind: enumText(social.kind, "SOCIAL_PROVIDER_KIND"),
      displayName: social.displayName ?? "",
    })),
    captcha:
      wire.captcha?.siteKey && captchaProviders.includes(provider)
        ? { provider: provider as CaptchaProvider, siteKey: wire.captcha.siteKey }
        : null,
    branding: {
      productName: wire.productName ?? "",
      logoUrl: wire.logoUri ?? "",
      logoDarkUrl: wire.logoDarkUri ?? "",
      iconUrl: wire.iconUri ?? "",
      brandColor: wire.brandColor ?? "",
      brandTextColor: wire.brandTextColor ?? "",
    },
    links: {
      termsUrl: wire.links?.termsUri ?? "",
      privacyUrl: wire.links?.privacyUri ?? "",
      supportUrl: wire.links?.supportUri ?? "",
    },
    locales: wire.locales ?? [],
  };
}

export function mergeProjectConfig(
  config: ProjectConfig,
  ...overrides: (ProjectConfigOverrides | undefined)[]
): ProjectConfig {
  let merged = config;
  for (const override of overrides) {
    if (!override) continue;
    merged = {
      ...merged,
      ...defined(override),
      branding: { ...merged.branding, ...defined(override.branding ?? {}) },
      links: { ...merged.links, ...defined(override.links ?? {}) },
    };
  }
  return merged;
}

function defined<T extends object>(value: T): Partial<T> {
  return Object.fromEntries(Object.entries(value).filter(([, entry]) => entry !== undefined)) as Partial<T>;
}
