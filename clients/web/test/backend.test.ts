import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { productBackend } from "../src/core/flow/backend.js";
import { codeStep, doneStep, emailStep, linkStep } from "../src/core/flow/email.js";
import type { Flow } from "../src/core/flow/machine.js";
import type { TokenStorage } from "../src/core/storage.js";
import { browser } from "./harness.js";
import { FakeInstance, reasonError, rightCode, userName } from "./helpers.js";

let instance: FakeInstance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  instance = new FakeInstance();
});

afterEach(() => {
  vi.useRealTimers();
});

async function signIn(flow: Flow): Promise<void> {
  await flow.send(emailStep, "submit", { email: "ada@example.com" });
  await flow.send(codeStep, "submit", { code: rightCode });
}

async function signInByLink(flow: Flow): Promise<void> {
  await flow.send(emailStep, "submit", { email: "ada@example.com" });
  flow.go({ step: "landing", data: { token: instance.last.linkToken, failure: null } });
  await vi.advanceTimersByTimeAsync(0);
  expect(flow.at(doneStep)).toBeDefined();
}

describe("the flows a signed-in user starts for itself", () => {
  test("reauthenticating replaces the access token and keeps the stored refresh token", async () => {
    const { open, userBackend, session, origin } = browser(instance);
    await signIn(open());
    const before = session.getState();
    const refreshToken = origin.stored.get("session");
    instance.recent = false;

    const flow = open({
      backend: userBackend,
      update: await userBackend.create({ intent: "FLOW_INTENT_REAUTHENTICATE" }),
    });
    expect(instance.requests("CreateFlow").at(-1)).toEqual({ intent: "FLOW_INTENT_REAUTHENTICATE" });
    expect(flow.at(codeStep)?.flow).toMatchObject({
      name: "projects/acme/flows/f2",
      intent: "reauthenticate",
      step: "first-factor",
      email: "ada@example.com",
    });

    await flow.send(codeStep, "submit", { code: rightCode });
    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({
      name: "projects/acme/flows/f2",
      flowToken: "ea_ft_f2",
      input: { emailCode: rightCode },
    });
    expect(flow.at(doneStep)?.completion.user.name).toBe(userName);
    expect(session.getState()).toMatchObject({ status: "signed-in", sessionName: before.sessionName });
    expect(session.getState().accessToken).not.toBe(before.accessToken);
    expect(origin.stored.get("session")).toBe(refreshToken);
    expect(instance.recent).toBe(true);
  });

  test("verifying another address finishes with no tokens, and leaves the session as it was", async () => {
    const { open, userBackend, session } = browser(instance);
    await signIn(open());
    const before = session.getState();

    const created = await userBackend.create({ intent: "FLOW_INTENT_VERIFY_EMAIL", email: "grace@example.com" });
    const flow = open({ backend: userBackend, update: created });
    expect(flow.at(codeStep)?.flow).toMatchObject({ intent: "verify-email", email: "grace@example.com" });
    await flow.send(codeStep, "submit", { code: rightCode });

    expect(flow.at(doneStep)?.completion).toMatchObject({ user: { name: userName }, userCreated: false });
    expect(session.getState()).toBe(before);
    expect(instance.user.emails).toContainEqual(
      expect.objectContaining({ address: "grace@example.com", primary: false, verifyTime: expect.any(String) }),
    );
  });

  test("one whose link was opened in another tab is done here too", async () => {
    instance.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    const { open, userBackend, session, held } = browser(instance);
    await signInByLink(open());
    const flow = open({
      backend: userBackend,
      update: await userBackend.create({ intent: "FLOW_INTENT_VERIFY_EMAIL", email: "grace@example.com" }),
    });
    expect(flow.at(linkStep)?.watching).toBe(true);

    const landed = await productBackend(instance.api, session, held, true).verifyLink(instance.last.linkToken);
    expect(landed).toMatchObject({ kind: "flow", update: { completion: { user: { name: userName } } } });

    await vi.advanceTimersByTimeAsync(3_000);
    expect(flow.at(doneStep)).toMatchObject({
      completion: { user: { name: userName, email: "ada@example.com" }, userCreated: false },
      intent: "verify-email",
    });
  });

  test("one refused because its session is over signs the page out", async () => {
    const { open, userBackend, session } = browser(instance);
    await signIn(open());
    const flow = open({
      backend: userBackend,
      update: await userBackend.create({ intent: "FLOW_INTENT_REAUTHENTICATE" }),
    });
    instance.revoked = true;
    instance.fail("AdvanceFlow", reasonError("SESSION_REVOKED"));
    await flow.send(codeStep, "submit", { code: rightCode });

    expect(flow.getState()).toMatchObject({ step: "email", error: { message: "errorFlowEnded" } });
    expect(session.getState().status).toBe("signed-out");
  });

  test("with no one signed in, a user's flow fails before any call", async () => {
    const { userBackend } = browser(instance);
    await expect(userBackend.create({ intent: "FLOW_INTENT_REAUTHENTICATE" })).rejects.toMatchObject({
      code: "unauthenticated",
    });
    expect(instance.calls).toEqual([]);
  });
});

describe("the flow this browser holds", () => {
  const record = (name: string) => ({
    name,
    token: `ea_ft_${name.split("/").at(-1)}`,
    expireTime: Date.now() + 30 * 60_000,
  });
  const holding = async (held: TokenStorage): Promise<unknown> => JSON.parse((await held.get()) ?? "null");

  test("one started with an address is held from its creation until it completes", async () => {
    const { open, backend, held } = browser(instance);
    const flow = open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(await holding(held)).toEqual(record("projects/acme/flows/f1"));
    expect(await backend.current!()).toBe("projects/acme/flows/f1");

    await flow.send(codeStep, "submit", { code: rightCode });
    expect(await held.get()).toBeNull();
    expect(await backend.current!()).toBeNull();
  });

  test("one with no address is held only once the page leaves on it", async () => {
    instance.enable("social");
    instance.redirectUris = ["https://app.example.com/"];
    const { backend, held } = browser(instance);
    const { flow } = await backend.create({ intent: "FLOW_INTENT_SIGN_IN" });
    expect(await held.get()).toBeNull();

    await backend.advance(flow.name, { startSocial: { provider: "google", returnUri: "https://app.example.com/" } });
    expect(await holding(held)).toEqual(record(flow.name));
  });

  test("a user's own flow is held from its creation", async () => {
    const { open, userBackend, held } = browser(instance);
    await signIn(open());
    const { flow } = await userBackend.create({ intent: "FLOW_INTENT_REAUTHENTICATE" });
    expect(await holding(held)).toEqual(record(flow.name));
  });

  test("a cancelled flow is let go, and one that ends while another is held leaves that one", async () => {
    const { backend, held } = browser(instance);
    const first = await backend.create({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" });
    const second = await backend.create({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" });
    expect(await holding(held)).toEqual(record(second.flow.name));

    expect((await backend.advance(first.flow.name, { cancel: {} })).flow.state).toBe("cancelled");
    expect(await holding(held)).toEqual(record(second.flow.name));
    await backend.advance(second.flow.name, { cancel: {} });
    expect(await held.get()).toBeNull();
  });

  test("a flow the instance says is over is let go", async () => {
    const { backend, held } = browser(instance);
    const { flow } = await backend.create({
      intent: "FLOW_INTENT_SIGN_IN",
      email: "ada@example.com",
      sendEmail: {},
    });
    instance.flows.get(flow.name)!.flow.remainingAttempts = 1;
    expect(await holding(held)).toEqual(record(flow.name));

    await expect(backend.advance(flow.name, { emailCode: "000000" })).rejects.toMatchObject({ reason: "FLOW_FAILED" });
    expect(await held.get()).toBeNull();
    expect(await backend.current!()).toBeNull();
  });

  test("a failure that leaves the flow going keeps it held", async () => {
    const { backend, held } = browser(instance);
    const { flow } = await backend.create({
      intent: "FLOW_INTENT_SIGN_IN",
      email: "ada@example.com",
      sendEmail: {},
    });
    await expect(backend.advance(flow.name, { emailCode: "000000" })).rejects.toMatchObject({
      reason: "CODE_INCORRECT",
    });
    expect(await holding(held)).toEqual(record(flow.name));
  });

  test("a flow that ended is advanced with no token, which the instance refuses", async () => {
    const { backend } = browser(instance);
    const { flow } = await backend.create({ intent: "FLOW_INTENT_SIGN_IN", email: "ada@example.com" });
    await backend.advance(flow.name, { cancel: {} });
    await expect(backend.advance(flow.name, { cancel: {} })).rejects.toMatchObject({ reason: "FLOW_TOKEN_INVALID" });
    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({ name: flow.name, input: { cancel: {} } });
  });

  const unusable: Record<string, (held: { set(value: string): unknown }) => unknown> = {
    "nothing held": () => undefined,
    "a record that expired": (held) => held.set(JSON.stringify({ name: "f", token: "t", expireTime: Date.now() })),
    "a record that is not JSON": (held) => held.set("{not json"),
    "a record with no token": (held) => held.set(JSON.stringify({ name: "f", expireTime: Date.now() + 60_000 })),
  };
  for (const [name, arrange] of Object.entries(unusable)) {
    test(`current answers nothing for ${name}`, async () => {
      const { backend, held } = browser(instance);
      await arrange(held);
      expect(await backend.current!()).toBeNull();
    });
  }

  test("another page of the browser advances the held flow with its token", async () => {
    const first = browser(instance);
    await first.open().send(emailStep, "submit", { email: "ada@example.com" });
    const { backend } = browser(instance, first.held);
    await backend.advance("projects/acme/flows/f1", { emailCode: rightCode });
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ flowToken: "ea_ft_f1" });
  });
});
