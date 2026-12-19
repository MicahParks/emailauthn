export const DOCS_PATH = "/docs";
export const DOCS_QUICKSTART_PATH = "/docs/quickstart";
export const DOCS_WEBHOOK_SIGNATURE_PATH = "/docs/integrate/webhooks#verify-the-signature";
export const DOCS_SELF_HOSTING_PATH = "/docs/self-hosting/quickstart";
export const DOCS_BUILD_WITH_AI_PATH = "/docs/build-with-ai";
export const SUPPORT_URL = "https://emailauthn.com/support";

export const PAGE_DOCS = {
  overview: DOCS_QUICKSTART_PATH,
  users: "/docs/concepts/users",
  security: "/docs/security/security-log",
  emails: "/docs/manage/email-log",
  keys: "/docs/concepts/api-keys",
  webhooks: "/docs/integrate/webhooks",
  oidc: "/docs/integrate/openid-connect",
  signingKeys: "/docs/concepts/access-tokens",
  provider: "/docs/manage/email-providers",
  design: "/docs/manage/email-design",
  abuse: "/docs/security/abuse-protection",
  projects: "/docs/concepts/projects",
  settings: "/docs/concepts/projects",
  signInMethods: "/docs/sign-in/policy",
  social: "/docs/sign-in/social",
  groups: "/docs/concepts/groups",
  team: "/docs/manage/roles",
  licenses: "/docs/self-hosting/licenses",
  systemEmail: "/docs/self-hosting/first-sign-in#sign-in",
  account: "/docs/manage/dashboard#the-account-page",
} as const;

export function skillInstallCommand(origin: string): string {
  return `npx skills add ${origin}`;
}

export function signInCommand(apiUri: string, secretKey: string, email: string): string {
  return [
    `curl -X POST ${apiUri}/emailauthn.v1.FlowService/CreateFlow \\`,
    `  -H "Authorization: Bearer ${secretKey}" \\`,
    '  -H "Content-Type: application/json" \\',
    `  -d '{"intent": "FLOW_INTENT_SIGN_IN", "email": "${email}"}'`,
  ].join("\n");
}
