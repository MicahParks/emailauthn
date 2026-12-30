import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { EmailauthnError } from "../src/core/errors.js";
import { approvalStep, codeStep, confirmApprovalStep, doneStep, emailStep } from "../src/core/flow/email.js";
import { enrollStep, recoveryCodesStep } from "../src/core/flow/enroll.js";
import type { Flow } from "../src/core/flow/machine.js";
import { secondFactorStep } from "../src/core/flow/second.js";
import { browser, knownPasskey, passkeyStub } from "./harness.js";
import {
  FakeInstance,
  fakeCredential,
  reasonError,
  renewedTotpKey,
  rightCode,
  rightTotp,
  totpKey,
  userName,
} from "./helpers.js";

const recoveryCodes = ["1k0m-7q2t-w8zr-4hcx", "1k1m-7q2t-w8zr-4hcx"];

let instance: FakeInstance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
  instance = new FakeInstance();
});

afterEach(() => {
  vi.useRealTimers();
});

/** Proves the first factor with an emailed code, and lets the step it leads to do its own work. */
async function pastEmail(flow: Flow): Promise<void> {
  await flow.send(emailStep, "submit", { email: "ada@example.com" });
  await flow.send(codeStep, "submit", { code: rightCode });
  await vi.advanceTimersByTimeAsync(0);
}

describe("a second factor", () => {
  beforeEach(() => {
    instance.enable("totp");
    instance.user.totp = true;
    instance.user.recoveryCodes = [...recoveryCodes];
  });

  test("the first factor leads to the authenticator app, with recovery codes beside it", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await pastEmail(flow);
    expect(flow.at(secondFactorStep)).toMatchObject({
      flow: { step: "second-factor", factors: ["totp", "recovery-code"] },
      method: "totp",
    });
    expect(session.getState().status).not.toBe("signed-in");
  });

  test("a wrong app code stays with its message; the right one signs the page in", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await pastEmail(flow);
    await flow.send(secondFactorStep, "submit", { code: "000000" });
    expect(flow.getState()).toMatchObject({
      step: "second-factor",
      error: { reason: "TOTP_INCORRECT", message: "errorTotpIncorrect" },
    });

    await flow.send(secondFactorStep, "submit", { code: ` ${rightTotp} ` });
    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({
      name: "projects/acme/flows/f1",
      flowToken: "ea_ft_f1",
      input: { totpCode: rightTotp },
    });
    expect(flow.at(doneStep)?.completion.user.name).toBe(userName);
    expect(session.getState().status).toBe("signed-in");
  });

  test("switching between the methods the step offers calls nothing", async () => {
    const flow = browser(instance).open();
    await pastEmail(flow);
    const before = flow.at(secondFactorStep)!;
    const calls = instance.calls.length;
    await flow.send(secondFactorStep, "use", { method: "recovery-code" });
    expect(flow.at(secondFactorStep)).toEqual({ flow: before.flow, method: "recovery-code" });
    await flow.send(secondFactorStep, "use", { method: "totp" });
    expect(flow.at(secondFactorStep)).toEqual(before);
    expect(instance.calls).toHaveLength(calls);
  });

  test("a wrong recovery code stays with its message; a right one signs in and is spent", async () => {
    const { open, session } = browser(instance);
    const flow = open();
    await pastEmail(flow);
    await flow.send(secondFactorStep, "use", { method: "recovery-code" });
    await flow.send(secondFactorStep, "submit", { code: "0000-0000-0000-0000" });
    expect(flow.getState()).toMatchObject({
      step: "second-factor",
      data: { method: "recovery-code" },
      error: { reason: "RECOVERY_CODE_INCORRECT", message: "errorRecoveryCodeIncorrect" },
    });

    await flow.send(secondFactorStep, "submit", { code: " 1K0M-7Q2T-W8ZR-4HCX\n" });
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { recoveryCode: "1K0M-7Q2T-W8ZR-4HCX" } });
    expect(flow.getState().step).toBe("done");
    expect(session.getState().status).toBe("signed-in");
    expect(instance.user.recoveryCodes).toEqual([recoveryCodes[1]]);
  });

  test("restart abandons the flow and starts again at the address", async () => {
    const flow = browser(instance).open();
    await pastEmail(flow);
    await flow.send(secondFactorStep, "restart");
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({ step: "email", data: { email: "", pending: null }, error: null });
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });
});

describe("a passkey as the second factor", () => {
  beforeEach(() => {
    instance.config.secondFactors = ["AUTH_FACTOR_PASSKEY"];
    instance.config.mfa = "MFA_MODE_OPTIONAL";
    instance.config.passkeys = { enabled: true, rpId: "localhost" };
    knownPasskey(instance);
  });

  test("is the method on screen when it is the one the user has, and signs in", async () => {
    const passkeys = passkeyStub();
    const { open, session } = browser(instance);
    const flow = open({ passkeys });
    await pastEmail(flow);
    const at = flow.at(secondFactorStep)!;
    expect(at).toMatchObject({ flow: { factors: ["passkey"] }, method: "passkey" });
    expect(JSON.parse(at.flow.passkeyRequestOptions)).toMatchObject({
      allowCredentials: [{ type: "public-key", id: "credential-1" }],
    });

    await flow.send(secondFactorStep, "passkey");
    expect(passkeys.get).toHaveBeenCalledWith(at.flow.passkeyRequestOptions);
    expect(flow.getState().step).toBe("done");
    expect(session.getState().status).toBe("signed-in");
  });

  test("a refused passkey stays with its message and the flow's new challenge, which the next try signs", async () => {
    const passkeys = passkeyStub("credential-unknown");
    const flow = browser(instance).open({ passkeys });
    await pastEmail(flow);
    const before = flow.at(secondFactorStep)!.flow.passkeyRequestOptions;
    await flow.send(secondFactorStep, "passkey");
    const after = flow.at(secondFactorStep)!.flow.passkeyRequestOptions;
    expect(flow.getState()).toMatchObject({
      step: "second-factor",
      error: { reason: "PASSKEY_INVALID", message: "errorPasskeyInvalid" },
    });
    expect(after).not.toBe(before);

    passkeys.get.mockImplementation(passkeyStub().get);
    await flow.send(secondFactorStep, "passkey");
    expect(passkeys.get).toHaveBeenLastCalledWith(after);
    expect(flow.getState().step).toBe("done");
  });
});

describe("enrolling a second factor", () => {
  test("a required authenticator app begins at once; a wrong code stays, the right one shows recovery codes", async () => {
    instance.enable("totp");
    instance.config.mfa = "MFA_MODE_REQUIRED";
    const { open, session, origin } = browser(instance);
    const flow = open();
    await pastEmail(flow);
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { beginTotpEnrollment: {} } });
    const setup = flow.at(enrollStep)!;
    expect(setup).toMatchObject({
      flow: { step: "enroll", enrollment: { required: true, factors: ["totp"] } },
      method: "totp",
      totp: { secret: totpKey, uri: expect.stringMatching(/^otpauth:\/\/totp\/Acme:ada%40example\.com\?secret=/) },
    });

    await flow.send(enrollStep, "confirm", { code: "000000" });
    expect(flow.getState()).toMatchObject({
      step: "enroll",
      data: setup,
      error: { reason: "TOTP_INCORRECT", message: "errorTotpIncorrect" },
    });

    await flow.send(enrollStep, "confirm", { code: rightTotp });
    expect(instance.requests("AdvanceFlow").at(-1)).toEqual({
      name: "projects/acme/flows/f1",
      flowToken: "ea_ft_f1",
      input: { confirmTotpEnrollment: rightTotp },
    });
    expect(flow.at(recoveryCodesStep)).toMatchObject({
      codes: instance.user.recoveryCodes,
      update: { flow: { state: "completed", step: "done" }, completion: null, extras: {} },
    });
    expect(instance.user.recoveryCodes).toHaveLength(10);
    expect(session.getState().status).not.toBe("signed-in");
    expect(origin.stored.has("session")).toBe(false);

    await flow.send(recoveryCodesStep, "continue");
    expect(flow.at(doneStep)?.completion.user.name).toBe(userName);
    expect(session.getState().status).toBe("signed-in");
    expect(origin.stored.has("session")).toBe(true);
    expect(instance.requests("GetFlow")).toEqual([]);
  });

  test("a code for a key that expired is refused by that reason, and the app begins again with another key", async () => {
    instance.enable("totp");
    instance.config.mfa = "MFA_MODE_REQUIRED";
    const flow = browser(instance).open();
    await pastEmail(flow);
    instance.enrollmentExpired = true;

    await flow.send(enrollStep, "confirm", { code: rightTotp });
    expect(flow.getState()).toMatchObject({
      step: "enroll",
      data: { method: "totp", totp: { secret: totpKey } },
      error: { reason: "TOTP_ENROLLMENT_EXPIRED", message: "errorTotpSetupExpired" },
    });

    await flow.send(enrollStep, "totp");
    expect(flow.getState()).toMatchObject({
      step: "enroll",
      data: { method: "totp", totp: { secret: renewedTotpKey, uri: expect.stringContaining(renewedTotpKey) } },
      error: null,
    });
    await flow.send(enrollStep, "confirm", { code: rightTotp });
    expect(flow.getState().step).toBe("recovery-codes");
  });

  test("codes saved after the approved flow expired lead back to the address, not to a button that cannot work", async () => {
    instance.config.emailPreset = "EMAIL_PRESET_LINK_ONLY";
    instance.enable("totp");
    instance.config.mfa = "MFA_MODE_REQUIRED";
    const flow = browser(instance).open();
    await flow.send(emailStep, "submit", { email: "ada@example.com" });
    const landing = { step: "landing", data: { token: instance.last.linkToken, failure: null } };
    const phone = browser(instance).open({ initial: landing });
    await vi.advanceTimersByTimeAsync(0);
    await phone.send(approvalStep, "approve");
    await vi.advanceTimersByTimeAsync(3_000);
    await flow.send(confirmApprovalStep, "continue");
    await vi.advanceTimersByTimeAsync(0);
    await flow.send(enrollStep, "confirm", { code: rightTotp });
    expect(flow.at(recoveryCodesStep)?.codes).toHaveLength(10);

    instance.fail("AdvanceFlow", reasonError("FLOW_EXPIRED"));
    await flow.send(recoveryCodesStep, "continue");
    expect(flow.getState()).toMatchObject({
      step: "email",
      data: { email: "ada@example.com" },
      error: { message: "errorFlowEnded" },
    });
  });

  describe("the offer of a passkey", () => {
    beforeEach(() => {
      instance.enable("passkey");
      instance.passkeyPrompt = true;
    });

    test("opens a registration on arrival, so the browser's dialog follows the click", async () => {
      const flow = browser(instance).open({ passkeys: passkeyStub() });
      await pastEmail(flow);
      expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { beginPasskeyRegistration: {} } });
      expect(flow.at(enrollStep)).toMatchObject({
        flow: { enrollment: { required: false, factors: ["passkey"] }, skippable: true },
        method: "",
        totp: null,
      });
      expect(JSON.parse(flow.at(enrollStep)!.flow.passkeyCreationOptions)).toMatchObject({ rp: { id: "localhost" } });
    });

    test("can be skipped, which finishes the sign-in and is remembered", async () => {
      const { open, session } = browser(instance);
      const flow = open({ passkeys: passkeyStub() });
      await pastEmail(flow);
      await flow.send(enrollStep, "skip");
      expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { skip: {} } });
      expect(flow.getState().step).toBe("done");
      expect(session.getState().status).toBe("signed-in");
      expect(instance.user).toMatchObject({ promptDismissed: true, passkeys: [] });
    });

    for (const [outcome, failures] of [
      ["answers", []],
      ["fails", [reasonError("RATE_LIMITED", "resource_exhausted")]],
    ] as const) {
      test(`can be skipped before that registration ${outcome}: the click waits for it and is not lost`, async () => {
        const flow = browser(instance).open({ passkeys: passkeyStub() });
        let clicked: Promise<void> | undefined;
        flow.subscribe(() => {
          if (clicked || flow.getState().busy !== "enter") return;
          instance.fail("AdvanceFlow", ...failures);
          clicked = Promise.resolve().then(() => {
            const skipped = flow.send(enrollStep, "skip");
            expect(flow.getState()).toMatchObject({ step: "enroll", busy: "skip" });
            return skipped;
          });
        });
        await pastEmail(flow);
        await clicked;
        expect(instance.requests("AdvanceFlow").slice(-2)).toMatchObject([
          { input: { beginPasskeyRegistration: {} } },
          { input: { skip: {} } },
        ]);
        expect(flow.getState()).toMatchObject({ step: "done", error: null });
      });
    }

    test("can be taken, which stores the passkey and finishes the sign-in", async () => {
      const passkeys = passkeyStub("new-credential");
      const { open, session } = browser(instance);
      const flow = open({ passkeys });
      await pastEmail(flow);
      const { passkeyCreationOptions } = flow.at(enrollStep)!.flow;
      await flow.send(enrollStep, "passkey");
      expect(passkeys.create).toHaveBeenCalledWith(passkeyCreationOptions);
      expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({
        input: { passkeyRegistration: { credential: await passkeys.create.mock.results[0]!.value } },
      });
      expect(flow.getState().step).toBe("done");
      expect(session.getState().status).toBe("signed-in");
      expect(instance.user.passkeys).toMatchObject([{ credentialId: "new-credential" }]);
    });

    test("a dialog the user closes stays on the offer with no error", async () => {
      const passkeys = passkeyStub();
      passkeys.create.mockRejectedValue(
        new EmailauthnError({ code: "canceled", reason: "PASSKEY_CANCELLED", message: "closed" }),
      );
      const flow = browser(instance).open({ passkeys });
      await pastEmail(flow);
      const offer = flow.at(enrollStep)!;
      await flow.send(enrollStep, "passkey");
      expect(flow.getState()).toEqual({ step: "enroll", data: offer, busy: null, error: null });
      expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { beginPasskeyRegistration: {} } });
    });

    test("a refused registration shows its message, and the next try opens another", async () => {
      const passkeys = passkeyStub("new-credential");
      passkeys.create.mockResolvedValueOnce(fakeCredential(JSON.stringify({ challenge: "stale" }), "new-credential"));
      const flow = browser(instance).open({ passkeys });
      await pastEmail(flow);
      await flow.send(enrollStep, "passkey");
      expect(flow.getState()).toMatchObject({
        step: "enroll",
        data: { flow: { passkeyCreationOptions: "" } },
        error: { reason: "PASSKEY_INVALID", message: "errorPasskeyInvalid" },
      });

      await flow.send(enrollStep, "passkey");
      expect(instance.requests("AdvanceFlow").map((call) => Object.keys(call["input"] ?? {})[0])).toEqual([
        "emailCode",
        "beginPasskeyRegistration",
        "passkeyRegistration",
        "beginPasskeyRegistration",
        "passkeyRegistration",
      ]);
      expect(flow.getState().step).toBe("done");
    });

    test("is not asked for where the browser has no WebAuthn, and the sign-in finishes", async () => {
      const flow = browser(instance).open({ passkeys: null });
      await pastEmail(flow);
      expect(instance.requests("CreateFlow")[0]).not.toHaveProperty("offerEnrollment");
      expect(flow.getState().step).toBe("done");
    });
  });

  function requireChoice(): void {
    instance.enable("totp", "passkey");
    instance.config.secondFactors = [...(instance.config.secondFactors ?? []), "AUTH_FACTOR_PASSKEY"];
    instance.config.mfa = "MFA_MODE_REQUIRED";
  }

  test("a required choice between the app and a passkey can look at either, and a passkey shows recovery codes", async () => {
    requireChoice();
    const passkeys = passkeyStub("new-credential");
    const { open, session } = browser(instance);
    const flow = open({ passkeys });
    await pastEmail(flow);
    const choice = flow.at(enrollStep)!;
    expect(choice).toMatchObject({
      flow: { enrollment: { required: true, factors: ["totp", "passkey"] } },
      method: "",
      totp: null,
    });

    await flow.send(enrollStep, "totp");
    expect(flow.at(enrollStep)).toMatchObject({ method: "totp", totp: { secret: totpKey } });
    await flow.send(enrollStep, "back");
    expect(flow.at(enrollStep)).toMatchObject({ method: "", totp: null });

    await flow.send(enrollStep, "passkey");
    expect(passkeys.create).toHaveBeenCalledWith(choice.flow.passkeyCreationOptions);
    expect(flow.at(recoveryCodesStep)?.codes).toHaveLength(10);
    expect(session.getState().status).not.toBe("signed-in");
    await flow.send(recoveryCodesStep, "continue");
    expect(flow.getState().step).toBe("done");
    expect(session.getState().status).toBe("signed-in");
    expect(instance.user).toMatchObject({ totp: false, passkeys: [{ credentialId: "new-credential" }] });
  });

  test("a required choice in a browser with no WebAuthn opens no registration, and the app still sets up", async () => {
    requireChoice();
    const flow = browser(instance).open({ passkeys: null });
    await pastEmail(flow);
    expect(flow.at(enrollStep)).toMatchObject({ flow: { passkeyCreationOptions: "" }, method: "" });
    expect(instance.requests("AdvanceFlow").at(-1)).toMatchObject({ input: { emailCode: rightCode } });

    await flow.send(enrollStep, "passkey");
    expect(flow.getState()).toMatchObject({
      step: "enroll",
      error: { reason: "PASSKEY_UNAVAILABLE", message: "errorPasskeyUnavailable" },
    });
    await flow.send(enrollStep, "totp");
    await flow.send(enrollStep, "confirm", { code: rightTotp });
    expect(flow.getState().step).toBe("recovery-codes");
  });
});
