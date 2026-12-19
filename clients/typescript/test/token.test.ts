import { SignJWT, exportJWK, generateKeyPair } from "jose";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { createTokenVerifier } from "../src/index.js";
import vectors from "./vectors.json" with { type: "json" };

const keySetUrl = `${vectors.issuer}/.well-known/jwks.json`;

function serveKeySets(...sets: unknown[]) {
  const requests: string[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
    requests.push(new Request(input).url);
    const set = sets[Math.min(requests.length, sets.length) - 1];
    if (set === undefined) {
      return new Response("unavailable", { status: 503 });
    }
    return new Response(JSON.stringify(set), { status: 200, headers: { "Content-Type": "application/json" } });
  });
  return requests;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date", "performance"], now: vectors.now * 1000 });
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const issued = vectors.now - 60;
const base = {
  iss: vectors.issuer,
  sub: vectors.user,
  aud: [vectors.project],
  exp: issued + 15 * 60,
  iat: issued,
  jti: "0195c2de-7c4a-7000-8000-00000000d101",
  sid: vectors.session,
  client_id: vectors.project,
  auth_time: issued,
  acr: "aal1",
  amr: ["email"],
  email: "ada@example.com",
  email_verified: true,
  groups: [],
  claims: {},
};

describe("createTokenVerifier", () => {
  test.each([
    ["RS256", vectors.tokens.rs256, base],
    ["ES256", vectors.tokens.es256, base],
    ["EdDSA", vectors.tokens.eddsa, base],
    ["typ application/at+jwt", vectors.tokens.applicationAtJwt, base],
    [
      "custom claims",
      vectors.tokens.customClaims,
      {
        ...base,
        email_verified: false,
        claims: { role: "admin", plan: { seats: 5 } },
        groups: vectors.groups,
        external_id: "customer-42",
        acr: "aal2",
        amr: ["pwd", "otp", "mfa"],
      },
    ],
    [
      "an audience array",
      vectors.tokens.arrayAudience,
      { ...base, aud: [vectors.project, vectors.client], client_id: vectors.client, scope: "openid email" },
    ],
  ])("verifies %s", async (_name, token, want) => {
    const requests = serveKeySets(vectors.jwks);
    const verifier = createTokenVerifier({ issuer: vectors.issuer });
    expect(verifier.project).toBe(vectors.project);
    expect(await verifier.verify(token)).toEqual(want);
    expect(requests).toEqual([keySetUrl]);
  });

  test.each([
    ["an expired token", vectors.tokens.expired],
    ["a token with no expiry", vectors.tokens.noExpiry],
    ["another issuer", vectors.tokens.wrongIssuer],
    ["another audience", vectors.tokens.wrongAudience],
    ["an audience array without the project", vectors.tokens.wrongArrayAudience],
    ["a forged signature", vectors.tokens.forgedSignature],
    ["HS256", vectors.tokens.hs256],
    ["an unknown key", vectors.tokens.unknownKey],
    ["the ID token type", vectors.tokens.wrongType],
    ["no type", vectors.tokens.noType],
    ["no key ID", vectors.tokens.noKeyId],
    ["an ID token", vectors.tokens.idToken],
    ["something that is not a token", "ea_sk_example"],
  ])("rejects %s", async (_name, token) => {
    serveKeySets(vectors.jwks);
    await expect(createTokenVerifier({ issuer: vectors.issuer }).verify(token)).rejects.toThrow();
  });

  test("refuses an algorithm other than RS256, ES256, and EdDSA when the key set holds its key", async () => {
    const { privateKey, publicKey } = await generateKeyPair("ES384");
    serveKeySets({ keys: [{ ...(await exportJWK(publicKey)), kid: "es384", alg: "ES384", use: "sig" }] });
    const token = await new SignJWT({ sid: vectors.session, email: "ada@example.com", email_verified: true })
      .setProtectedHeader({ alg: "ES384", kid: "es384", typ: "at+jwt" })
      .setIssuer(vectors.issuer)
      .setAudience(vectors.project)
      .setSubject(vectors.user)
      .setIssuedAt(vectors.now)
      .setExpirationTime(vectors.now + 600)
      .sign(privateKey);
    await expect(createTokenVerifier({ issuer: vectors.issuer }).verify(token)).rejects.toMatchObject({
      code: "ERR_JOSE_ALG_NOT_ALLOWED",
    });
  });

  test("refuses a token with an empty sid", async () => {
    const { privateKey, publicKey } = await generateKeyPair("ES256");
    serveKeySets({ keys: [{ ...(await exportJWK(publicKey)), kid: "es256", alg: "ES256", use: "sig" }] });
    const token = await new SignJWT({ sid: "" })
      .setProtectedHeader({ alg: "ES256", kid: "es256", typ: "at+jwt" })
      .setIssuer(vectors.issuer)
      .setAudience(vectors.project)
      .setSubject(vectors.user)
      .setExpirationTime(vectors.now + 600)
      .sign(privateKey);
    await expect(createTokenVerifier({ issuer: vectors.issuer }).verify(token)).rejects.toMatchObject({
      code: "ERR_JWT_CLAIM_VALIDATION_FAILED",
    });
  });

  test.each([
    ["no use", { use: undefined }, true],
    ["the use enc", { use: "enc" }, false],
    ["another alg", { alg: "PS256" }, false],
  ])("checks a key with %s", async (_name, change, fits) => {
    serveKeySets({ keys: vectors.jwks.keys.map((key) => (key.kty === "RSA" ? { ...key, ...change } : key)) });
    const verified = createTokenVerifier({ issuer: vectors.issuer }).verify(vectors.tokens.rs256);
    await (fits ? expect(verified).resolves.toBeDefined() : expect(verified).rejects.toThrow());
  });

  test("caches the key set and refetches it for an unknown key after the cooldown", async () => {
    const requests = serveKeySets(vectors.jwks, vectors.rotatedJwks);
    const verifier = createTokenVerifier({ issuer: `${vectors.issuer}/` });
    for (let i = 0; i < 3; i++) {
      await verifier.verify(vectors.tokens.rs256);
    }
    expect(requests).toHaveLength(1);
    vi.advanceTimersByTime(29_999);
    await expect(verifier.verify(vectors.tokens.rotatedKey)).rejects.toThrow();
    expect(requests).toHaveLength(1);
    vi.advanceTimersByTime(1);
    await Promise.all([verifier.verify(vectors.tokens.rotatedKey), verifier.verify(vectors.tokens.rotatedKey)]);
    await verifier.verify(vectors.tokens.rotatedKey);
    expect(requests).toHaveLength(2);
  });

  test("keeps the cached key set when a refresh fails", async () => {
    const requests = serveKeySets(vectors.jwks, undefined, undefined, vectors.jwks);
    const verifier = createTokenVerifier({ issuer: vectors.issuer });
    await verifier.verify(vectors.tokens.rs256);
    vi.advanceTimersByTime(599_999);
    await verifier.verify(vectors.tokens.rs256);
    expect(requests).toHaveLength(1);
    vi.advanceTimersByTime(1);
    await verifier.verify(vectors.tokens.rs256);
    await verifier.verify(vectors.tokens.es256);
    expect(requests).toHaveLength(2);
    vi.advanceTimersByTime(30_000);
    await verifier.verify(vectors.tokens.rs256);
    expect(requests).toHaveLength(3);
    vi.advanceTimersByTime(30_000);
    await verifier.verify(vectors.tokens.rs256);
    vi.advanceTimersByTime(30_000);
    await verifier.verify(vectors.tokens.rs256);
    expect(requests).toHaveLength(4);
  });

  test("ages the key set by elapsed time, not by the wall clock", async () => {
    const requests = serveKeySets(vectors.jwks);
    const verifier = createTokenVerifier({ issuer: vectors.local.issuer });
    await verifier.verify(vectors.local.tokens.rs256);
    vi.setSystemTime((vectors.now + 86_400) * 1000);
    await verifier.verify(vectors.local.tokens.rs256);
    expect(requests).toHaveLength(1);
    vi.setSystemTime((vectors.now - 86_400) * 1000);
    vi.advanceTimersByTime(600_000);
    await verifier.verify(vectors.local.tokens.rs256);
    expect(requests).toHaveLength(2);
  });

  test("fails when the key set cannot be fetched, and fetches it for the next token", async () => {
    const requests = serveKeySets(undefined, vectors.jwks);
    const verifier = createTokenVerifier({ issuer: vectors.issuer });
    await expect(verifier.verify(vectors.tokens.rs256)).rejects.toThrow();
    await verifier.verify(vectors.tokens.rs256);
    expect(requests).toHaveLength(2);
  });

  test.each([
    "auth.example.com",
    "ftp://auth.example.com/api/projects/p",
    "https://auth.example.com/api",
    "https://auth.example.com/api/projects/",
  ])("refuses the issuer %s", (issuer) => {
    expect(() => createTokenVerifier({ issuer })).toThrow(TypeError);
  });
});
