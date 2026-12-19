import { describe, expect, test } from "vitest";
import { readAccessToken } from "../src/core/token.js";
import { accessToken } from "./helpers.js";

describe("readAccessToken", () => {
  test("reads the user, the session, and the expiry", () => {
    const token = accessToken({
      iss: "https://auth.example.com/projects/acme",
      sub: "0190a1be-0000-7000-8000-000000000001",
      sid: "0190a1be-0000-7000-8000-000000000002",
      email: "zoë@example.com",
      email_verified: true,
      exp: 1_800_000_000,
      claims: { plan: "pro" },
    });

    expect(readAccessToken(token)).toEqual({
      user: {
        name: "projects/acme/users/0190a1be-0000-7000-8000-000000000001",
        id: "0190a1be-0000-7000-8000-000000000001",
        email: "zoë@example.com",
        emailVerified: true,
        claims: { plan: "pro" },
      },
      sessionName:
        "projects/acme/users/0190a1be-0000-7000-8000-000000000001/sessions/0190a1be-0000-7000-8000-000000000002",
      expireTime: 1_800_000_000_000,
    });
  });

  const issuers: Record<string, { iss: unknown; name: string }> = {
    "an instance at a path": { iss: "https://example.com/auth/projects/acme", name: "projects/acme/users/u" },
    "a trailing slash": { iss: "https://auth.example.com/projects/acme/", name: "projects/acme/users/u" },
    "an issuer that names no project": { iss: "https://auth.example.com", name: "users/u" },
    "an issuer that is not a string": { iss: 7, name: "users/u" },
  };
  for (const [name, { iss, name: user }] of Object.entries(issuers)) {
    test(`names the user under the issuer's project: ${name}`, () => {
      expect(readAccessToken(accessToken({ iss, sub: "u", sid: "s" }))).toMatchObject({
        user: { name: user, id: "u" },
        sessionName: `${user}/sessions/s`,
      });
    });
  }

  test("fills what a token leaves out", () => {
    expect(readAccessToken(accessToken({ sub: "u" }))).toEqual({
      user: { name: "users/u", id: "u", email: "", emailVerified: false, claims: {} },
      sessionName: "",
      expireTime: null,
    });
  });

  const refused: Record<string, string> = {
    "an opaque token": "ea_rt_abc",
    "an empty string": "",
    "a payload that is not JSON": "a.bm90IGpzb24.c",
    "a payload that is not an object": "a.MTI.c",
    "a token with no subject": accessToken({ email: "ada@example.com" }),
  };
  for (const [name, token] of Object.entries(refused)) {
    test(`null for ${name}`, () => {
      expect(readAccessToken(token)).toBeNull();
    });
  }
});
