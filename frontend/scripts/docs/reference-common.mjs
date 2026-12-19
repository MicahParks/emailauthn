import * as path from "node:path";

export const PKG = "emailauthn.v1";

export const DESCRIPTION_LIMIT = 160;

export const pages = {
  flow: { slug: "reference/flow-service" },
  email: { slug: "reference/flow-service" },
  user: { slug: "reference/user-service" },
  user_email: { slug: "reference/user-email-service" },
  session: { slug: "reference/session-service" },
  password: { slug: "reference/password-service" },
  totp: { slug: "reference/totp-service" },
  passkey: { slug: "reference/passkey-service" },
  social_identity: { slug: "reference/social-identity-service" },
  group: { slug: "reference/group-service" },
  project_config: {
    slug: "reference/project-config-service",
    lead: "Reads what a sign-in page needs to render: the enabled methods, the branding, and the CAPTCHA.",
  },
  error_reason: { slug: "reference/errors" },
  event: { slug: "reference/events" },
};

export function fail(message) {
  console.error(`docs reference: ${message}`);
  process.exit(1);
}

export function pageOf(file) {
  const page = pages[path.basename(file, ".proto").replace(/_service$/, "")];
  if (!page) {
    fail(`${file} has no reference page; add it to pages`);
  }
  return page;
}
