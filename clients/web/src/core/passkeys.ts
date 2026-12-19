import { EmailauthnError } from "./errors.js";

/**
 * The browser's WebAuthn as the flow and the profile use it: options and credentials are the JSON text
 * the API carries, so nothing above this module touches a buffer.
 */
export interface Passkeys {
  /** Whether the browser offers passkeys in the autofill of a field marked `autocomplete="webauthn"`. */
  autofill(): Promise<boolean>;
  /** Asks for a passkey; `autofill` waits in a field's autofill instead of opening the browser's dialog. */
  get(options: string, how?: { autofill?: boolean; signal?: AbortSignal }): Promise<string>;
  /** Creates a passkey. */
  create(options: string): Promise<string>;
}

type Json = Record<string, unknown>;

function bytes(text: unknown): ArrayBuffer {
  const padded = String(text).replaceAll("-", "+").replaceAll("_", "/");
  return Uint8Array.from(atob(padded), (char) => char.charCodeAt(0)).buffer;
}

function base64url(buffer: ArrayBuffer | null | undefined): string | undefined {
  if (!buffer) return undefined;
  return btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replaceAll("=", "");
}

function descriptors(list: unknown): Json[] {
  return ((list as Json[] | undefined) ?? []).map((entry) => ({ ...entry, id: bytes(entry["id"]) }));
}

function requestOptions(json: Json): PublicKeyCredentialRequestOptions {
  const parse = PublicKeyCredential.parseRequestOptionsFromJSON;
  if (parse) return parse(json as never);
  return {
    ...json,
    challenge: bytes(json["challenge"]),
    allowCredentials: descriptors(json["allowCredentials"]),
  } as never;
}

function creationOptions(json: Json): PublicKeyCredentialCreationOptions {
  const parse = PublicKeyCredential.parseCreationOptionsFromJSON;
  if (parse) return parse(json as never);
  const user = json["user"] as Json;
  return {
    ...json,
    challenge: bytes(json["challenge"]),
    user: { ...user, id: bytes(user["id"]) },
    excludeCredentials: descriptors(json["excludeCredentials"]),
  } as never;
}

function credentialJson(credential: Credential | null): string {
  if (!credential) throw new DOMException("no credential", "NotAllowedError");
  const key = credential as PublicKeyCredential;
  if (typeof key.toJSON === "function") return JSON.stringify(key.toJSON());
  const response = key.response as AuthenticatorAssertionResponse & AuthenticatorAttestationResponse;
  return JSON.stringify({
    id: key.id,
    rawId: base64url(key.rawId),
    type: key.type,
    authenticatorAttachment: key.authenticatorAttachment ?? undefined,
    clientExtensionResults: key.getClientExtensionResults(),
    response: {
      clientDataJSON: base64url(response.clientDataJSON),
      authenticatorData: base64url(response.authenticatorData),
      signature: base64url(response.signature),
      userHandle: base64url(response.userHandle),
      attestationObject: base64url(response.attestationObject),
      transports: response.getTransports?.(),
    },
  });
}

const reasons: Record<string, string> = {
  NotAllowedError: "PASSKEY_CANCELLED",
  AbortError: "PASSKEY_CANCELLED",
  InvalidStateError: "PASSKEY_ALREADY_REGISTERED",
};

/** A ceremony the browser ended: `PASSKEY_CANCELLED` when the user closed it or the page moved on. */
function ended(error: unknown): EmailauthnError {
  const name = error instanceof Error ? error.name : "";
  return new EmailauthnError({
    code: reasons[name] === "PASSKEY_CANCELLED" ? "canceled" : "failed_precondition",
    reason: reasons[name] ?? "PASSKEY_UNAVAILABLE",
    message: error instanceof Error ? `${name}: ${error.message}` : String(error),
    cause: error,
  });
}

export function passkeyCancelled(error: unknown): boolean {
  return error instanceof EmailauthnError && error.reason === "PASSKEY_CANCELLED";
}

/** The browser's WebAuthn, or null where there is none: an old browser, an insecure page, a server. */
export function browserPasskeys(): Passkeys | null {
  if (typeof PublicKeyCredential === "undefined" || !globalThis.navigator?.credentials) return null;
  const credentials = navigator.credentials;
  const run = async (ceremony: () => Promise<Credential | null>): Promise<string> => {
    try {
      return credentialJson(await ceremony());
    } catch (error) {
      throw ended(error);
    }
  };
  return {
    autofill: async () => (await PublicKeyCredential.isConditionalMediationAvailable?.().catch(() => false)) === true,
    get: (options, how = {}) =>
      run(() =>
        credentials.get({
          publicKey: requestOptions(JSON.parse(options) as Json),
          ...(how.autofill && { mediation: "conditional" as const }),
          ...(how.signal && { signal: how.signal }),
        }),
      ),
    create: (options) => run(() => credentials.create({ publicKey: creationOptions(JSON.parse(options) as Json) })),
  };
}
