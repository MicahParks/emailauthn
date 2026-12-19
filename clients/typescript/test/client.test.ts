import { create, toBinary } from "@bufbuild/protobuf";
import { describe, expect, test } from "vitest";
import {
  Code,
  EmailDelivery,
  FlowIntent,
  FlowStep,
  ConnectError,
  ErrorInfoSchema,
  ErrorReason,
  createClient,
  reasonOf,
} from "../src/index.js";
import * as api from "../src/index.js";

const project = "0195c2de-7c4a-7000-8000-00000000e001";
const flow = "0195c2de-7c4a-7000-8000-00000000f101";

function respondWith(status: number, body: unknown) {
  const requests: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    requests.push(new Request(input, init));
    return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  };
  return { fetch, requests };
}

function errorWith(reason: string, domain: string) {
  const detail = toBinary(ErrorInfoSchema, create(ErrorInfoSchema, { reason, domain }));
  return {
    code: "invalid_argument",
    message: "refused",
    details: [{ type: "google.rpc.ErrorInfo", value: btoa(String.fromCharCode(...detail)).replace(/=+$/, "") }],
  };
}

describe("createClient", () => {
  test.each([
    ["a base URL", "https://auth.example.com/api", "https://auth.example.com/api"],
    ["a base URL with a trailing slash", "https://auth.example.com/api/", "https://auth.example.com/api"],
  ])("sends the key to %s", async (_name, baseUrl, want) => {
    const { fetch, requests } = respondWith(200, {
      flow: { name: `projects/${project}/flows/${flow}`, step: "FLOW_STEP_FIRST_FACTOR" },
      flowToken: "ea_ft_example",
      code: "123456",
      fromTheFuture: true,
    });
    const client = createClient({ apiKey: "ea_sk_example", baseUrl, fetch });
    const created = await client.flows.createFlow({
      intent: FlowIntent.SIGN_IN,
      email: "ada@example.com",
      sendEmail: { delivery: EmailDelivery.RETURNED },
    });
    expect(created.flow?.name).toBe(`projects/${project}/flows/${flow}`);
    expect(created.flow?.step).toBe(FlowStep.FIRST_FACTOR);
    expect(created.flowToken).toBe("ea_ft_example");
    expect(created.code).toBe("123456");
    expect(requests).toHaveLength(1);
    expect(requests[0]?.url).toBe(`${want}/emailauthn.v1.FlowService/CreateFlow`);
    expect(requests[0]?.headers.get("Authorization")).toBe("Bearer ea_sk_example");
    expect(await requests[0]?.json()).toEqual({
      intent: "FLOW_INTENT_SIGN_IN",
      email: "ada@example.com",
      sendEmail: { delivery: "EMAIL_DELIVERY_RETURNED" },
    });
  });

  test("has a client for every service of emailauthn.v1", () => {
    const client = createClient({ apiKey: "ea_sk_example", baseUrl: "https://auth.example.com/api" });
    const services = Object.values(api).filter(
      (value) => typeof value === "object" && value !== null && (value as { kind?: unknown }).kind === "service",
    );
    expect(Object.keys(client)).toHaveLength(services.length);
    expect(Object.keys(client)).toEqual([
      "flows",
      "users",
      "userEmails",
      "sessions",
      "passwords",
      "totp",
      "passkeys",
      "socialIdentities",
      "groups",
      "projectConfig",
    ]);
  });
});

describe("reasonOf", () => {
  test.each([
    ["a known reason", errorWith("CODE_INCORRECT", "emailauthn.com"), ErrorReason.CODE_INCORRECT],
    ["a reason this version does not know", errorWith("FROM_THE_FUTURE", "emailauthn.com"), ErrorReason.UNSPECIFIED],
    ["another domain", errorWith("CODE_INCORRECT", "example.com"), ErrorReason.UNSPECIFIED],
    ["no detail", { code: "invalid_argument", message: "refused" }, ErrorReason.UNSPECIFIED],
  ])("reads %s", async (_name, body, want) => {
    const { fetch } = respondWith(400, body);
    const client = createClient({ apiKey: "ea_sk_example", baseUrl: "https://auth.example.com/api", fetch });
    const error = await client.flows
      .advanceFlow({
        name: `projects/${project}/flows/${flow}`,
        flowToken: "ea_ft_example",
        action: { case: "input", value: { input: { case: "emailCode", value: "000000" } } },
      })
      .then(
        () => undefined,
        (reason: unknown) => reason,
      );
    expect(error).toBeInstanceOf(ConnectError);
    expect(ConnectError.from(error).code).toBe(Code.InvalidArgument);
    expect(reasonOf(error)).toBe(want);
  });

  test("is unspecified for anything that is not an EmailAuthn error", () => {
    expect(reasonOf(new Error("boom"))).toBe(ErrorReason.UNSPECIFIED);
    expect(reasonOf(undefined)).toBe(ErrorReason.UNSPECIFIED);
    expect(reasonOf(null)).toBe(ErrorReason.UNSPECIFIED);
    expect(reasonOf("CODE_INCORRECT")).toBe(ErrorReason.UNSPECIFIED);
  });
});
