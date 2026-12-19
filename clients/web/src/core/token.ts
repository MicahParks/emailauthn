import { decodeBase64 } from "./errors.js";

export interface SessionUser {
  /** `projects/{project}/users/{user}` */
  name: string;
  /** The last segment of `name`. */
  id: string;
  email: string;
  emailVerified: boolean;
  /** The user's custom claims, as the access token carries them. */
  claims: Readonly<Record<string, unknown>>;
}

/** A user no token named, for a session or a completion that knows nobody yet. */
export const noUser: SessionUser = { name: "", id: "", email: "", emailVerified: false, claims: {} };

export interface AccessTokenClaims {
  user: SessionUser;
  /** `projects/{project}/users/{user}/sessions/{session}`, or "" when the token names no session. */
  sessionName: string;
  /** Epoch milliseconds, or null when the token carries no `exp`. */
  expireTime: number | null;
}

/** Reads an access token's claims without verifying it: for display, never for authorization. */
export function readAccessToken(token: string): AccessTokenClaims | null {
  const bytes = decodeBase64(token.split(".")[1] ?? "");
  if (!bytes) return null;
  let payload: Record<string, unknown>;
  try {
    const parsed: unknown = JSON.parse(new TextDecoder().decode(bytes));
    if (typeof parsed !== "object" || parsed === null) return null;
    payload = parsed as Record<string, unknown>;
  } catch {
    return null;
  }
  const id = typeof payload.sub === "string" ? payload.sub : "";
  if (id === "") return null;
  const name = `${projectName(payload.iss)}users/${id}`;
  const claims = payload.claims;
  return {
    user: {
      name,
      id,
      email: typeof payload.email === "string" ? payload.email : "",
      emailVerified: payload.email_verified === true,
      claims: typeof claims === "object" && claims !== null ? (claims as Record<string, unknown>) : {},
    },
    sessionName: typeof payload.sid === "string" ? `${name}/sessions/${payload.sid}` : "",
    expireTime: typeof payload.exp === "number" ? payload.exp * 1000 : null,
  };
}

/** `projects/{project}/` from an issuer, which is the instance's public URL plus `/projects/{project}`. */
function projectName(issuer: unknown): string {
  const project = typeof issuer === "string" ? /\/projects\/([^/]+)\/?$/.exec(issuer)?.[1] : undefined;
  return project ? `projects/${project}/` : "";
}

/** The last segment of a resource name: the user of `projects/{project}/users/{user}`. */
export function resourceId(name: string): string {
  return name.slice(name.lastIndexOf("/") + 1);
}
