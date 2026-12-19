import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { createApi } from "../src/core/api.js";
import { EmailauthnError } from "../src/core/errors.js";
import { connectError, retryInfoDetail } from "./helpers.js";

type FetchCall = { url: string; init: RequestInit };

function recorder(...responses: (Response | Error)[]) {
  const calls: FetchCall[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ url: String(input), init: init ?? {} });
    const next = responses.shift() ?? Response.json({});
    if (next instanceof Error) throw next;
    return next;
  });
  return { calls, fetch: fetch as unknown as typeof globalThis.fetch };
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("createApi", () => {
  test("posts Connect JSON with the publishable key", async () => {
    const { calls, fetch } = recorder(Response.json({ flow: { name: "projects/acme/flows/1" }, flowToken: "ea_ft_1" }));
    const api = createApi({ baseUrl: "https://auth.example.com/api/", publishableKey: "ea_pk_test", fetch });

    const response = await api.createFlow({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com", locale: "de" });

    expect(response).toEqual({ flow: { name: "projects/acme/flows/1" }, flowToken: "ea_ft_1" });
    expect(calls).toHaveLength(1);
    expect(calls[0]!.url).toBe("https://auth.example.com/api/emailauthn.v1.FlowService/CreateFlow");
    expect(calls[0]!.init).toMatchObject({
      method: "POST",
      credentials: "omit",
      headers: {
        Authorization: "Bearer ea_pk_test",
        "Connect-Protocol-Version": "1",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com", locale: "de" }),
    });
  });

  test("a user's call carries its access token in place of the key", async () => {
    const { calls, fetch } = recorder(Response.json({ userEmails: [] }));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    const response = await api.call(
      "emailauthn.v1.UserEmailService/ListUserEmails",
      { parent: "projects/acme/users/u" },
      { bearer: "access.token" },
    );

    expect(response).toEqual({ userEmails: [] });
    expect(calls[0]!.url).toBe("https://auth.example.com/api/emailauthn.v1.UserEmailService/ListUserEmails");
    expect(calls[0]!.init.headers).toMatchObject({ Authorization: "Bearer access.token" });
  });

  test("each method calls its own procedure", async () => {
    const { calls, fetch } = recorder();
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    await api.getFlow({ name: "projects/acme/flows/1", flowToken: "ea_ft_1" });
    await api.advanceFlow({ name: "projects/acme/flows/1", flowToken: "ea_ft_1", input: { emailCode: "123456" } });
    await api.verifyEmailLink({ linkToken: "t" });
    await api.refreshSession({ refreshToken: "r" });
    await api.revokeSession({ refreshToken: "r" }, { keepalive: true });
    await api.getProjectConfig();

    expect(calls.map((call) => call.url.replace("https://auth.example.com/api/", ""))).toEqual([
      "emailauthn.v1.FlowService/GetFlow",
      "emailauthn.v1.FlowService/AdvanceFlow",
      "emailauthn.v1.FlowService/VerifyEmailLink",
      "emailauthn.v1.SessionService/RefreshSession",
      "emailauthn.v1.SessionService/RevokeSession",
      "emailauthn.v1.ProjectConfigService/GetProjectConfig",
    ]);
    expect(calls[4]!.init.keepalive).toBe(true);
    expect(calls[5]!.init.body).toBe("{}");
  });

  test("a refusal is an EmailauthnError with its reason", async () => {
    const { fetch } = recorder(connectError("failed_precondition", "CODE_INCORRECT", 400));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    const error = await api.verifyEmailLink({ linkToken: "t" }).catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(EmailauthnError);
    expect(error).toMatchObject({ code: "failed_precondition", reason: "CODE_INCORRECT", status: 400 });
  });

  test("a request that never arrives is unavailable with no status", async () => {
    const { fetch } = recorder(new TypeError("Failed to fetch"));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    await expect(api.refreshSession({ refreshToken: "r" })).rejects.toMatchObject({ code: "unavailable", status: 0 });
  });

  test("an aborted call rejects with the abort itself", async () => {
    const controller = new AbortController();
    const abort = new DOMException("stop", "AbortError");
    const { fetch } = recorder(abort);
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });
    controller.abort(abort);

    await expect(api.refreshSession({ refreshToken: "r" }, { signal: controller.signal })).rejects.toBe(abort);
  });
});

describe("the rate-limit retry", () => {
  const limited = (seconds: number, nanos = 0) =>
    connectError("resource_exhausted", "RATE_LIMITED", 429, [retryInfoDetail(seconds, nanos)]);

  test("sends again after a delay of at most two seconds", async () => {
    const { calls, fetch } = recorder(limited(1, 500_000_000), Response.json({ accessToken: "a" }));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    const pending = api.refreshSession({ refreshToken: "r" });
    await vi.advanceTimersByTimeAsync(1499);
    expect(calls).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(101);

    await expect(pending).resolves.toEqual({ accessToken: "a" });
    expect(calls).toHaveLength(2);
  });

  test("gives up after two retries", async () => {
    const { calls, fetch } = recorder(limited(0), limited(0), limited(0), Response.json({}));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    const pending = api.refreshSession({ refreshToken: "r" }).catch((caught: unknown) => caught);
    await vi.advanceTimersByTimeAsync(1000);

    expect(await pending).toMatchObject({ reason: "RATE_LIMITED" });
    expect(calls).toHaveLength(3);
  });

  test("surfaces an hourly window at once", async () => {
    const { calls, fetch } = recorder(limited(1800), Response.json({}));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    await expect(api.createFlow({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" })).rejects.toMatchObject({
      reason: "RATE_LIMITED",
      retryDelayMs: 1_800_000,
    });
    expect(calls).toHaveLength(1);
  });

  test("is off with maxRetries 0", async () => {
    const { calls, fetch } = recorder(limited(0), Response.json({}));
    const api = createApi({
      baseUrl: "https://auth.example.com/api",
      publishableKey: "ea_pk_test",
      fetch,
      maxRetries: 0,
    });

    await expect(api.createFlow({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" })).rejects.toMatchObject({
      reason: "RATE_LIMITED",
    });
    expect(calls).toHaveLength(1);
  });

  test("ends with the call's signal", async () => {
    const controller = new AbortController();
    const { calls, fetch } = recorder(limited(2), Response.json({}));
    const api = createApi({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test", fetch });

    const pending = api
      .createFlow({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" }, { signal: controller.signal })
      .catch((caught: unknown) => caught);
    await vi.advanceTimersByTimeAsync(500);
    controller.abort();

    expect(await pending).toMatchObject({ reason: "RATE_LIMITED" });
    expect(calls).toHaveLength(1);
  });
});
