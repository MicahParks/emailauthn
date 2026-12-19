import { vi } from "vitest";
import { projectConfigFromWire } from "../src/core/config.js";
import { productBackend } from "../src/core/flow/backend.js";
import { type SignInFlowInit, createSignInFlow } from "../src/core/flow/index.js";
import type { Flow, FlowOptions } from "../src/core/flow/machine.js";
import type { Passkeys } from "../src/core/passkeys.js";
import { SessionManager } from "../src/core/session.js";
import { type TokenStorage, memoryStorage } from "../src/core/storage.js";
import { type FakeInstance, Origin, fakeCredential, userName } from "./helpers.js";

/** One browser: its session, the flow token it holds, and a sign-in flow on the instance. */
export function browser(instance: FakeInstance, held: TokenStorage = memoryStorage()) {
  const origin = new Origin();
  const session = new SessionManager({ api: instance.api, storage: origin.storage(), name: "test", env: origin.env() });
  const backend = productBackend(instance.api, session, held);
  const userBackend = productBackend(instance.api, session, held, true);
  const open = ({
    options,
    ...extra
  }: Partial<Omit<SignInFlowInit, "config" | "options">> & { options?: Partial<FlowOptions> } = {}): Flow =>
    createSignInFlow({
      backend,
      config: projectConfigFromWire(instance.config),
      ...extra,
      options: { locale: "en", ...options },
    });
  return { origin, session, backend, userBackend, open, held };
}

/** A browser's WebAuthn that answers every ceremony with the credential `id`, as the fake instance reads one. */
export function passkeyStub(id = "credential-1", autofill = false) {
  return {
    autofill: vi.fn(async () => autofill),
    get: vi.fn(async (options: string, _how?: { autofill?: boolean; signal?: AbortSignal }) =>
      fakeCredential(options, id),
    ),
    create: vi.fn(async (options: string) => fakeCredential(options, id)),
  } satisfies Passkeys;
}

/** Gives the fake's user a passkey whose credential is `id`. */
export function knownPasskey(instance: FakeInstance, id = "credential-1"): void {
  instance.user.passkeys.push({
    name: `${userName}/passkeys/p${instance.user.passkeys.length + 1}`,
    displayName: "Laptop",
    createTime: "2026-12-01T09:00:00Z",
    credentialId: id,
  });
}
