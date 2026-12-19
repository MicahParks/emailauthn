import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { EmailauthnError } from "../src/core/errors.js";
import type { BackendExchange, BackendSession } from "../src/core/exchange.js";
import { SessionManager } from "../src/core/session.js";
import { memoryStorage } from "../src/core/storage.js";
import { readAccessToken } from "../src/core/token.js";
import { timestampMs } from "../src/core/wire.js";
import { FakeInstance, Origin, accessToken, reasonError } from "./helpers.js";

const offline = () => new EmailauthnError({ code: "unavailable", message: "offline" });

function tab(origin: Origin, instance: FakeInstance): SessionManager {
  return new SessionManager({ api: instance.api, storage: origin.storage(), name: "test", env: origin.env() });
}

function signedInTokens(instance: FakeInstance) {
  const tokens = instance.tokens();
  return { ...tokens, accessTokenExpireTime: timestampMs(tokens.accessTokenExpireTime)! };
}

function counterOf(manager: SessionManager): unknown {
  const token = manager.getState().accessToken;
  return token ? JSON.parse(atob(token.split(".")[1]!.replaceAll("-", "+").replaceAll("_", "/"))).n : null;
}

let origin: Origin;
let instance: FakeInstance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  origin = new Origin();
  instance = new FakeInstance();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("restoring", () => {
  test("is loading until asked, then signed out with nothing stored", async () => {
    const manager = tab(origin, instance);
    expect(manager.getState().status).toBe("loading");

    await manager.start();

    expect(manager.getState()).toMatchObject({ status: "signed-out", user: null, accessToken: null });
    expect(instance.refreshes).toBe(0);
  });

  test("trades the stored refresh token for a session", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const seen: string[] = [];
    manager.subscribe(() => seen.push(manager.getState().status));

    await manager.start();

    expect(seen).toEqual(["signed-in"]);
    expect(manager.getState()).toMatchObject({
      status: "signed-in",
      user: {
        name: "projects/acme/users/0190a1be-0000-7000-8000-000000000001",
        email: "ada@example.com",
        emailVerified: true,
        claims: { plan: "pro" },
      },
      sessionName:
        "projects/acme/users/0190a1be-0000-7000-8000-000000000001/sessions/0190a1be-0000-7000-8000-000000000002",
      accessTokenExpireTime: Date.now() + 300_000,
    });
    expect(origin.stored.get("session")).toBe("ea_rt_1");
  });

  for (const reason of [
    "REFRESH_TOKEN_INVALID",
    "REFRESH_TOKEN_REUSED",
    "SESSION_REVOKED",
    "SESSION_EXPIRED",
    "USER_BLOCKED",
  ]) {
    test(`${reason} ends the session and forgets the token`, async () => {
      origin.stored.set("session", instance.refreshToken);
      instance.failures.push(reasonError(reason));
      const manager = tab(origin, instance);

      await manager.start();

      expect(manager.getState().status).toBe("signed-out");
      expect(origin.stored.has("session")).toBe(false);
      await vi.advanceTimersByTimeAsync(600_000);
      expect(instance.refreshes).toBe(1);
    });
  }

  test("stays loading through a failure that is not about the session, and tries again", async () => {
    origin.stored.set("session", instance.refreshToken);
    instance.failures.push(offline(), reasonError("ORIGIN_NOT_ALLOWED", "permission_denied"));
    const manager = tab(origin, instance);

    await manager.start();
    expect(manager.getState().status).toBe("loading");
    expect(origin.stored.get("session")).toBe("ea_rt_0");

    await vi.advanceTimersByTimeAsync(1_000);
    expect(instance.refreshes).toBe(2);
    expect(manager.getState().status).toBe("loading");

    await vi.advanceTimersByTimeAsync(2_000);
    expect(manager.getState().status).toBe("signed-in");
    expect(origin.stored.get("session")).toBe("ea_rt_1");
  });
});

describe("rotation", () => {
  test("refreshes a minute before the access token expires", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();

    await vi.advanceTimersByTimeAsync(239_999);
    expect(instance.refreshes).toBe(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(instance.refreshes).toBe(2);
    expect(origin.stored.get("session")).toBe("ea_rt_2");
    expect(counterOf(manager)).toBe(2);

    await vi.advanceTimersByTimeAsync(240_000);
    expect(instance.refreshes).toBe(3);
  });

  test("a short-lived token refreshes a quarter of its life early", async () => {
    instance.lifetimeMs = 20_000;
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();

    await vi.advanceTimersByTimeAsync(14_999);
    expect(instance.refreshes).toBe(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(instance.refreshes).toBe(2);
    expect(manager.getState().status).toBe("signed-in");
  });

  test("keeps the session through a failed refresh and retries at 1, 2, 4, then 15 seconds", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();
    instance.failures.push(offline(), offline(), offline(), offline());

    await vi.advanceTimersByTimeAsync(240_000);
    expect(instance.refreshes).toBe(2);
    expect(manager.getState().status).toBe("signed-in");
    for (const [wait, refreshes] of [
      [1_000, 3],
      [2_000, 4],
      [4_000, 5],
      [14_999, 5],
      [1, 6],
    ] as const) {
      await vi.advanceTimersByTimeAsync(wait);
      expect(instance.refreshes).toBe(refreshes);
    }
    expect(manager.getState().status).toBe("signed-in");
    expect(origin.stored.get("session")).toBe("ea_rt_2");
  });

  test("a session revoked on the server ends at the next refresh", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();
    instance.revoked = true;

    await vi.advanceTimersByTimeAsync(240_000);

    expect(manager.getState().status).toBe("signed-out");
    expect(origin.stored.has("session")).toBe(false);
  });

  test("stop ends the timers", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();

    manager.stop();
    await vi.advanceTimersByTimeAsync(600_000);

    expect(instance.refreshes).toBe(1);
  });
});

describe("getAccessToken", () => {
  test("restores first, then answers the token it holds without a call", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);

    const token = await manager.getAccessToken();

    expect(readAccessToken(token!)?.user.email).toBe("ada@example.com");
    expect(await manager.getAccessToken()).toBe(token);
    expect(instance.refreshes).toBe(1);
  });

  test("is null when signed out", async () => {
    const manager = tab(origin, instance);
    expect(await manager.getAccessToken()).toBeNull();
    expect(await manager.getAccessToken({ forceRefresh: true })).toBeNull();
  });

  test("refreshes an expired token once for every caller", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const first = await manager.getAccessToken();
    vi.setSystemTime(Date.now() + 301_000);

    const tokens = await Promise.all([manager.getAccessToken(), manager.getAccessToken(), manager.getAccessToken()]);

    expect(instance.refreshes).toBe(2);
    expect(new Set(tokens).size).toBe(1);
    expect(tokens[0]).not.toBe(first);
  });

  test("forceRefresh rotates even a fresh token", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();

    await manager.getAccessToken({ forceRefresh: true });

    expect(instance.refreshes).toBe(2);
    expect(counterOf(manager)).toBe(2);
  });

  test("answers a token due for a refresh that failed, for as long as it is good", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const held = await manager.getAccessToken();
    vi.setSystemTime(Date.now() + 290_000);
    instance.failures.push(offline());

    expect(await manager.getAccessToken()).toBe(held);
    expect(instance.refreshes).toBe(2);
    expect(await manager.getAccessToken()).not.toBe(held);
    expect(instance.refreshes).toBe(3);
  });

  test("rejects when an expired token cannot be refreshed, and the session stays", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();
    vi.setSystemTime(Date.now() + 301_000);
    instance.failures.push(offline());

    await expect(manager.getAccessToken()).rejects.toMatchObject({ code: "unavailable" });
    expect(manager.getState().status).toBe("signed-in");
    expect(readAccessToken((await manager.getAccessToken())!)).not.toBeNull();
  });
});

describe("fetch", () => {
  function backend(...statuses: number[]) {
    const seen: (string | null)[] = [];
    vi.stubGlobal("fetch", async (request: Request) => {
      seen.push(request.headers.get("Authorization"));
      return new Response(await request.text(), { status: statuses.shift() ?? 200 });
    });
    return seen;
  }

  test("sends the access token as a bearer token", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const seen = backend();

    const response = await manager.fetch("https://app.example.com/api/me", { method: "POST", body: "hello" });

    expect(await response.text()).toBe("hello");
    expect(seen).toEqual([`Bearer ${manager.getState().accessToken}`]);
  });

  test("a 401 refreshes the session and sends the request once more", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const first = await manager.getAccessToken();
    const seen = backend(401, 200);

    const response = await manager.fetch(
      new Request("https://app.example.com/api/me", { method: "POST", body: "hello" }),
    );

    expect(response.status).toBe(200);
    expect(await response.text()).toBe("hello");
    expect(seen).toEqual([`Bearer ${first}`, `Bearer ${manager.getState().accessToken}`]);
    expect(seen[1]).not.toBe(seen[0]);
    expect(instance.refreshes).toBe(2);
  });

  test("a second 401 is the answer", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    const seen = backend(401, 401, 200);

    const response = await manager.fetch("https://app.example.com/api/me");

    expect(response.status).toBe(401);
    expect(seen).toHaveLength(2);
  });

  test("signed out, it sends the request bare and keeps a 401", async () => {
    const manager = tab(origin, instance);
    const seen = backend(401);

    const response = await manager.fetch("https://app.example.com/api/me");

    expect(response.status).toBe(401);
    expect(seen).toEqual([null]);
  });
});

describe("signing in and out", () => {
  test("adopt stores the refresh token and signs the page in", async () => {
    const manager = tab(origin, instance);
    await manager.start();

    await manager.adopt(signedInTokens(instance));

    expect(manager.getState().status).toBe("signed-in");
    expect(origin.stored.get("session")).toBe("ea_rt_0");
    await vi.advanceTimersByTimeAsync(240_000);
    expect(instance.refreshes).toBe(1);
    expect(origin.stored.get("session")).toBe("ea_rt_1");
  });

  test("signOut forgets the token, then revokes the session with it", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();

    await manager.signOut();

    expect(manager.getState()).toMatchObject({ status: "signed-out", user: null, accessToken: null });
    expect(origin.stored.has("session")).toBe(false);
    expect(instance.revokes).toBe(1);
    expect(instance.revoked).toBe(true);
    await vi.advanceTimersByTimeAsync(600_000);
    expect(instance.refreshes).toBe(1);
  });

  test("signOut signs the page out even when the revoke cannot be sent", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();
    instance.api.revokeSession = async () => {
      throw offline();
    };

    await manager.signOut();

    expect(manager.getState().status).toBe("signed-out");
    expect(origin.stored.has("session")).toBe(false);
  });

  test("signOut waits for a refresh in flight and revokes with the rotated token", async () => {
    origin.stored.set("session", instance.refreshToken);
    const manager = tab(origin, instance);
    await manager.start();
    const revoked: string[] = [];
    const revoke = instance.api.revokeSession;
    instance.api.revokeSession = async (request, options) => {
      revoked.push(request.refreshToken ?? "");
      return revoke(request, options);
    };

    const refreshing = manager.refresh();
    await manager.signOut();
    await refreshing;

    expect(revoked).toEqual(["ea_rt_2"]);
    expect(instance.revoked).toBe(true);
    expect(manager.getState().status).toBe("signed-out");
  });
});

describe("tabs of one origin", () => {
  test("a sign-in in one tab signs the others in without a call", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    await Promise.all([a.start(), b.start()]);

    await a.adopt(signedInTokens(instance));
    await vi.advanceTimersByTimeAsync(0);

    expect(b.getState()).toMatchObject({ status: "signed-in", user: { email: "ada@example.com" } });
    expect(b.getState().accessToken).toBe(a.getState().accessToken);
    expect(instance.refreshes).toBe(0);
  });

  test("one refresh serves every tab", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    const c = tab(origin, instance);
    await Promise.all([a.start(), b.start(), c.start()]);
    await a.adopt(signedInTokens(instance));

    await vi.advanceTimersByTimeAsync(240_000);

    expect(instance.refreshes).toBe(1);
    expect([counterOf(a), counterOf(b), counterOf(c)]).toEqual([1, 1, 1]);
    await vi.advanceTimersByTimeAsync(240_000);
    expect(instance.refreshes).toBe(2);
    expect(instance.revoked).toBe(false);
  });

  test("a tab that heard nothing still rotates with the stored token, never a stale one", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    await Promise.all([a.start(), b.start()]);
    await a.adopt(signedInTokens(instance));
    await vi.advanceTimersByTimeAsync(0);
    origin.delivers = false;

    await vi.advanceTimersByTimeAsync(240_000);
    await vi.advanceTimersByTimeAsync(600_000);

    expect(instance.revoked).toBe(false);
    expect(a.getState().status).toBe("signed-in");
    expect(b.getState().status).toBe("signed-in");
    expect(origin.stored.get("session")).toBe(instance.refreshToken);
  });

  test("a sign-out in one tab signs the others out and revokes once", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    await Promise.all([a.start(), b.start()]);
    await a.adopt(signedInTokens(instance));
    await vi.advanceTimersByTimeAsync(0);

    await b.signOut();
    await vi.advanceTimersByTimeAsync(0);

    expect(a.getState().status).toBe("signed-out");
    expect(instance.revokes).toBe(1);
    await vi.advanceTimersByTimeAsync(600_000);
    expect(instance.refreshes).toBe(0);
  });

  test("a tab opened later restores from the shared storage", async () => {
    const a = tab(origin, instance);
    await a.start();
    await a.adopt(signedInTokens(instance));

    const b = tab(origin, instance);
    await b.start();
    await vi.advanceTimersByTimeAsync(0);

    expect(b.getState().status).toBe("signed-in");
    expect(counterOf(a)).toBe(1);
    expect(instance.revoked).toBe(false);
  });

  test("a page shown again notices a sign-out it did not hear", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    await Promise.all([a.start(), b.start()]);
    await a.adopt(signedInTokens(instance));
    await vi.advanceTimersByTimeAsync(0);
    origin.delivers = false;
    await a.signOut();
    expect(b.getState().status).toBe("signed-in");

    origin.wake();
    await vi.advanceTimersByTimeAsync(0);

    expect(b.getState().status).toBe("signed-out");
  });

  test("a page shown again notices a sign-in it did not hear", async () => {
    const a = tab(origin, instance);
    const b = tab(origin, instance);
    await Promise.all([a.start(), b.start()]);
    origin.delivers = false;
    await a.adopt(signedInTokens(instance));
    expect(b.getState().status).toBe("signed-out");

    origin.wake();
    await vi.advanceTimersByTimeAsync(0);

    expect(b.getState().status).toBe("signed-in");
    expect(instance.revoked).toBe(false);
  });

  test("the network returning retries a failed refresh at once", async () => {
    origin.stored.set("session", instance.refreshToken);
    instance.failures.push(offline());
    const manager = tab(origin, instance);
    await manager.start();
    expect(manager.getState().status).toBe("loading");

    origin.wake();
    await vi.advanceTimersByTimeAsync(0);

    expect(manager.getState().status).toBe("signed-in");
  });

  test("memory storage keeps a tab's session to itself", async () => {
    const lone = new SessionManager({ api: instance.api, storage: memoryStorage(), name: "test", env: origin.env() });
    const other = tab(origin, instance);
    await Promise.all([lone.start(), other.start()]);

    await lone.adopt(signedInTokens(instance));
    await vi.advanceTimersByTimeAsync(0);

    expect(lone.getState().status).toBe("signed-in");
    expect(other.getState().status).toBe("signed-out");
    expect(origin.stored.size).toBe(0);
  });
});

describe("a backend exchange", () => {
  function exchange(session: () => BackendSession | null) {
    const calls: string[] = [];
    const handed: unknown[] = [];
    const backend: BackendExchange = {
      signIn: async (tokens) => {
        calls.push("signIn");
        handed.push(tokens);
        return session() ?? undefined;
      },
      refresh: async () => {
        calls.push("refresh");
        return session();
      },
      signOut: async () => {
        calls.push("signOut");
      },
    };
    return { backend, calls, handed };
  }

  function manager(backend: BackendExchange): SessionManager {
    return new SessionManager({
      api: instance.api,
      storage: memoryStorage(),
      exchange: backend,
      name: "test",
      env: origin.env(),
    });
  }

  test("asks the backend for the session, never the instance", async () => {
    let n = 0;
    const { backend, calls } = exchange(() => ({
      accessToken: accessToken({ sub: "u", email: "ada@example.com", n: ++n }),
      accessTokenExpireTime: Date.now() + 100_000,
    }));
    const session = manager(backend);

    await session.start();
    expect(session.getState()).toMatchObject({ status: "signed-in", user: { email: "ada@example.com" } });

    await vi.advanceTimersByTimeAsync(75_000);
    expect(calls).toEqual(["refresh", "refresh"]);
    expect(instance.refreshes).toBe(0);
  });

  test("hands a new session's tokens over and keeps only what the backend returns", async () => {
    const { backend, handed } = exchange(() => ({}));
    const session = manager(backend);
    await session.start();
    const tokens = signedInTokens(instance);

    await session.adopt(tokens);

    expect(handed).toEqual([tokens]);
    expect(session.getState()).toMatchObject({
      status: "signed-in",
      accessToken: null,
      accessTokenExpireTime: null,
      user: { email: "ada@example.com" },
    });
    expect(await session.getAccessToken()).toBeNull();
    await vi.advanceTimersByTimeAsync(600_000);
    expect(instance.refreshes).toBe(0);
  });

  test("takes the user from the backend when it names one", async () => {
    const { backend } = exchange(() => ({ user: { email: "grace@example.com", emailVerified: true } }));
    const session = manager(backend);

    await session.start();

    expect(session.getState().user).toEqual({
      name: "",
      id: "",
      email: "grace@example.com",
      emailVerified: true,
      claims: {},
    });
  });

  test("no session at the backend is signed out", async () => {
    const { backend } = exchange(() => null);
    const session = manager(backend);

    await session.start();

    expect(session.getState().status).toBe("signed-out");
  });

  test("signs out through the backend, and stays signed in when that fails", async () => {
    const { backend, calls } = exchange(() => ({}));
    const session = manager(backend);
    await session.start();

    backend.signOut = async () => {
      throw new Error("The session endpoint answered 500.");
    };
    await expect(session.signOut()).rejects.toThrow("500");
    expect(session.getState().status).toBe("signed-in");

    backend.signOut = async () => {
      calls.push("signOut");
    };
    await session.signOut();
    expect(session.getState().status).toBe("signed-out");
    expect(instance.revokes).toBe(0);
  });
});
