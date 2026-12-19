import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { projectConfigFromWire } from "../src/core/config.js";
import { EmailauthnError } from "../src/core/errors.js";
import {
  approvalStep,
  codeStep,
  confirmApprovalStep,
  decidedStep,
  doneStep,
  emailStep,
  landingStep,
  linkStep,
} from "../src/core/flow/email.js";
import { createSignInFlow, resumeFromUrl, stoppedStep } from "../src/core/flow/index.js";
import type { Flow, FlowOptions, Transition } from "../src/core/flow/machine.js";
import { doneTransition, emailStart } from "../src/core/flow/shared.js";
import { memoryStorage } from "../src/core/storage.js";
import { browser } from "./harness.js";
import { FakeInstance, reasonError, rightCode, userName } from "./helpers.js";

const offline = () => new EmailauthnError({ code: "unavailable", message: "offline" });

async function toCode(flow: Flow) {
  await flow.send(emailStep, "submit", { email: "Ada@Example.com" });
  return flow.at(codeStep)!;
}

function landing(token: string): Transition {
  return resumeFromUrl(`https://app.example.com/?token=${token}`)!.transition;
}

let instance: FakeInstance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  instance = new FakeInstance();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("the email step", () => {
  test("starts the flow, with the address it was given", () => {
    expect(browser(instance).open().getState()).toEqual({
      step: "email",
      data: { email: "", pending: null },
      busy: null,
      error: null,
    });
    expect(
      browser(instance)
        .open({ initial: emailStart("ada@example.com") })
        .at(emailStep)?.email,
    ).toBe("ada@example.com");
  });

  test("an address creates a flow that emails at once, and leads to its code", async () => {
    const flow = browser(instance).open({ options: { locale: "de", redirectUri: "https://app.example.com/landing" } });
    const sent = await toCode(flow);

    expect(instance.requests("CreateFlow")).toEqual([
      {
        intent: "FLOW_INTENT_SIGN_IN",
        email: "Ada@Example.com",
        sendEmail: { locale: "de", redirectUri: "https://app.example.com/landing" },
        locale: "de",
      },
    ]);
    expect(sent).toMatchObject({
      flow: {
        name: "projects/acme/flows/f1",
        intent: "sign-in",
        state: "active",
        step: "first-factor",
        email: "ada@example.com",
        factors: ["email-code"],
        emailChallenge: {
          code: true,
          link: false,
          codeLength: 6,
          expireTime: Date.now() + 600_000,
          resendTime: Date.now() + 30_000,
        },
      },
      resendAt: Date.now() + 30_000,
      resent: false,
      watching: false,
    });
  });

  const presets: Record<string, { asks: string; step: string; watching: boolean }> = {
    code: { asks: "EMAIL_PRESET_CODE_ONLY", step: "code", watching: false },
    link: { asks: "EMAIL_PRESET_LINK_ONLY", step: "link", watching: true },
    "code-and-link": { asks: "EMAIL_PRESET_CODE_AND_LINK", step: "code", watching: true },
  };
  for (const [preset, { asks, step, watching }] of Object.entries(presets)) {
    test(`the ${preset} preset asks for ${asks} and waits at the ${step} step`, async () => {
      const flow = browser(instance).open({ options: { preset: preset as FlowOptions["preset"] } });
      await flow.send(emailStep, "submit", { email: "ada@example.com" });
      expect(instance.requests("CreateFlow")[0]).toMatchObject({ sendEmail: { preset: asks } });
      expect(flow.getState()).toMatchObject({ step, data: { watching } });
    });
  }

  test("with no preset of its own it follows what the project's emails carry", async () => {
    instance.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    const flow = browser(instance).open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(instance.requests("CreateFlow")[0]).not.toHaveProperty("sendEmail.preset");
    expect(flow.getState().step).toBe("link");
  });

  for (const email of ["", "   ", "ada", "ada@", "@example.com", "ada@example", "ada @example.com"]) {
    test(`${JSON.stringify(email)} is refused before any call`, async () => {
      const flow = browser(instance).open();
      await flow.send(emailStep, "submit", { email });
      expect(flow.getState()).toMatchObject({
        step: "email",
        error: { reason: "EMAIL_INVALID", message: "errorEmailInvalid" },
      });
      expect(instance.calls).toEqual([]);
    });
  }

  test("a refusal stays on the step with its message, and the next try clears it", async () => {
    instance.fail("CreateFlow", reasonError("EMAIL_NOT_ALLOWED"));
    const flow = browser(instance).open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(flow.getState()).toMatchObject({
      step: "email",
      busy: null,
      error: { reason: "EMAIL_NOT_ALLOWED", message: "errorEmailNotAllowed" },
    });

    const again = flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(flow.getState()).toMatchObject({ busy: "submit", error: null });
    await again;
    expect(flow.getState().step).toBe("code");
  });

  test("a second submit while one is in flight is ignored", async () => {
    const flow = browser(instance).open();
    const first = flow.send(emailStep, "submit", { email: "ada@example.com" });
    await flow.send(emailStep, "submit", { email: "grace@example.com" });
    await first;
    expect(instance.requests("CreateFlow")).toHaveLength(1);
    expect(flow.at(codeStep)?.flow.email).toBe("ada@example.com");
  });

  test("a project that requires a CAPTCHA gets a token with the flow, and none after it passed", async () => {
    instance.config.captcha = { provider: "CAPTCHA_PROVIDER_TURNSTILE", siteKey: "site-key" };
    let passes = 0;
    const flow = browser(instance).open({ captcha: async () => `captcha-${++passes}` });
    await toCode(flow);
    vi.advanceTimersByTime(30_000);
    await flow.send(codeStep, "resend");

    expect(instance.requests("CreateFlow")[0]).toMatchObject({ captchaToken: "captcha-1" });
    expect(instance.requests("AdvanceFlow")[0]).not.toHaveProperty("captchaToken");
    expect(passes).toBe(1);
    expect(flow.at(codeStep)?.resent).toBe(true);
  });

  test("no CAPTCHA is asked for when the project requires none", async () => {
    const captcha = vi.fn(async () => "unused");
    const flow = browser(instance).open({ captcha });
    await toCode(flow);
    expect(captcha).not.toHaveBeenCalled();
    expect(instance.requests("CreateFlow")[0]).not.toHaveProperty("captchaToken");
  });

  test("a project with no method this version renders stops at once", () => {
    instance.config.firstFactors = ["AUTH_FACTOR_FUTURE"];
    expect(browser(instance).open().getState().step).toBe("stopped");
  });
});

describe("the code step", () => {
  test("a wrong code stays with its message; the right one finishes and signs the page in", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await toCode(flow);
    await flow.send(codeStep, "submit", { code: "000000" });
    expect(flow.getState()).toMatchObject({
      step: "code",
      error: { reason: "CODE_INCORRECT", message: "errorCodeIncorrect" },
    });

    instance.userCreated = true;
    await flow.send(codeStep, "submit", { code: rightCode });
    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({
      name: "projects/acme/flows/f1",
      flowToken: "ea_ft_f1",
      input: { emailCode: rightCode },
    });
    expect(flow.at(doneStep)).toMatchObject({
      completion: { user: { name: userName, email: "ada@example.com", emailVerified: true }, userCreated: true },
    });
    expect(session.getState()).toMatchObject({
      status: "signed-in",
      user: { name: userName, claims: { plan: "pro" } },
    });
  });

  test("the code that fails the flow returns to the address, which starts a new flow", async () => {
    const flow = browser(instance).open();
    await toCode(flow);
    instance.last.flow.remainingAttempts = 1;
    await flow.send(codeStep, "submit", { code: "000000" });

    expect(flow.getState()).toMatchObject({
      step: "email",
      data: { email: "ada@example.com", pending: null },
      error: { reason: "FLOW_FAILED", message: "errorFlowEnded" },
    });
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    expect(flow.at(codeStep)?.flow.name).toBe("projects/acme/flows/f2");
  });

  test("resend waits for the server's resend time, then replaces the email", async () => {
    const flow = browser(instance).open();
    await toCode(flow);
    await flow.send(codeStep, "resend");
    vi.advanceTimersByTime(29_999);
    await flow.send(codeStep, "resend");
    expect(instance.requests("AdvanceFlow")).toEqual([]);

    vi.advanceTimersByTime(1);
    await flow.send(codeStep, "resend");
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { sendEmail: { locale: "en" } } },
    ]);
    expect(flow.at(codeStep)).toMatchObject({ resent: true, resendAt: Date.now() + 30_000 });
  });

  test("a failed resend keeps the email that was sent", async () => {
    const flow = browser(instance).open();
    const sent = await toCode(flow);
    vi.advanceTimersByTime(30_000);
    instance.fail("AdvanceFlow", reasonError("EMAIL_SEND_FAILED", "unavailable"));
    await flow.send(codeStep, "resend");
    expect(flow.getState()).toMatchObject({ step: "code", data: sent, error: { message: "errorEmailSend" } });
  });

  test("another address goes back to the email step, which can return to the same code", async () => {
    const flow = browser(instance).open();
    const sent = await toCode(flow);
    await flow.send(codeStep, "change");
    expect(flow.at(emailStep)).toEqual({ email: "ada@example.com", pending: { step: "code", data: sent } });
    await flow.send(emailStep, "back");
    expect(flow.at(codeStep)).toBe(sent);
    expect(instance.calls.map((call) => call.method)).toEqual(["CreateFlow"]);
  });

  test("a new address starts a new flow and cancels the one left behind", async () => {
    const flow = browser(instance).open();
    await toCode(flow);
    await flow.send(codeStep, "change");
    await flow.send(emailStep, "submit", { email: "grace@example.com" });
    await vi.advanceTimersByTimeAsync(0);

    expect(flow.at(codeStep)?.flow).toMatchObject({ name: "projects/acme/flows/f2", email: "grace@example.com" });
    expect(instance.requests("AdvanceFlow")).toEqual([
      { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", input: { cancel: {} } },
    ]);
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("back does nothing with no email to return to, and an action for another step is ignored", async () => {
    const flow = browser(instance).open();
    await flow.send(emailStep, "back");
    await flow.send(codeStep, "submit", { code: rightCode });
    expect(flow.getState()).toMatchObject({ step: "email", busy: null, error: null });
    expect(instance.calls).toEqual([]);
  });
});

describe("what comes after the first factor", () => {
  test("a step no method renders stops the flow, and says which", async () => {
    instance.futureStep = "required";
    const flow = browser(instance).open();
    await toCode(flow);
    await flow.send(codeStep, "submit", { code: rightCode });
    expect(flow.at(stoppedStep)?.flow).toMatchObject({ step: "future", factors: [] });

    await flow.send(stoppedStep, "restart");
    expect(flow.getState().step).toBe("email");
  });

  test("a step no method renders that may be skipped is declined, and the flow finishes", async () => {
    instance.futureStep = "skippable";
    const flow = browser(instance).open();
    await toCode(flow);
    await flow.send(codeStep, "submit", { code: rightCode });
    await vi.advanceTimersByTimeAsync(0);
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { skip: {} } });
    expect(flow.getState().step).toBe("done");
  });
});

describe("a magic link", () => {
  beforeEach(() => {
    instance.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
  });

  test("a URL with a token resumes at the landing, and the token leaves the URL", () => {
    expect(resumeFromUrl("https://app.example.com/landing?next=%2Fbilling&token=abc#top")).toEqual({
      transition: { step: "landing", data: { token: "abc", failure: null } },
      url: "https://app.example.com/landing?next=%2Fbilling#top",
    });
    expect(resumeFromUrl("https://app.example.com/landing?next=%2Fbilling")).toBeNull();
  });

  test("opened in the browser that asked, in another tab, it finishes there with the held flow token", async () => {
    const held = memoryStorage();
    const asking = browser(instance, held).open();
    await asking.send(emailStep, "submit", { email: "ada@example.com" });
    const { linkToken } = instance.last;

    const tab = browser(instance, held);
    const landed = tab.open({ initial: landing(linkToken) });
    expect(landed.getState()).toMatchObject({ step: "landing", busy: "enter" });
    await vi.advanceTimersByTimeAsync(0);

    expect(instance.requests("VerifyEmailLink")).toEqual([{ linkToken, flowToken: "ea_ft_f1" }]);
    expect(landed.getState().step).toBe("done");
    expect(tab.session.getState().status).toBe("signed-in");
    expect(await held.get()).toBeNull();
  });

  test("the tab that asked stops watching once another tab took the result", async () => {
    const held = memoryStorage();
    const asking = browser(instance, held).open();
    await asking.send(emailStep, "submit", { email: "ada@example.com" });
    browser(instance, held).open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(3_000);

    expect(asking.at(linkStep)).toMatchObject({ watching: false });
    const calls = instance.calls.length;
    await vi.advanceTimersByTimeAsync(30_000);
    expect(instance.calls).toHaveLength(calls);
  });

  test("opened in another browser it asks for approval; the browser that asked confirms, then collects the session", async () => {
    const asking = browser(instance);
    const flow = asking.open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const { linkToken } = instance.last;

    const phone = browser(instance);
    const opened = phone.open({ initial: landing(linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    expect(opened.at(approvalStep)).toMatchObject({
      token: linkToken,
      approval: {
        intent: "sign-in",
        ipAddress: "203.0.113.7",
        approvable: true,
        createTime: Date.parse("2026-12-12T12:00:00Z"),
      },
    });
    expect(instance.requests("VerifyEmailLink")).toEqual([{ linkToken }]);

    await opened.send(approvalStep, "approve");
    expect(opened.at(decidedStep)).toEqual({ decision: "approve" });
    expect(instance.requests("VerifyEmailLink").at(-1)).toEqual({ linkToken, decision: "LINK_DECISION_APPROVE" });
    expect(phone.session.getState().status).not.toBe("signed-in");

    await vi.advanceTimersByTimeAsync(3_000);
    expect(flow.at(confirmApprovalStep)).toMatchObject({ flow: { email: "ada@example.com" } });
    expect(instance.requests("AdvanceFlow")).toEqual([]);
    expect(asking.session.getState().status).not.toBe("signed-in");
    const calls = instance.calls.length;
    await vi.advanceTimersByTimeAsync(30_000);
    expect(instance.calls).toHaveLength(calls);

    instance.fail("AdvanceFlow", offline());
    await flow.send(confirmApprovalStep, "continue");
    expect(flow.getState()).toMatchObject({ step: "confirm-approval", error: { message: "errorNetwork" } });

    await flow.send(confirmApprovalStep, "continue");
    expect(instance.calls.slice(-2)).toEqual([
      { method: "GetFlow", request: { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1" } },
      {
        method: "AdvanceFlow",
        request: { name: "projects/acme/flows/f1", flowToken: "ea_ft_f1", collect: { confirmed: true } },
      },
    ]);
    expect(flow.getState().step).toBe("done");
    expect(asking.session.getState().status).toBe("signed-in");
  });

  test("approved elsewhere with a step left, the question comes before the step, once", async () => {
    instance.futureStep = "skippable";
    const asking = browser(instance);
    const flow = asking.open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const opened = browser(instance).open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    await opened.send(approvalStep, "approve");

    await vi.advanceTimersByTimeAsync(3_000);
    expect(flow.getState().step).toBe("confirm-approval");
    expect(instance.requests("AdvanceFlow")).toEqual([]);

    await flow.send(confirmApprovalStep, "continue");
    await vi.advanceTimersByTimeAsync(0);
    expect(instance.requests("AdvanceFlow")).toMatchObject([{ input: { skip: {} } }, { collect: { confirmed: true } }]);
    expect(flow.getState().step).toBe("done");
    expect(asking.session.getState().status).toBe("signed-in");
  });

  for (const [reason, message, step] of [
    ["FLOW_EXPIRED", "errorFlowEnded", "email"],
    ["SESSION_REVOKED", "errorFlowEnded", "email"],
    ["USER_BLOCKED", "errorUserBlocked", "confirm-approval"],
  ] as const) {
    test(`approved elsewhere and collected too late, with ${reason}, it says so at the ${step} step`, async () => {
      const held = memoryStorage();
      const asking = browser(instance, held);
      const flow = asking.open();
      await flow.send(emailStep, "submit", { email: "ada@example.com" });
      const opened = browser(instance).open({ initial: landing(instance.last.linkToken) });
      await vi.advanceTimersByTimeAsync(0);
      await opened.send(approvalStep, "approve");
      await vi.advanceTimersByTimeAsync(3_000);

      instance.fail("AdvanceFlow", reasonError(reason));
      await flow.send(confirmApprovalStep, "continue");
      expect(flow.getState()).toMatchObject({ step, busy: null, error: { reason, message } });
      expect((await held.get()) === null).toBe(step === "email");
      expect(asking.session.getState().status).not.toBe("signed-in");
    });
  }

  test("a person who is not the approved address starts again, signed in as nobody", async () => {
    const held = memoryStorage();
    const asking = browser(instance, held);
    const flow = asking.open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const opened = browser(instance).open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    await opened.send(approvalStep, "approve");
    await vi.advanceTimersByTimeAsync(3_000);

    await flow.send(confirmApprovalStep, "restart");
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({ step: "email", data: { email: "" } });
    expect(asking.session.getState().status).not.toBe("signed-in");
    expect(await held.get()).toBeNull();
  });

  test("denied, the browser that asked is told the attempt ended", async () => {
    const flow = browser(instance).open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const opened = browser(instance).open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    await opened.send(approvalStep, "deny");
    expect(opened.at(decidedStep)).toEqual({ decision: "deny" });

    await vi.advanceTimersByTimeAsync(3_000);
    expect(flow.getState()).toMatchObject({
      step: "email",
      data: { email: "ada@example.com" },
      error: { message: "errorFlowEnded" },
    });
  });

  test("a flow that completes only where it started cannot be approved elsewhere", async () => {
    const flow = browser(instance).open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    instance.last.flow.intent = "FLOW_INTENT_VERIFY_EMAIL";
    const opened = browser(instance).open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    expect(opened.at(approvalStep)?.approval.approvable).toBe(false);

    await opened.send(approvalStep, "approve");
    expect(opened.getState().step).toBe("approval");
    expect(instance.requests("VerifyEmailLink")).toHaveLength(1);
  });

  test("watching waits while the page is hidden and while an action runs, and survives a failed read", async () => {
    let hidden = true;
    const { backend } = browser(instance);
    const flow = createSignInFlow({
      backend,
      config: projectConfigFromWire(instance.config),
      options: { locale: "en" },
      paused: () => hidden,
    });
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    await vi.advanceTimersByTimeAsync(9_000);
    expect(instance.requests("GetFlow")).toEqual([]);

    hidden = false;
    instance.fail("GetFlow", offline());
    await vi.advanceTimersByTimeAsync(6_000);
    expect(instance.requests("GetFlow")).toHaveLength(2);
    expect(flow.getState()).toMatchObject({ step: "link", error: null });

    flow.dispose();
    await vi.advanceTimersByTimeAsync(30_000);
    expect(instance.requests("GetFlow")).toHaveLength(2);
  });

  const dead: Record<string, { arrange: (instance: FakeInstance) => string; failure: string }> = {
    "a token no flow has": { arrange: () => "mistyped", failure: "invalid" },
    "a link whose flow expired": {
      arrange: (fake) => {
        fake.last.flow.state = "FLOW_STATE_EXPIRED";
        return fake.last.linkToken;
      },
      failure: "expired",
    },
    "a link whose flow finished": {
      arrange: (fake) => {
        const token = fake.last.linkToken;
        fake.last.flow.state = "FLOW_STATE_COMPLETED";
        return token;
      },
      failure: "used",
    },
  };
  for (const [name, { arrange, failure }] of Object.entries(dead)) {
    test(`${name} is the ${failure} link state, not an error`, async () => {
      const { open } = browser(instance);
      await open().send(emailStep, "submit", { email: "ada@example.com" });
      const flow = open({ initial: landing(arrange(instance)) });
      await vi.advanceTimersByTimeAsync(0);
      expect(flow.getState()).toMatchObject({ step: "landing", data: { failure }, busy: null, error: null });

      await flow.send(landingStep, "restart");
      expect(flow.getState()).toMatchObject({ step: "email", data: { email: "" } });
    });
  }

  test("any other failure shows on the step, and retry verifies the token again", async () => {
    const held = memoryStorage();
    const { open } = browser(instance, held);
    await open().send(emailStep, "submit", { email: "ada@example.com" });
    instance.fail("VerifyEmailLink", offline());
    const flow = open({ initial: landing(instance.last.linkToken) });
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({
      step: "landing",
      data: { failure: null },
      error: { message: "errorNetwork" },
    });

    await flow.send(landingStep, "retry");
    expect(flow.getState().step).toBe("done");
  });

  test("a token is verified once however many ask", async () => {
    const held = memoryStorage();
    const { open, backend } = browser(instance, held);
    await open().send(emailStep, "submit", { email: "ada@example.com" });
    const { linkToken } = instance.last;
    const [first, second] = await Promise.all([backend.verifyLink(linkToken), backend.verifyLink(linkToken)]);
    expect(first).toBe(second);
    expect(instance.requests("VerifyEmailLink")).toHaveLength(1);
  });
});

describe("the flow from outside", () => {
  const completion = {
    user: { name: userName, id: "u", email: "ada@example.com", emailVerified: true, claims: {} },
    userCreated: false,
  };

  test("go moves it, and work that finishes afterwards is dropped", async () => {
    const flow = browser(instance).open();
    const sending = flow.send(emailStep, "submit", { email: "ada@example.com" });
    flow.go(doneTransition(completion));
    await sending;
    expect(flow.getState()).toEqual({ step: "done", data: { completion, intent: "" }, busy: null, error: null });
  });

  test("go refuses a step the flow does not have", () => {
    expect(() => browser(instance).open().go({ step: "nowhere", data: {} })).toThrow('no step "nowhere"');
  });
});

describe("productBackend", () => {
  test("reads the project's config", async () => {
    instance.config = {
      ...instance.config,
      productName: "Acme",
      captcha: { provider: "CAPTCHA_PROVIDER_HCAPTCHA", siteKey: "k" },
    };
    expect(await browser(instance).backend.config()).toMatchObject({
      firstFactors: ["email-code"],
      emailPreset: "code",
      captcha: { provider: "hcaptcha", siteKey: "k" },
      branding: { productName: "Acme" },
    });
  });

  test("a result with no tokens changes no session", async () => {
    const { userBackend, session, open } = browser(instance);
    const flow = open();
    await toCode(flow);
    await flow.send(codeStep, "submit", { code: rightCode });
    const before = session.getState();
    const created = await userBackend.create({ intent: "FLOW_INTENT_VERIFY_EMAIL", email: "new@example.com" });
    const update = await userBackend.advance(created.flow.name, { emailCode: rightCode });
    expect(update.completion).toEqual({
      user: {
        name: userName,
        id: "0190a1be-0000-7000-8000-000000000001",
        email: "ada@example.com",
        emailVerified: true,
        claims: {},
      },
      userCreated: false,
    });
    expect(session.getState()).toBe(before);
  });

  test("a flow this backend does not hold is advanced with no token, which the instance refuses", async () => {
    const { backend } = browser(instance);
    await expect(backend.advance("projects/acme/flows/unknown", { cancel: {} })).rejects.toMatchObject({
      reason: "FLOW_TOKEN_INVALID",
    });
    expect(instance.requests("AdvanceFlow")).toEqual([{ name: "projects/acme/flows/unknown", input: { cancel: {} } }]);
  });

  test("a held flow that expired is not offered to a link", async () => {
    const held = memoryStorage();
    const { open, backend } = browser(instance, held);
    await open().send(emailStep, "submit", { email: "ada@example.com" });
    vi.advanceTimersByTime(30 * 60_000);
    instance.last.flow.emailChallenge = { preset: "EMAIL_PRESET_LINK_ONLY" };
    await backend.verifyLink(instance.last.linkToken);
    expect(instance.requests("VerifyEmailLink")).toEqual([{ linkToken: instance.last.linkToken }]);
  });
});
