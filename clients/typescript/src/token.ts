import { type JWTPayload, type JWTVerifyGetKey, createRemoteJWKSet, errors, jwtVerify } from "jose";

const keySetMaxAgeMs = 600_000;
const keySetCooldownMs = 30_000;

export interface AccessTokenClaims {
  iss: string;
  sub: string;
  aud: string[];
  exp: number;
  iat?: number;
  jti: string;
  sid: string;
  client_id: string;
  auth_time?: number;
  acr: string;
  amr: string[];
  scope?: string;
  email: string;
  email_verified: boolean;
  groups: string[];
  external_id?: string;
  claims: Record<string, unknown>;
}

export interface TokenVerifierOptions {
  issuer: string;
}

export interface TokenVerifier {
  readonly project: string;
  verify(accessToken: string): Promise<AccessTokenClaims>;
}

export function createTokenVerifier(options: TokenVerifierOptions): TokenVerifier {
  const issuer = options.issuer.replace(/\/+$/, "");
  let url: URL;
  try {
    url = new URL(issuer);
  } catch {
    throw new TypeError(`issuer ${JSON.stringify(options.issuer)} is not a URL`);
  }
  if (url.protocol !== "https:" && url.protocol !== "http:") {
    throw new TypeError(`issuer ${JSON.stringify(options.issuer)} is not an http or https URL`);
  }
  const project = /\/projects\/([^/]+)$/.exec(url.pathname)?.[1];
  if (!project) {
    throw new TypeError(`issuer ${JSON.stringify(options.issuer)} does not end in /projects/{project}`);
  }
  const keys = cachedKeySet(new URL(`${issuer}/.well-known/jwks.json`));
  return {
    project,
    async verify(accessToken) {
      const { payload } = await jwtVerify(accessToken, keys, {
        issuer,
        audience: project,
        typ: "at+jwt",
        algorithms: ["RS256", "ES256", "EdDSA"],
        requiredClaims: ["exp", "sub", "sid"],
      });
      return claimsOf(payload);
    },
  };
}

function cachedKeySet(url: URL): JWTVerifyGetKey {
  const remote = createRemoteJWKSet(url, { cacheMaxAge: Infinity, cooldownDuration: Infinity });
  let keyIds: Set<unknown> | undefined;
  let fetchedAt = 0;
  let attemptedAt = 0;
  let fetching: Promise<void> | undefined;

  async function load(): Promise<void> {
    attemptedAt = performance.now();
    await remote.reload();
    keyIds = new Set(remote.jwks()?.keys.map((key) => key.kid));
    fetchedAt = performance.now();
  }

  function refresh(): Promise<void> {
    fetching ??= load().finally(() => {
      fetching = undefined;
    });
    return fetching;
  }

  return async (header, token) => {
    if (typeof header.kid !== "string" || header.kid === "") {
      throw new errors.JWSInvalid("the header has no kid");
    }
    if (!keyIds) {
      await refresh();
    } else {
      const now = performance.now();
      const due = !keyIds.has(header.kid) || now - fetchedAt >= keySetMaxAgeMs;
      if (due && (fetching || now - attemptedAt >= keySetCooldownMs)) {
        await refresh().catch(() => undefined);
      }
    }
    return remote(header, token);
  };
}

function claimsOf(payload: JWTPayload): AccessTokenClaims {
  const sid = text(payload.sid);
  if (!payload.sub || !sid) {
    throw new errors.JWTClaimValidationFailed("the access token has no sub or sid", payload, "sub", "missing");
  }
  const claims: AccessTokenClaims = {
    iss: payload.iss ?? "",
    sub: payload.sub,
    aud: typeof payload.aud === "string" ? [payload.aud] : (payload.aud ?? []),
    exp: payload.exp ?? 0,
    jti: payload.jti ?? "",
    sid,
    client_id: text(payload.client_id),
    acr: text(payload.acr),
    amr: texts(payload.amr),
    email: text(payload.email),
    email_verified: payload.email_verified === true,
    groups: texts(payload.groups),
    claims: isObject(payload.claims) ? payload.claims : {},
  };
  if (typeof payload.iat === "number") {
    claims.iat = payload.iat;
  }
  if (typeof payload.auth_time === "number") {
    claims.auth_time = payload.auth_time;
  }
  if (typeof payload.scope === "string") {
    claims.scope = payload.scope;
  }
  if (typeof payload.external_id === "string") {
    claims.external_id = payload.external_id;
  }
  return claims;
}

function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function texts(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === "string") : [];
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
