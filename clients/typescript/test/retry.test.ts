import { create, toBinary } from "@bufbuild/protobuf";
import { describe, expect, test } from "vitest";
import {
  Code,
  ConnectError,
  ErrorInfoSchema,
  RetryInfoSchema,
  createClient,
  type ClientOptions,
} from "../src/index.js";

function base64(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes)).replace(/=+$/, "");
}

function limited(reason: string, delayMs?: number) {
  const details = [
    {
      type: "google.rpc.ErrorInfo",
      value: base64(toBinary(ErrorInfoSchema, create(ErrorInfoSchema, { reason, domain: "emailauthn.com" }))),
    },
  ];
  if (delayMs !== undefined) {
    const retryDelay = { seconds: BigInt(Math.floor(delayMs / 1000)), nanos: (delayMs % 1000) * 1e6 };
    details.push({
      type: "google.rpc.RetryInfo",
      value: base64(toBinary(RetryInfoSchema, create(RetryInfoSchema, { retryDelay }))),
    });
  }
  return { code: "resource_exhausted", message: "slow down", details };
}

function failing(failures: number, body: unknown) {
  let calls = 0;
  const fetch: typeof globalThis.fetch = async () => {
    calls++;
    if (calls <= failures) {
      return new Response(JSON.stringify(body), { status: 429, headers: { "Content-Type": "application/json" } });
    }
    return new Response(JSON.stringify({ flow: { email: "ada@example.com" } }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  };
  return { fetch, calls: () => calls };
}

describe("rate-limit retries", () => {
  test.each<[string, number, unknown, Partial<ClientOptions>, number, boolean]>([
    ["retries after the delay", 2, limited("RATE_LIMITED", 10), {}, 3, true],
    ["gives up after two retries", 3, limited("RATE_LIMITED", 10), {}, 3, false],
    ["does not wait out a delay above the cap", 1, limited("RATE_LIMITED", 3_600_000), {}, 1, false],
    ["needs RetryInfo", 1, limited("RATE_LIMITED"), {}, 1, false],
    ["needs the reason", 1, limited("EMAIL_SEND_FAILED", 10), {}, 1, false],
    ["can be turned off", 1, limited("RATE_LIMITED", 10), { maxRetries: 0 }, 1, false],
    ["takes a retry count", 2, limited("RATE_LIMITED", 10), { maxRetries: 1 }, 2, false],
    ["takes a lower cap", 1, limited("RATE_LIMITED", 10), { maxRetryDelayMs: 5 }, 1, false],
    ["retries a delay equal to the cap", 1, limited("RATE_LIMITED", 10), { maxRetryDelayMs: 10 }, 2, true],
  ])("%s", async (_name, failures, body, options, wantCalls, succeeds) => {
    const server = failing(failures, body);
    const client = createClient({
      apiKey: "ea_sk_example",
      baseUrl: "https://auth.example.com/api",
      fetch: server.fetch,
      ...options,
    });
    const result = await client.flows.createFlow({ email: "ada@example.com" }).then(
      (response) => response,
      (error: unknown) => error,
    );
    expect(server.calls()).toBe(wantCalls);
    if (succeeds) {
      expect(result).not.toBeInstanceOf(Error);
    } else {
      expect(result).toBeInstanceOf(ConnectError);
      expect(ConnectError.from(result).code).toBe(Code.ResourceExhausted);
    }
  });

  test("stops waiting when the call is aborted", async () => {
    const server = failing(1, limited("RATE_LIMITED", 1500));
    const client = createClient({
      apiKey: "ea_sk_example",
      baseUrl: "https://auth.example.com/api",
      fetch: server.fetch,
    });
    const started = Date.now();
    const error = await client.flows.createFlow({ email: "ada@example.com" }, { signal: AbortSignal.timeout(50) }).then(
      () => undefined,
      (reason: unknown) => reason,
    );
    expect(error).toBeInstanceOf(ConnectError);
    expect(server.calls()).toBe(1);
    expect(Date.now() - started).toBeLessThan(1000);
  });
});
