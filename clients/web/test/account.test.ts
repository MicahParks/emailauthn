import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { type Account, createAccount, pendingLink, stepUpFor } from "../src/core/account.js";
import { type Emailauthn, createEmailauthn } from "../src/core/client.js";
import { EmailauthnError } from "../src/core/errors.js";
import { knownPasskey, passkeyStub } from "./harness.js";
import { FakeInstance, errorInfoDetail, reasonError, rightTotp, sessionName, userName } from "./helpers.js";

const publishableKey = "ea_pk_test";
const password = "a sturdy secret";
const newPassword = "brand new secret 9";
const otherSession = `${userName}/sessions/0190a1be-0000-7000-8000-000000000003`;
const passkey = `${userName}/passkeys/p1`;
const identity = `${userName}/socialIdentities/google`;
const secondEmail = `${userName}/emails/e2`;

let instance: FakeInstance;
let clients = 0;

/** A client of the fake instance over HTTP, as a page builds one: every call goes through `fetch` and back. */
function client(): Emailauthn {
  const fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const method = String(input).split("/").at(-1) as Parameters<FakeInstance["handle"]>[0];
    const asUser = new Headers(init?.headers).get("Authorization") !== `Bearer ${publishableKey}`;
    try {
      return Response.json(instance.handle(method, JSON.parse(String(init?.body)), asUser));
    } catch (error) {
      const { code, message, reason, metadata, status } = EmailauthnError.from(error);
      const details = reason ? [errorInfoDetail(reason, "emailauthn.com", metadata)] : [];
      return Response.json({ code, message, details }, { status: status || 500 });
    }
  };
  return createEmailauthn({
    baseUrl: "https://auth.example.com/api",
    publishableKey,
    storage: "memory",
    storageKey: `account-test-${++clients}`,
    fetch,
  });
}

async function signedIn(): Promise<{ client: Emailauthn; account: Account }> {
  const signed = client();
  const tokens = instance.tokens();
  await signed.session.adopt({ ...tokens, accessTokenExpireTime: Date.parse(tokens.accessTokenExpireTime) });
  return { client: signed, account: createAccount(signed) };
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  instance = new FakeInstance();
  instance.user.password = password;
  instance.user.emails = [
    { name: `${userName}/emails/e1`, address: "ada@example.com", verifyTime: "2026-12-01T09:00:00Z", primary: true },
    { name: secondEmail, address: "grace@example.com", verifyTime: "2026-12-02T09:00:00Z", primary: false },
  ];
  instance.user.identities = [{ name: identity, provider: "google", email: "ada@example.com" }];
  knownPasskey(instance);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const calls: Record<string, { run: (account: Account) => Promise<unknown>; method: string; request: object }> = {
  user: { run: (account) => account.user(), method: "GetUser", request: { name: userName } },
  removeEmail: {
    run: (account) => account.removeEmail(secondEmail),
    method: "DeleteUserEmail",
    request: { name: secondEmail },
  },
  makeEmailPrimary: {
    run: (account) => account.makeEmailPrimary(secondEmail),
    method: "SetPrimaryUserEmail",
    request: { name: secondEmail },
  },
  "setPassword with the current one": {
    run: (account) => account.setPassword(newPassword, password),
    method: "ChangePassword",
    request: { user: userName, newPassword, currentPassword: password, revokeOtherSessions: true },
  },
  "setPassword without it": {
    run: (account) => account.setPassword(newPassword),
    method: "ChangePassword",
    request: { user: userName, newPassword, revokeOtherSessions: true },
  },
  removePassword: {
    run: (account) => account.removePassword(),
    method: "DeleteUserPassword",
    request: { user: userName },
  },
  beginTotp: { run: (account) => account.beginTotp(), method: "BeginTotpEnrollment", request: { parent: userName } },
  confirmTotp: {
    run: (account) => account.confirmTotp(rightTotp),
    method: "ConfirmTotpEnrollment",
    request: { parent: userName, code: rightTotp },
  },
  removeTotp: {
    run: (account) => account.removeTotp(),
    method: "DeleteTotpFactor",
    request: { name: `${userName}/totpFactor` },
  },
  newRecoveryCodes: {
    run: (account) => account.newRecoveryCodes(),
    method: "RegenerateRecoveryCodes",
    request: { parent: userName },
  },
  passkeys: { run: (account) => account.passkeys(), method: "ListPasskeys", request: { parent: userName } },
  renamePasskey: {
    run: (account) => account.renamePasskey(passkey, "Work laptop"),
    method: "UpdatePasskey",
    request: { passkey: { name: passkey, displayName: "Work laptop" }, updateMask: "displayName" },
  },
  removePasskey: {
    run: (account) => account.removePasskey(passkey),
    method: "DeletePasskey",
    request: { name: passkey },
  },
  socialIdentities: {
    run: (account) => account.socialIdentities(),
    method: "ListSocialIdentities",
    request: { parent: userName },
  },
  removeSocialIdentity: {
    run: (account) => account.removeSocialIdentity(identity),
    method: "DeleteSocialIdentity",
    request: { name: identity },
  },
  sessions: {
    run: (account) => account.sessions(),
    method: "ListSessions",
    request: { parent: userName, pageSize: 50 },
  },
  revokeSession: {
    run: (account) => account.revokeSession(otherSession),
    method: "RevokeSession",
    request: { name: otherSession },
  },
  revokeOtherSessions: {
    run: (account) => account.revokeOtherSessions(),
    method: "RevokeUserSessions",
    request: { user: userName, keepCurrent: true },
  },
};

describe("createAccount", () => {
  for (const [name, { run, method, request }] of Object.entries(calls)) {
    test(`${name} calls ${method} with the user's access token`, async () => {
      const { account } = await signedIn();
      await run(account);
      expect(instance.calls).toEqual([{ method, request }]);
    });
  }

  test("with no one signed in, every method fails unauthenticated before any call", async () => {
    const account = createAccount(client());
    for (const { run } of Object.values(calls)) {
      await expect((async () => run(account))()).rejects.toMatchObject({ code: "unauthenticated" });
    }
    expect(instance.calls).toEqual([]);
  });

  test("with no one signed in, every method answers a rejected promise rather than throwing", () => {
    const account = createAccount(client());
    const throwing = Object.entries(calls).filter(([, { run }]) => {
      try {
        void run(account).catch(() => undefined);
        return false;
      } catch {
        return true;
      }
    });
    expect(throwing.map(([name]) => name)).toEqual([]);
  });

  test("user answers the user with its addresses and what it signs in with", async () => {
    const { account } = await signedIn();
    expect(await account.user()).toMatchObject({
      name: userName,
      email: "ada@example.com",
      emails: [{ primary: true }, { address: "grace@example.com", primary: false }],
      credentials: { passwordSet: true, totpEnrolled: false, passkeyCount: 1, socialProviders: ["google"] },
    });
  });

  test("the address made primary becomes the user's address", async () => {
    const { account } = await signedIn();
    await account.makeEmailPrimary(secondEmail);
    expect(instance.email).toBe("grace@example.com");
    expect(instance.user.emails.find((email) => email.primary)?.name).toBe(secondEmail);
  });

  test("a new password signs the other sessions out; a wrong current one is refused", async () => {
    const { account } = await signedIn();
    await expect(account.setPassword(newPassword, "not it at all")).rejects.toMatchObject({
      reason: "PASSWORD_INCORRECT",
    });
    expect(instance.user.password).toBe(password);

    await account.setPassword(newPassword, password);
    expect(instance.user.password).toBe(newPassword);
    expect(instance.user.sessions.map((session) => session.name)).toEqual([sessionName]);
  });

  test("a too-weak password is refused with the rule it broke", async () => {
    const { account } = await signedIn();
    await expect(account.setPassword("short1", password)).rejects.toMatchObject({
      reason: "PASSWORD_TOO_WEAK",
      metadata: { rule: "min_length" },
    });
  });

  test("the authenticator app answers its key, then recovery codes for the first second factor and none after", async () => {
    const { account } = await signedIn();
    expect(await account.beginTotp()).toMatchObject({ secret: expect.any(String), otpauthUri: expect.any(String) });
    await expect(account.confirmTotp("000000")).rejects.toMatchObject({ reason: "TOTP_INCORRECT" });

    const codes = await account.confirmTotp(rightTotp);
    expect(codes).toHaveLength(10);
    expect(instance.user).toMatchObject({ totp: true, recoveryCodes: codes });
    expect(await account.confirmTotp(rightTotp)).toEqual([]);

    const fresh = await account.newRecoveryCodes();
    expect(fresh).toHaveLength(10);
    expect(fresh).not.toEqual(codes);
    await account.removeTotp();
    expect(instance.user).toMatchObject({ totp: false, recoveryCodes: [] });
  });

  test("addPasskey creates the passkey in the browser and finishes the registration with it", async () => {
    const browser = passkeyStub("new-credential");
    const { account } = await signedIn();
    expect(await account.addPasskey(browser)).toEqual([]);

    const begun = instance.calls[0];
    expect(begun).toEqual({ method: "BeginPasskeyRegistration", request: { parent: userName } });
    expect(JSON.parse(browser.create.mock.calls[0]![0])).toMatchObject({
      rp: { id: "localhost" },
      attestation: "none",
    });
    expect(instance.calls[1]).toEqual({
      method: "FinishPasskeyRegistration",
      request: { registration: "registration-1", credential: await browser.create.mock.results[0]!.value },
    });
    expect(instance.user.passkeys.map((key) => key.credentialId)).toEqual(["credential-1", "new-credential"]);
  });

  test("addPasskey answers nothing when the user closes the browser's dialog, and finishes nothing", async () => {
    const browser = passkeyStub();
    browser.create.mockRejectedValue(
      new EmailauthnError({ code: "canceled", reason: "PASSKEY_CANCELLED", message: "closed" }),
    );
    const { account } = await signedIn();
    expect(await account.addPasskey(browser)).toBeUndefined();
    expect(instance.calls.map((call) => call.method)).toEqual(["BeginPasskeyRegistration"]);
  });

  test("addPasskey passes on any other failure of the browser", async () => {
    const browser = passkeyStub();
    const exists = new EmailauthnError({
      code: "failed_precondition",
      reason: "PASSKEY_ALREADY_REGISTERED",
      message: "",
    });
    browser.create.mockRejectedValue(exists);
    const { account } = await signedIn();
    await expect(account.addPasskey(browser)).rejects.toBe(exists);
  });

  test("passkeys are listed, renamed, and removed", async () => {
    const { account } = await signedIn();
    expect(await account.passkeys()).toMatchObject([{ name: passkey, displayName: "Laptop" }]);
    await account.renamePasskey(passkey, "Work laptop");
    expect(instance.user.passkeys[0]?.displayName).toBe("Work laptop");
    await account.removePasskey(passkey);
    expect(await account.passkeys()).toEqual([]);
  });

  test("the last way to sign in cannot be removed", async () => {
    instance.config.firstFactors = ["AUTH_FACTOR_SOCIAL"];
    instance.user.password = "";
    instance.user.passkeys = [];
    const { account } = await signedIn();
    expect(await account.socialIdentities()).toMatchObject([{ name: identity, provider: "google" }]);
    await expect(account.removeSocialIdentity(identity)).rejects.toMatchObject({ reason: "LAST_SIGN_IN_METHOD" });
    expect(instance.user.identities).toHaveLength(1);
  });

  test("sessions are listed, one is revoked, then every other", async () => {
    instance.user.sessions.push({ name: `${userName}/sessions/0190a1be-0000-7000-8000-000000000004` });
    const { account, client: signed } = await signedIn();
    expect((await account.sessions()).map((session) => session.current ?? false)).toEqual([true, false, false]);
    await account.revokeSession(otherSession);
    expect(instance.user.sessions).toHaveLength(2);
    await account.revokeOtherSessions();
    expect(instance.user.sessions.map((session) => session.name)).toEqual([sessionName]);
    expect(signed.session.getState().status).toBe("signed-in");
  });

  test("an access token the instance refuses is refreshed, and the call made once more", async () => {
    const { account } = await signedIn();
    instance.fail("GetUser", new EmailauthnError({ code: "unauthenticated", status: 401, message: "expired" }));
    expect(await account.user()).toMatchObject({ name: userName });
    expect(instance.calls.map((call) => call.method)).toEqual(["GetUser", "RefreshSession", "GetUser"]);
  });
});

describe("stepUpFor", () => {
  test("reads what a call guarded by a recent sign-in asks, over the wire", async () => {
    instance.recent = false;
    const { account } = await signedIn();
    const once = await account.removePassword().catch((error: unknown) => error);
    expect(stepUpFor(once)).toEqual({ aal: 1 });

    instance.user.totp = true;
    const twice = await account.removeTotp().catch((error: unknown) => error);
    expect(stepUpFor(twice)).toEqual({ aal: 2 });
    expect(instance.user).toMatchObject({ password, totp: true });
  });

  const errors: Record<string, { error: unknown; want: { aal: number } | null }> = {
    "one with no assurance level": { error: reasonError("REAUTHENTICATION_REQUIRED"), want: { aal: 1 } },
    "one whose level is not a number": {
      error: reasonError("REAUTHENTICATION_REQUIRED", "failed_precondition", { required_aal: "high" }),
      want: { aal: 1 },
    },
    "another reason": { error: reasonError("PASSWORD_INCORRECT"), want: null },
    "an error that is not the instance's": { error: new Error("REAUTHENTICATION_REQUIRED"), want: null },
    "nothing at all": { error: undefined, want: null },
  };
  for (const [name, { error, want }] of Object.entries(errors)) {
    test(`answers ${JSON.stringify(want)} for ${name}`, () => {
      expect(stepUpFor(error)).toEqual(want);
    });
  }
});

describe("pendingLink", () => {
  function tabStorage() {
    const items = new Map<string, string>();
    vi.stubGlobal("sessionStorage", {
      getItem: (key: string) => items.get(key) ?? null,
      setItem: (key: string, value: string) => {
        items.set(key, value);
      },
      removeItem: (key: string) => {
        items.delete(key);
      },
    });
    return items;
  }

  test("a noted flow is had until it is taken, and taking it forgets it", () => {
    const items = tabStorage();
    const linking = client();
    expect(pendingLink.has(linking)).toBe(false);
    pendingLink.note(linking, "projects/acme/flows/f1");

    expect(JSON.parse(items.get(`${linking.options.storageKey}:link`)!)).toEqual({
      flow: "projects/acme/flows/f1",
      until: Date.now() + 15 * 60_000,
    });
    expect(pendingLink.has(linking)).toBe(true);
    expect(pendingLink.take(linking)).toBe("projects/acme/flows/f1");
    expect(items.size).toBe(0);
    expect(pendingLink.has(linking)).toBe(false);
    expect(pendingLink.take(linking)).toBeNull();
  });

  test("the note lapses after its 15 minutes, and taking it then answers nothing but still clears it", () => {
    const items = tabStorage();
    const linking = client();
    pendingLink.note(linking, "projects/acme/flows/f1");
    vi.advanceTimersByTime(15 * 60_000 - 1);
    expect(pendingLink.has(linking)).toBe(true);
    vi.advanceTimersByTime(1);
    expect(pendingLink.has(linking)).toBe(false);
    expect(pendingLink.take(linking)).toBeNull();
    expect(items.size).toBe(0);
  });

  test("each client reads its own note", () => {
    tabStorage();
    const linking = client();
    pendingLink.note(linking, "projects/acme/flows/f1");
    expect(pendingLink.has(client())).toBe(false);
  });

  test("a note that is not one is not had", () => {
    const items = tabStorage();
    const linking = client();
    for (const stored of ["{not json", "null", JSON.stringify({ until: Date.now() + 60_000 })]) {
      items.set(`${linking.options.storageKey}:link`, stored);
      expect(pendingLink.has(linking)).toBe(false);
    }
  });

  test("a browser without sessionStorage notes nothing, and has nothing to take", () => {
    const linking = client();
    pendingLink.note(linking, "projects/acme/flows/f1");
    expect(pendingLink.has(linking)).toBe(false);
    expect(pendingLink.take(linking)).toBeNull();
  });

  test("a browser that refuses sessionStorage notes nothing, and has nothing to take", () => {
    const linking = client();
    Object.defineProperty(globalThis, "sessionStorage", {
      configurable: true,
      get: () => {
        throw new DOMException("denied", "SecurityError");
      },
    });
    try {
      pendingLink.note(linking, "projects/acme/flows/f1");
      expect(pendingLink.has(linking)).toBe(false);
      expect(pendingLink.take(linking)).toBeNull();
    } finally {
      Reflect.deleteProperty(globalThis, "sessionStorage");
    }
  });
});
