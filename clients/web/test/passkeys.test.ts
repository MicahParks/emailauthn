import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { EmailauthnError } from "../src/core/errors.js";
import { emailStep } from "../src/core/flow/email.js";
import { browserPasskeys, passkeyCancelled } from "../src/core/passkeys.js";
import { browser } from "./harness.js";
import { FakeInstance } from "./helpers.js";

const base64url = (bytes: number[]) => Buffer.from(bytes).toString("base64url");
const buffer = (bytes: number[]) => Uint8Array.from(bytes).buffer;
const bytesOf = (value: unknown) => [...new Uint8Array(value as ArrayBuffer)];

const challenge = [0xfb, 0xff, 0xbf, 0x00, 0x10, 0x83];
const credentialId = [0x3e, 0xff, 0x01];
const userId = [0x01, 0x90, 0xa1, 0xbe];

const requestJson = {
  challenge: base64url(challenge),
  timeout: 300_000,
  rpId: "example.com",
  allowCredentials: [{ type: "public-key", id: base64url(credentialId), transports: ["internal"] }],
  userVerification: "preferred",
};

const creationJson = {
  rp: { id: "example.com", name: "Acme" },
  user: { id: base64url(userId), name: "ada@example.com", displayName: "Ada" },
  challenge: base64url(challenge),
  pubKeyCredParams: [{ type: "public-key", alg: -7 }],
  excludeCredentials: [{ type: "public-key", id: base64url(credentialId) }],
  authenticatorSelection: { residentKey: "required" },
  attestation: "none",
};

function assertion(): Credential {
  return {
    id: "Y3JlZA",
    rawId: buffer([0x63, 0x72, 0x65, 0x64]),
    type: "public-key",
    authenticatorAttachment: "platform",
    getClientExtensionResults: () => ({}),
    response: {
      clientDataJSON: buffer([0x7b, 0x7d]),
      authenticatorData: buffer([1, 2, 3]),
      signature: buffer([0xfb, 0xff]),
      userHandle: buffer([0x75]),
    },
  } as unknown as Credential;
}

function attestation(): Credential {
  return {
    id: "bmV3",
    rawId: buffer([0x6e, 0x65, 0x77]),
    type: "public-key",
    authenticatorAttachment: null,
    getClientExtensionResults: () => ({ credProps: { rk: true } }),
    response: {
      clientDataJSON: buffer([0x7b, 0x7d]),
      attestationObject: buffer([0xa3, 0x63]),
      getTransports: () => ["internal", "hybrid"],
    },
  } as unknown as Credential;
}

/** Stubs a browser's WebAuthn: `navigator.credentials` and `PublicKeyCredential`, with `extra` statics on the latter. */
function webauthn(extra: Record<string, unknown> = {}) {
  const get = vi.fn(async (_request: CredentialRequestOptions): Promise<Credential | null> => assertion());
  const create = vi.fn(async (_request: CredentialCreationOptions): Promise<Credential | null> => attestation());
  const available = vi.fn(async () => true);
  vi.stubGlobal("PublicKeyCredential", { isConditionalMediationAvailable: available, ...extra });
  vi.stubGlobal("navigator", { credentials: { get, create } });
  return { get, create, available, passkeys: browserPasskeys()! };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("browserPasskeys", () => {
  test("is null where the browser has no WebAuthn", () => {
    expect(typeof PublicKeyCredential).toBe("undefined");
    expect(browserPasskeys()).toBeNull();
    vi.stubGlobal("PublicKeyCredential", {});
    vi.stubGlobal("navigator", {});
    expect(browserPasskeys()).toBeNull();
  });

  test("hands credentials.get the request options with their base64url fields as bytes", async () => {
    const { get, passkeys } = webauthn();
    await passkeys.get(JSON.stringify(requestJson));
    const { publicKey, ...rest } = get.mock.calls[0]![0];
    expect(rest).toEqual({});
    expect(publicKey).toMatchObject({ timeout: 300_000, rpId: "example.com", userVerification: "preferred" });
    expect(bytesOf(publicKey!.challenge)).toEqual(challenge);
    expect(publicKey!.allowCredentials).toHaveLength(1);
    expect(publicKey!.allowCredentials![0]).toMatchObject({ type: "public-key", transports: ["internal"] });
    expect(bytesOf(publicKey!.allowCredentials![0]!.id)).toEqual(credentialId);
  });

  test("request options with no credentials to allow are an empty list", async () => {
    const { get, passkeys } = webauthn();
    await passkeys.get(JSON.stringify({ challenge: base64url(challenge) }));
    expect(get.mock.calls[0]![0].publicKey!.allowCredentials).toEqual([]);
  });

  test("hands credentials.create the creation options with their base64url fields as bytes", async () => {
    const { create, passkeys } = webauthn();
    await passkeys.create(JSON.stringify(creationJson));
    const { publicKey } = create.mock.calls[0]![0];
    expect(publicKey).toMatchObject({
      rp: creationJson.rp,
      user: { name: "ada@example.com", displayName: "Ada" },
      pubKeyCredParams: creationJson.pubKeyCredParams,
      authenticatorSelection: creationJson.authenticatorSelection,
      attestation: "none",
    });
    expect(bytesOf(publicKey!.challenge)).toEqual(challenge);
    expect(bytesOf(publicKey!.user.id)).toEqual(userId);
    expect(bytesOf(publicKey!.excludeCredentials![0]!.id)).toEqual(credentialId);
  });

  test("uses the browser's own JSON parsers where it has them", async () => {
    const parsedRequest = { challenge: buffer([1]) };
    const parsedCreation = { challenge: buffer([2]) };
    const parseRequestOptionsFromJSON = vi.fn(() => parsedRequest);
    const parseCreationOptionsFromJSON = vi.fn(() => parsedCreation);
    const { get, create, passkeys } = webauthn({ parseRequestOptionsFromJSON, parseCreationOptionsFromJSON });
    await passkeys.get(JSON.stringify(requestJson));
    await passkeys.create(JSON.stringify(creationJson));
    expect(parseRequestOptionsFromJSON).toHaveBeenCalledWith(requestJson);
    expect(parseCreationOptionsFromJSON).toHaveBeenCalledWith(creationJson);
    expect(get.mock.calls[0]![0].publicKey).toBe(parsedRequest);
    expect(create.mock.calls[0]![0].publicKey).toBe(parsedCreation);
  });

  test("answers an assertion as the JSON the server takes, its buffers base64url", async () => {
    const { passkeys } = webauthn();
    expect(JSON.parse(await passkeys.get(JSON.stringify(requestJson)))).toEqual({
      id: "Y3JlZA",
      rawId: "Y3JlZA",
      type: "public-key",
      authenticatorAttachment: "platform",
      clientExtensionResults: {},
      response: { clientDataJSON: "e30", authenticatorData: "AQID", signature: "-_8", userHandle: "dQ" },
    });
  });

  test("answers an attestation as the JSON the server takes, with its transports", async () => {
    const { passkeys } = webauthn();
    expect(JSON.parse(await passkeys.create(JSON.stringify(creationJson)))).toEqual({
      id: "bmV3",
      rawId: "bmV3",
      type: "public-key",
      clientExtensionResults: { credProps: { rk: true } },
      response: { clientDataJSON: "e30", attestationObject: "o2M", transports: ["internal", "hybrid"] },
    });
  });

  test("a credential with its own toJSON is answered as that", async () => {
    const { get, passkeys } = webauthn();
    get.mockResolvedValue({ toJSON: () => ({ id: "own", response: {} }) } as unknown as Credential);
    expect(JSON.parse(await passkeys.get(JSON.stringify(requestJson)))).toEqual({ id: "own", response: {} });
  });

  const failures: Record<string, { thrown: unknown; reason: string; code: string; cancelled: boolean }> = {
    "a dialog the user closed": {
      thrown: new DOMException("not allowed", "NotAllowedError"),
      reason: "PASSKEY_CANCELLED",
      code: "canceled",
      cancelled: true,
    },
    "a ceremony the page aborted": {
      thrown: new DOMException("aborted", "AbortError"),
      reason: "PASSKEY_CANCELLED",
      code: "canceled",
      cancelled: true,
    },
    "a passkey the authenticator already has": {
      thrown: new DOMException("excluded", "InvalidStateError"),
      reason: "PASSKEY_ALREADY_REGISTERED",
      code: "failed_precondition",
      cancelled: false,
    },
    "a page the browser refuses WebAuthn": {
      thrown: new DOMException("insecure", "SecurityError"),
      reason: "PASSKEY_UNAVAILABLE",
      code: "failed_precondition",
      cancelled: false,
    },
    "something thrown that is no error": {
      thrown: "odd",
      reason: "PASSKEY_UNAVAILABLE",
      code: "failed_precondition",
      cancelled: false,
    },
  };
  for (const [name, { thrown, reason, code, cancelled }] of Object.entries(failures)) {
    test(`${name} is ${reason}`, async () => {
      const { get, create, passkeys } = webauthn();
      get.mockRejectedValue(thrown);
      create.mockRejectedValue(thrown);
      for (const ceremony of [
        passkeys.get(JSON.stringify(requestJson)),
        passkeys.create(JSON.stringify(creationJson)),
      ]) {
        const error = await ceremony.then(
          () => null,
          (failure: unknown) => failure,
        );
        expect(error).toBeInstanceOf(EmailauthnError);
        expect(error).toMatchObject({ reason, code, cause: thrown });
        expect(passkeyCancelled(error)).toBe(cancelled);
      }
    });
  }

  test("a ceremony that answers no credential is a dialog the user closed", async () => {
    const { get, passkeys } = webauthn();
    get.mockResolvedValue(null);
    await expect(passkeys.get(JSON.stringify(requestJson))).rejects.toMatchObject({ reason: "PASSKEY_CANCELLED" });
  });

  test("passkeyCancelled is true only for the error the seam throws for a closed dialog", () => {
    expect(passkeyCancelled(new DOMException("not allowed", "NotAllowedError"))).toBe(false);
    expect(passkeyCancelled(new EmailauthnError({ code: "canceled", reason: "PASSKEY_CANCELLED", message: "" }))).toBe(
      true,
    );
  });

  const availability: Record<string, { statics: Record<string, unknown>; autofill: boolean }> = {
    "says so": { statics: { isConditionalMediationAvailable: async () => true }, autofill: true },
    "says not": { statics: { isConditionalMediationAvailable: async () => false }, autofill: false },
    "cannot say": { statics: { isConditionalMediationAvailable: undefined }, autofill: false },
    "fails to say": {
      statics: { isConditionalMediationAvailable: () => Promise.reject(new Error("no")) },
      autofill: false,
    },
  };
  for (const [name, { statics, autofill }] of Object.entries(availability)) {
    test(`offers autofill only where the browser says so: when it ${name}, ${autofill}`, async () => {
      expect(await webauthn(statics).passkeys.autofill()).toBe(autofill);
    });
  }

  test("asks for conditional mediation, with the signal, only for autofill", async () => {
    const { get, passkeys } = webauthn();
    const signal = new AbortController().signal;
    await passkeys.get(JSON.stringify(requestJson), { autofill: true, signal });
    await passkeys.get(JSON.stringify(requestJson));
    expect(get.mock.calls[0]![0]).toMatchObject({ mediation: "conditional", signal });
    expect(get.mock.calls[1]![0]).not.toHaveProperty("mediation");
    expect(get.mock.calls[1]![0]).not.toHaveProperty("signal");
  });
});

describe("the sign-in flow on the browser's WebAuthn", () => {
  let instance: FakeInstance;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
    instance = new FakeInstance();
    instance.enable("passkey");
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  test("waits in the address field's autofill only where the browser offers it", async () => {
    const unavailable = vi.fn(async () => false);
    const { get } = webauthn({ isConditionalMediationAvailable: unavailable });
    browser(instance).open();
    await vi.advanceTimersByTimeAsync(0);
    expect(unavailable).toHaveBeenCalledOnce();
    expect(get).not.toHaveBeenCalled();
    expect(instance.calls).toEqual([]);
  });

  test("waits in the autofill with conditional mediation where the browser offers it, until the flow is disposed", async () => {
    const { get } = webauthn();
    get.mockImplementation(
      (request) =>
        new Promise((_resolve, reject) => {
          request.signal?.addEventListener("abort", () => reject(new DOMException("left", "AbortError")));
        }),
    );
    const flow = browser(instance).open();
    await vi.advanceTimersByTimeAsync(0);
    const request = get.mock.calls[0]![0];
    expect(request).toMatchObject({ mediation: "conditional" });

    flow.dispose();
    await vi.advanceTimersByTimeAsync(0);
    expect(request.signal?.aborted).toBe(true);
    expect(instance.flows.get("projects/acme/flows/f1")?.flow.state).toBe("FLOW_STATE_CANCELLED");
  });

  test("asks for nothing on arrival where the project takes no address, whose field would show the autofill", async () => {
    const { get } = webauthn();
    instance.config.firstFactors = ["AUTH_FACTOR_PASSKEY", "AUTH_FACTOR_SOCIAL"];
    const flow = browser(instance).open();
    await vi.advanceTimersByTimeAsync(0);
    expect(get).not.toHaveBeenCalled();
    expect(instance.calls).toEqual([]);

    get.mockResolvedValue(null);
    await flow.send(emailStep, "passkey");
    expect(get).toHaveBeenCalledOnce();
    expect(get.mock.calls[0]![0]).not.toHaveProperty("mediation");
  });

  test("the passkey button ends the wait in the autofill, which starts again when its dialog is closed", async () => {
    const { get } = webauthn();
    const waits: AbortSignal[] = [];
    get.mockImplementation(
      (request) =>
        new Promise((_resolve, reject) => {
          if (!request.signal) return reject(new DOMException("closed", "NotAllowedError"));
          expect(waits.every((signal) => signal.aborted)).toBe(true);
          waits.push(request.signal);
          request.signal.addEventListener("abort", () => reject(new DOMException("left", "AbortError")));
        }),
    );
    const flow = browser(instance).open();
    await vi.advanceTimersByTimeAsync(0);
    expect(waits).toHaveLength(1);

    const pressed = flow.send(emailStep, "passkey");
    expect(waits[0]!.aborted).toBe(true);
    await pressed;
    await vi.advanceTimersByTimeAsync(0);
    expect(flow.getState()).toMatchObject({ step: "email", busy: null, error: null });
    expect(waits.map((signal) => signal.aborted)).toEqual([true, false]);
    flow.dispose();
  });

  test("the passkey button opens the browser's dialog, never the autofill", async () => {
    const { get } = webauthn({ isConditionalMediationAvailable: async () => false });
    get.mockResolvedValue(null);
    const flow = browser(instance).open();
    await flow.send(emailStep, "passkey");
    expect(get).toHaveBeenCalledOnce();
    expect(get.mock.calls[0]![0]).not.toHaveProperty("mediation");
    expect(flow.getState()).toMatchObject({ step: "email", error: null });
  });
});
