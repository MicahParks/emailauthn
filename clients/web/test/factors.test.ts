import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { codeStep, confirmEmailStep, doneStep, emailStep } from "../src/core/flow/email.js";
import { resumeFromUrl } from "../src/core/flow/index.js";
import type { Flow } from "../src/core/flow/machine.js";
import { chooseStep, newPasswordStep, passwordStep } from "../src/core/flow/password.js";
import { socialStep } from "../src/core/flow/social.js";
import { memoryStorage } from "../src/core/storage.js";
import { browser, knownPasskey, passkeyStub } from "./harness.js";
import { FakeInstance, reasonError, rightCode, userName } from "./helpers.js";

const password = "a sturdy secret";
const newPassword = "brand new secret 9";
const returnUri = "https://app.example.com/sign-in";

let instance: FakeInstance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  instance = new FakeInstance();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

async function toPassword(flow: Flow) {
  await flow.send(emailStep, "submit", { email: "ada@example.com" });
  return flow.at(passwordStep)!;
}

async function toReset(flow: Flow) {
  await toPassword(flow);
  await flow.send(passwordStep, "forgot");
  await flow.send(codeStep, "submit", { code: rightCode });
  return flow.at(newPasswordStep)!;
}

describe("a password", () => {
  beforeEach(() => {
    instance.enable("password");
    instance.user.password = password;
  });

  test("the address creates a flow that emails nothing and asks for the password", async () => {
    const at = await toPassword(browser(instance).open());
    expect(instance.requests("CreateFlow")).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", locale: "en", email: "ada@example.com" },
    ]);
    expect(at).toMatchObject({
      flow: { step: "first-factor", factors: ["email-code", "password"], emailChallenge: null },
      sent: null,
    });
  });

  test("the right password signs the page in", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await toPassword(flow);
    await flow.send(passwordStep, "submit", { password });
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { password } },
    ]);
    expect(flow.at(doneStep)?.completion.user.name).toBe(userName);
    expect(session.getState().status).toBe("signed-in");
  });

  test("a wrong password stays on the step with its message", async () => {
    const flow = browser(instance).open();
    const at = await toPassword(flow);
    await flow.send(passwordStep, "submit", { password: "not it at all" });
    expect(flow.getState()).toEqual({
      step: "password",
      data: at,
      busy: null,
      error: expect.objectContaining({ reason: "PASSWORD_INCORRECT", message: "errorPasswordIncorrect" }),
    });
  });

  test("an emailed code instead leads to the code, and back to the password without another email", async () => {
    const flow = browser(instance).open();
    await toPassword(flow);
    await flow.send(passwordStep, "email");
    const sent = flow.at(codeStep)!;
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { sendEmail: { locale: "en" } } },
    ]);
    expect(sent.flow.emailChallenge).toMatchObject({ code: true, codeLength: 6 });

    await flow.send(codeStep, "password");
    expect(flow.at(passwordStep)).toEqual({ flow: sent.flow, sent: { step: "code", data: sent } });
    await flow.send(passwordStep, "email");
    expect(flow.at(codeStep)).toBe(sent);
    expect(instance.requests("AdvanceFlow")).toHaveLength(1);
  });

  test("with a CAPTCHA required, the email asked for from the password carries a token", async () => {
    instance.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    const flow = browser(instance).open({ captcha: async () => "captcha-1" });
    await toPassword(flow);
    expect(instance.requests("CreateFlow")[0]).not.toHaveProperty("captchaToken");
    await flow.send(passwordStep, "email");
    expect(instance.requests("AdvanceFlow")[0]).toMatchObject({ captchaToken: "captcha-1" });
    expect(flow.getState().step).toBe("code");
  });

  test("with a CAPTCHA required, the password carries a token", async () => {
    instance.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    const flow = browser(instance).open({ captcha: async () => "captcha-1" });
    await toPassword(flow);
    await flow.send(passwordStep, "submit", { password });
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { password }, captchaToken: "captcha-1" },
    ]);
    expect(flow.getState().step).toBe("done");
    expect(instance.last.flow.captchaRequired).toBeUndefined();
  });

  test("another address abandons the flow and returns to the one given", async () => {
    const flow = browser(instance).open();
    await toPassword(flow);
    await flow.send(passwordStep, "change");
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({ step: "email", data: { email: "ada@example.com", pending: null } });
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("a forgotten password is reset through an emailed code, and the new one signs in", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await toPassword(flow);
    await flow.send(passwordStep, "forgot");
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { forgotPassword: {} } });
    expect(flow.at(codeStep)?.flow).toMatchObject({ intent: "reset-password", factors: ["email-code"] });

    await flow.send(codeStep, "submit", { code: rightCode });
    expect(flow.at(newPasswordStep)?.flow).toMatchObject({ step: "new-password", passwordChangeReason: "reset" });
    expect(session.getState().status).not.toBe("signed-in");

    await flow.send(newPasswordStep, "submit", { password: newPassword });
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { newPassword } });
    expect(instance.user.password).toBe(newPassword);
    expect(flow.getState().step).toBe("done");
    expect(session.getState().status).toBe("signed-in");
  });

  test("a reset whose email is refused leaves the password to type", async () => {
    instance.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    const captcha = vi
      .fn(async () => "wrong")
      .mockResolvedValueOnce("wrong")
      .mockResolvedValue("right");
    const flow = browser(instance).open({ captcha });
    await toPassword(flow);
    await flow.send(passwordStep, "forgot");
    expect(flow.getState()).toMatchObject({ step: "password", error: { message: "errorCaptcha" } });
    expect(flow.at(passwordStep)?.flow).toMatchObject({ intent: "sign-in" });

    await flow.send(passwordStep, "submit", { password });
    expect(flow.getState().step).toBe("done");
  });

  for (const [change, reason] of [
    ["REQUIRED", "required"],
    ["BREACHED", "breached"],
  ] as const) {
    test(`a password that is ${reason} leads to a new one before the flow ends`, async () => {
      instance.user.passwordChange = change;
      const flow = browser(instance).open();
      await toPassword(flow);
      await flow.send(passwordStep, "submit", { password });
      expect(flow.at(newPasswordStep)?.flow.passwordChangeReason).toBe(reason);

      await flow.send(newPasswordStep, "submit", { password: newPassword });
      expect(flow.getState().step).toBe("done");
      expect(instance.user).toMatchObject({ password: newPassword, passwordChange: "" });
    });
  }

  const refused: Record<string, { password: string; reason: string; message: string }> = {
    "one too short": { password: "short1", reason: "PASSWORD_TOO_WEAK", message: "errorPasswordShort" },
    "one too long": { password: "ab".repeat(65), reason: "PASSWORD_TOO_WEAK", message: "errorPasswordLong" },
    "a common one": { password: "password123", reason: "PASSWORD_TOO_WEAK", message: "errorPasswordCommon" },
    "a repetitive one": { password: "zzzzzzzzzz", reason: "PASSWORD_TOO_WEAK", message: "errorPasswordRepetitive" },
    "one made of the address": {
      password: "ada-lovelace-1815",
      reason: "PASSWORD_TOO_WEAK",
      message: "errorPasswordContext",
    },
    "a breached one": {
      password: "correct horse battery staple",
      reason: "PASSWORD_BREACHED",
      message: "errorPasswordBreached",
    },
  };
  for (const [name, { password: weak, reason, message }] of Object.entries(refused)) {
    test(`${name} is refused as a new password with the message for its rule`, async () => {
      const flow = browser(instance).open();
      const at = await toReset(flow);
      await flow.send(newPasswordStep, "submit", { password: weak });
      expect(flow.getState()).toMatchObject({ step: "new-password", data: at, error: { reason, message } });
      expect(instance.user.password).toBe(password);
    });
  }

  test("a weakness the UI has no message for is shown as a weak password", async () => {
    const flow = browser(instance).open();
    await toReset(flow);
    instance.fail("AdvanceFlow", reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule: "entropy" }));
    await flow.send(newPasswordStep, "submit", { password: newPassword });
    expect(flow.getState()).toMatchObject({ step: "new-password", error: { message: "errorPasswordWeak" } });
  });

  for (const [setting, skippable] of [
    ["optional", true],
    ["required", false],
  ] as const) {
    test(`a new user is asked for a password, which it may skip only when the project makes it ${setting}`, async () => {
      instance.user.password = "";
      instance.userCreated = true;
      instance.passwordAtSignUp = setting;
      const { open, session } = browser(instance);
      const flow = open();
      await toPassword(flow);
      await flow.send(passwordStep, "email");
      await flow.send(codeStep, "submit", { code: rightCode });
      expect(flow.at(newPasswordStep)?.flow).toMatchObject({ passwordChangeReason: "sign-up", skippable });

      await flow.send(newPasswordStep, "skip");
      expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { skip: {} } });
      if (skippable) {
        expect(flow.at(doneStep)?.completion.userCreated).toBe(true);
        expect(session.getState().status).toBe("signed-in");
      } else {
        expect(flow.getState()).toMatchObject({ step: "new-password", error: { reason: "FLOW_STEP_INVALID" } });
        await flow.send(newPasswordStep, "submit", { password: newPassword });
        expect(flow.getState().step).toBe("done");
      }
      expect(instance.user.password).toBe(skippable ? "" : newPassword);
    });
  }
});

describe("the choice of first factors", () => {
  beforeEach(() => {
    instance.config.firstFactors = [];
    instance.enable("passkey", "social");
    instance.redirectUris = [returnUri];
    knownPasskey(instance);
  });

  test("a flow that takes no password and emails nothing offers its factors as buttons", async () => {
    const flow = browser(instance).open({ passkeys: passkeyStub() });
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(instance.requests("CreateFlow")[0]).not.toHaveProperty("sendEmail");
    expect(flow.at(chooseStep)).toMatchObject({
      flow: { factors: ["passkey", "social"], emailChallenge: null },
      sent: null,
    });
  });

  test("a passkey signs in on the flow the address started", async () => {
    const passkeys = passkeyStub();
    const flow = browser(instance).open({ passkeys });
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const { flow: offered } = flow.at(chooseStep)!;
    await flow.send(chooseStep, "passkey");
    expect(passkeys.get).toHaveBeenCalledWith(offered.passkeyRequestOptions);
    expect(instance.requests("CreateFlow")).toHaveLength(1);
    expect(flow.getState().step).toBe("done");
  });

  test("a social provider goes on the flow the address started", async () => {
    const leave = vi.fn();
    const flow = browser(instance).open({ passkeys: passkeyStub(), leave, options: { returnUri } });
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    await flow.send(chooseStep, "social", { provider: "github" });
    expect(instance.requests("CreateFlow")).toHaveLength(1);
    expect(instance.requests("AdvanceFlow")).toEqual([
      {
        name: "projects/acme/flows/f1",
        flowToken: "ea_ft_f1",
        input: { startSocial: { provider: "github", returnUri } },
      },
    ]);
    expect(leave).toHaveBeenCalledOnce();
    expect(flow.at(socialStep)).toEqual({ provider: "github", result: "" });
  });
});

describe("a passkey as the first factor", () => {
  beforeEach(() => {
    instance.enable("passkey");
    knownPasskey(instance);
  });

  test("the email step's passkey signs in on a flow of its own, with no address", async () => {
    const passkeys = passkeyStub();
    const { open, session } = browser(instance);
    const flow = open({ passkeys });
    await flow.send(emailStep, "passkey");

    expect(instance.requests("CreateFlow")).toEqual([
      { intent: "FLOW_INTENT_SIGN_IN", locale: "en", offerEnrollment: true },
    ]);
    const [options, how] = passkeys.get.mock.calls[0]!;
    expect(how).toEqual({});
    expect(instance.requests("AdvanceFlow")).toEqual([
      {
        name: "projects/acme/flows/f1",
        flowToken: "ea_ft_f1",
        input: { passkeyAssertion: await passkeys.get.mock.results[0]!.value },
      },
    ]);
    expect(JSON.parse(options)).toMatchObject({ rpId: "localhost", allowCredentials: [] });
    expect(flow.getState().step).toBe("done");
    expect(session.getState().status).toBe("signed-in");
  });

  test("the sign-in asks for the offer of a passkey only where the browser could take it", async () => {
    await browser(instance).open({ passkeys: passkeyStub() }).send(emailStep, "submit", { email: "ada@example.com" });
    await browser(instance).open({ passkeys: null }).send(emailStep, "submit", { email: "ada@example.com" });
    const [withPasskeys, without] = instance.requests("CreateFlow");
    expect(withPasskeys).toMatchObject({ offerEnrollment: true });
    expect(without).not.toHaveProperty("offerEnrollment");
  });

  test("a passkey picked from the address field's autofill signs in without an action", async () => {
    const passkeys = passkeyStub("credential-1", true);
    const flow = browser(instance).open({ passkeys });
    await vi.advanceTimersByTimeAsync(0);
    expect(passkeys.get).toHaveBeenCalledWith(expect.any(String), {
      autofill: true,
      signal: expect.any(AbortSignal),
    });
    expect(flow.getState().step).toBe("done");
  });

  test("the autofill is aborted when the step is left, and its flow cancelled", async () => {
    const passkeys = passkeyStub("credential-1", true);
    passkeys.get.mockImplementation(
      (_options, how) =>
        new Promise((_resolve, reject) => {
          how?.signal?.addEventListener("abort", () => reject(new DOMException("left", "AbortError")));
        }),
    );
    const flow = browser(instance).open({ passkeys });
    await vi.advanceTimersByTimeAsync(0);
    const signal = passkeys.get.mock.calls[0]![1]!.signal!;
    expect(signal.aborted).toBe(false);

    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    await vi.advanceTimersByTimeAsync(0);
    expect(signal.aborted).toBe(true);
    expect(flow.at(codeStep)?.flow.name).toBe("projects/acme/flows/f2");
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { cancel: {} } },
    ]);
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("the autofill is not armed where the project has no passkeys", async () => {
    instance.config.firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
    const passkeys = passkeyStub("credential-1", true);
    browser(instance).open({ passkeys });
    await vi.advanceTimersByTimeAsync(0);
    expect(passkeys.autofill).not.toHaveBeenCalled();
    expect(instance.calls).toEqual([]);
  });

  test("a refused passkey shows on the email step, and the next try starts a new flow", async () => {
    const passkeys = passkeyStub("credential-unknown");
    const flow = browser(instance).open({ passkeys });
    await flow.send(emailStep, "passkey");
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({
      step: "email",
      busy: null,
      error: { reason: "PASSKEY_INVALID", message: "errorPasskeyInvalid" },
    });
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");

    passkeys.get.mockImplementation(passkeyStub().get);
    await flow.send(emailStep, "passkey");
    expect(instance.requests("CreateFlow")).toHaveLength(2);
    expect(flow.getState()).toMatchObject({ step: "done", error: null });
  });

  test("a ceremony the user closes in the browser is not an error", async () => {
    const get = vi.fn(async () => {
      throw new DOMException("The operation either timed out or was not allowed.", "NotAllowedError");
    });
    vi.stubGlobal("PublicKeyCredential", { isConditionalMediationAvailable: async () => false });
    vi.stubGlobal("navigator", { credentials: { get, create: vi.fn() } });
    const flow = browser(instance).open();
    await flow.send(emailStep, "passkey");
    await vi.advanceTimersByTimeAsync(0);

    expect(get).toHaveBeenCalledOnce();
    expect(flow.getState()).toMatchObject({ step: "email", busy: null, error: null });
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("a browser with no WebAuthn says passkeys are unavailable, before any call", async () => {
    const flow = browser(instance).open({ passkeys: null });
    await flow.send(emailStep, "passkey");
    expect(flow.getState()).toMatchObject({
      step: "email",
      error: { reason: "PASSKEY_UNAVAILABLE", message: "errorPasskeyUnavailable" },
    });
    expect(instance.calls).toEqual([]);
  });
});

describe("a social provider", () => {
  beforeEach(() => {
    instance.enable("social");
    instance.redirectUris = [returnUri];
  });

  /** Leaves for the provider from the email step, and answers the URL it comes back to. */
  async function leaveFor(flow: Flow, leave: ReturnType<typeof vi.fn>): Promise<string> {
    await flow.send(emailStep, "social", { provider: "google" });
    const sentTo = new URL(String(leave.mock.calls[0]![0]));
    const back = new URL(sentTo.searchParams.get("return_uri")!);
    back.searchParams.set("flow_result", sentTo.searchParams.get("flow_result")!);
    return back.href;
  }

  test("starting hands the provider's authorization URL to leave, and holds the flow for the return", async () => {
    const leave = vi.fn();
    const { open, backend } = browser(instance);
    const flow = open({ leave, options: { returnUri } });
    await flow.send(emailStep, "social", { provider: "google" });

    expect(instance.requests("CreateFlow")).toEqual([{ intent: "FLOW_INTENT_SIGN_IN", locale: "en" }]);
    expect(instance.requests("AdvanceFlow")).toEqual([
      {
        name: "projects/acme/flows/f1",
        flowToken: "ea_ft_f1",
        input: { startSocial: { provider: "google", returnUri } },
      },
    ]);
    const sentTo = new URL(String(leave.mock.calls[0]![0]));
    expect(sentTo.origin + sentTo.pathname).toBe(instance.providerUri);
    expect(sentTo.searchParams.get("return_uri")).toBe(returnUri);
    expect(flow.getState()).toMatchObject({ step: "social", data: { provider: "google", result: "" }, error: null });
    expect(await backend.current!()).toBe("projects/acme/flows/f1");
  });

  test("the return resumes the held flow in the page it comes back to, and signs it in", async () => {
    const held = memoryStorage();
    const leave = vi.fn();
    const back = await leaveFor(browser(instance, held).open({ leave, options: { returnUri } }), leave);

    const result = new URL(back).searchParams.get("flow_result")!;
    const resumed = resumeFromUrl(`${back}#top`)!;
    expect(resumed).toEqual({
      transition: { step: "social", data: { provider: "", result } },
      url: `${returnUri}#top`,
    });
    const page = browser(instance, held);
    const flow = page.open({ initial: resumed.transition });
    await vi.advanceTimersByTimeAsync(0);

    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({
      name: "projects/acme/flows/f1",
      flowToken: "ea_ft_f1",
      input: { socialResult: result },
    });
    expect(flow.at(doneStep)?.completion.user.email).toBe("ada@example.com");
    expect(page.session.getState().status).toBe("signed-in");
    expect(instance.user.identities).toMatchObject([{ provider: "google" }]);
    expect(await held.get()).toBeNull();
  });

  test("an address the project confirms by email leads to its code, which finishes the sign-in", async () => {
    instance.social = { email: "grace@example.com", confirm: true, error: "" };
    const held = memoryStorage();
    const leave = vi.fn();
    const back = await leaveFor(browser(instance, held).open({ leave, options: { returnUri } }), leave);
    const flow = browser(instance, held).open({ initial: resumeFromUrl(back)!.transition });
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.at(confirmEmailStep)?.flow).toMatchObject({
      step: "confirm-email",
      email: "grace@example.com",
      pendingSocialProvider: "google",
      emailChallenge: { code: true },
    });

    await flow.send(confirmEmailStep, "submit", { code: rightCode });
    expect(flow.at(doneStep)?.completion.user.email).toBe("grace@example.com");
  });

  test("the provider's refusal ends at the email step with its message", async () => {
    instance.social = { ...instance.social, error: "access_denied" };
    const held = memoryStorage();
    const leave = vi.fn();
    const back = await leaveFor(browser(instance, held).open({ leave, options: { returnUri } }), leave);
    const flow = browser(instance, held).open({ initial: resumeFromUrl(back)!.transition });
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({
      step: "email",
      data: { email: "", pending: null },
      error: { reason: "SOCIAL_PROVIDER_ERROR", message: "errorSocialFailed" },
    });
  });

  test("a return to a browser that holds no flow ends at the email step", async () => {
    const flow = browser(instance).open({ initial: resumeFromUrl(`${returnUri}?flow_result=stray`)!.transition });
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({
      step: "email",
      error: { reason: "FLOW_EXPIRED", message: "errorFlowEnded" },
    });
    expect(instance.calls).toEqual([]);
  });

  test("a start the instance refuses stays on the email step and cancels the flow it created", async () => {
    instance.redirectUris = [];
    const leave = vi.fn();
    const flow = browser(instance).open({ leave, options: { returnUri } });
    await flow.send(emailStep, "social", { provider: "google" });
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({ step: "email", error: { reason: "REDIRECT_URI_NOT_ALLOWED" } });
    expect(leave).not.toHaveBeenCalled();
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("an answer that names no place to go is a failure, not a departure", async () => {
    const leave = vi.fn();
    const { open, backend } = browser(instance);
    const flow = open({
      backend: { ...backend, advance: async (...args) => ({ ...(await backend.advance(...args)), extras: {} }) },
      leave,
      options: { returnUri },
    });
    await flow.send(emailStep, "social", { provider: "google" });
    expect(flow.getState()).toMatchObject({ step: "email", error: { code: "internal" } });
    expect(leave).not.toHaveBeenCalled();
  });
});
