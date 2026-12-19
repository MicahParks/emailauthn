import type { SocialProvider } from "~/gen/emailauthn/admin/v1/social_provider_pb";
import { SocialProviderKind } from "~/gen/emailauthn/v1/social_identity_pb";

type KindSpec = {
  kind: SocialProviderKind;
  label: string;
  slug: string;
  clientIdLabel: string;
  secretLabel: string;
  where: string;
};

const CLIENT_ID = "Client ID";
const CLIENT_SECRET = "Client secret";

export const PROVIDER_KINDS: KindSpec[] = [
  {
    kind: SocialProviderKind.GOOGLE,
    label: "Google",
    slug: "google",
    clientIdLabel: CLIENT_ID,
    secretLabel: CLIENT_SECRET,
    where:
      "Google Cloud console, APIs & Services, Credentials: an OAuth client ID of type Web application.",
  },
  {
    kind: SocialProviderKind.APPLE,
    label: "Apple",
    slug: "apple",
    clientIdLabel: "Services ID",
    secretLabel: "Private key (.p8)",
    where:
      "Apple Developer, Certificates, Identifiers & Profiles: a Services ID with Sign in with Apple, and a key for it.",
  },
  {
    kind: SocialProviderKind.GITHUB,
    label: "GitHub",
    slug: "github",
    clientIdLabel: CLIENT_ID,
    secretLabel: CLIENT_SECRET,
    where: "GitHub, Settings, Developer settings, OAuth Apps.",
  },
  {
    kind: SocialProviderKind.MICROSOFT,
    label: "Microsoft",
    slug: "microsoft",
    clientIdLabel: "Application (client) ID",
    secretLabel: CLIENT_SECRET,
    where:
      "Microsoft Entra admin center, App registrations: a Web redirect URI and a client secret.",
  },
  {
    kind: SocialProviderKind.GITLAB,
    label: "GitLab",
    slug: "gitlab",
    clientIdLabel: "Application ID",
    secretLabel: "Secret",
    where: "GitLab, Applications: a confidential application with the scopes openid and email.",
  },
  {
    kind: SocialProviderKind.DISCORD,
    label: "Discord",
    slug: "discord",
    clientIdLabel: CLIENT_ID,
    secretLabel: CLIENT_SECRET,
    where: "Discord Developer Portal, your application, OAuth2.",
  },
  {
    kind: SocialProviderKind.OIDC,
    label: "OpenID Connect",
    slug: "",
    clientIdLabel: CLIENT_ID,
    secretLabel: CLIENT_SECRET,
    where:
      "Any identity provider that publishes OpenID Connect discovery, such as Okta, Auth0, Keycloak, or Entra with a custom policy.",
  },
];

export function providerKind(kind: SocialProviderKind): KindSpec {
  return PROVIDER_KINDS.find((spec) => spec.kind === kind) ?? PROVIDER_KINDS[0];
}

const SLUG = /^[a-z]([a-z0-9-]{0,30}[a-z0-9])?$/;
const APPLE_ID = /^[A-Z0-9]{10}$/;

function slugError(slug: string): string | undefined {
  if (slug === "" || SLUG.test(slug)) return undefined;
  return "Use 1 to 32 lowercase letters, digits, and hyphens, starting with a letter and not ending with a hyphen.";
}

function appleIdError(value: string): string | undefined {
  if (value === "" || APPLE_ID.test(value)) return undefined;
  return "Apple's IDs are 10 capital letters and digits.";
}

function urlError(uri: string): string | undefined {
  if (uri === "") return undefined;
  if (URL.canParse(uri) && /^https?:$/.test(new URL(uri).protocol)) return undefined;
  return "Enter a full URL, such as https://id.example.com.";
}

export function callbackUri(issuer: string, slug: string): string {
  return `${issuer}/social/${slug}/callback`;
}

function scopeList(text: string): string[] {
  return text.split(/[\s,]+/).filter(Boolean);
}

export type ProviderFields = {
  kind: SocialProviderKind;
  id: string;
  displayName: string;
  enabled: boolean;
  allowSignUp: boolean;
  clientId: string;
  clientSecret: string;
  teamId: string;
  keyId: string;
  tenant: string;
  baseUri: string;
  issuer: string;
  scopes: string;
  trustUnverifiedEmail: boolean;
};

export function providerFields(provider: SocialProvider | null): ProviderFields {
  const settings = provider?.settings;
  return {
    kind: provider?.kind ?? SocialProviderKind.GOOGLE,
    id: provider?.id ?? "google",
    displayName: provider?.displayName ?? "",
    enabled: provider?.enabled ?? false,
    allowSignUp: provider?.allowSignUp ?? true,
    clientId: provider?.clientId ?? "",
    clientSecret: "",
    teamId: settings?.case === "apple" ? settings.value.teamId : "",
    keyId: settings?.case === "apple" ? settings.value.keyId : "",
    tenant: settings?.case === "microsoft" ? settings.value.tenant : "",
    baseUri: settings?.case === "gitlab" ? settings.value.baseUri : "",
    issuer: settings?.case === "oidc" ? settings.value.issuer : "",
    scopes: settings?.case === "oidc" ? settings.value.scopes.join(" ") : "",
    trustUnverifiedEmail: settings?.case === "oidc" ? settings.value.trustUnverifiedEmail : false,
  };
}

export function providerSettings(fields: ProviderFields) {
  switch (fields.kind) {
    case SocialProviderKind.APPLE:
      return { case: "apple" as const, value: { teamId: fields.teamId, keyId: fields.keyId } };
    case SocialProviderKind.MICROSOFT:
      return { case: "microsoft" as const, value: { tenant: fields.tenant.trim() } };
    case SocialProviderKind.GITLAB:
      return { case: "gitlab" as const, value: { baseUri: fields.baseUri.trim() } };
    case SocialProviderKind.OIDC:
      return {
        case: "oidc" as const,
        value: {
          issuer: fields.issuer.trim(),
          scopes: scopeList(fields.scopes),
          trustUnverifiedEmail: fields.trustUnverifiedEmail,
        },
      };
    default:
      return { case: undefined };
  }
}

const GITLAB = "https://gitlab.com";

export function secretDestination(fields: ProviderFields): string {
  switch (fields.kind) {
    case SocialProviderKind.OIDC:
      return fields.issuer.trim();
    case SocialProviderKind.GITLAB:
      return (fields.baseUri.trim() || GITLAB).replace(/\/$/, "");
    default:
      return "";
  }
}

const settingsKeys = [
  "teamId",
  "keyId",
  "tenant",
  "baseUri",
  "issuer",
  "scopes",
  "trustUnverifiedEmail",
] as const;

export function changedPaths(fields: ProviderFields, saved: ProviderFields): string[] {
  const paths: string[] = [];
  if (fields.displayName !== saved.displayName) paths.push("display_name");
  if (fields.allowSignUp !== saved.allowSignUp) paths.push("allow_sign_up");
  if (fields.clientId !== saved.clientId) paths.push("client_id");
  if (fields.clientSecret !== "") paths.push("client_secret");
  const settings = providerSettings(fields).case;
  if (settings && settingsKeys.some((key) => fields[key] !== saved[key])) paths.push(settings);
  return paths;
}

export function fieldErrors(fields: ProviderFields) {
  const errors = {
    id: slugError(fields.id),
    teamId: appleIdError(fields.teamId),
    keyId: appleIdError(fields.keyId),
    baseUri: urlError(fields.baseUri.trim()),
    issuer: urlError(fields.issuer.trim()),
  };
  const kindErrors: Partial<Record<SocialProviderKind, (string | undefined)[]>> = {
    [SocialProviderKind.APPLE]: [errors.teamId, errors.keyId],
    [SocialProviderKind.GITLAB]: [errors.baseUri],
    [SocialProviderKind.OIDC]: [errors.issuer],
  };
  const blocking = [errors.id, ...(kindErrors[fields.kind] ?? [])];
  return { errors, invalid: blocking.some((error) => error !== undefined) };
}
