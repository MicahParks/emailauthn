import { EmailauthnError } from "../errors.js";
import { passkeyCancelled } from "../passkeys.js";
import type { FlowView } from "./backend.js";
import { type StepContext, type Transition, flowError } from "./machine.js";
import { type EmailData, abandon, emailAfterEnd, signInRequest } from "./shared.js";

export function passkeysUnavailable(): EmailauthnError {
  return new EmailauthnError({
    code: "failed_precondition",
    reason: "PASSKEY_UNAVAILABLE",
    message: "this browser has no WebAuthn",
  });
}

/**
 * Asks for a passkey on a flow that offers one and answers where the flow goes; nothing when the user
 * closed the browser's dialog. A refused passkey spent the flow's challenge, so the step is answered
 * again with the flow's new one.
 */
export async function presentPasskey<Data extends { flow: FlowView }>(
  context: StepContext<Data>,
  step: string,
): Promise<Transition | undefined> {
  const { flow } = context.data;
  if (!context.passkeys) throw passkeysUnavailable();
  let assertion: string;
  try {
    assertion = await context.passkeys.get(flow.passkeyRequestOptions);
  } catch (error) {
    if (passkeyCancelled(error)) return undefined;
    throw error;
  }
  try {
    return context.route(await context.backend.advance(flow.name, { passkeyAssertion: assertion }));
  } catch (error) {
    const failure = flowError(error);
    const back = emailAfterEnd(flow.email, failure);
    if (back) return back;
    const fresh = await context.backend.get(flow.name).catch(() => null);
    if (fresh?.flow.state !== "active") throw error;
    return { step, data: { ...context.data, flow: fresh.flow }, error: failure };
  }
}

/**
 * Signs in with a passkey before any address is given, on a flow of its own whose challenge the passkey
 * signs. With a `signal` it waits in the address field's autofill and says nothing unless a passkey was
 * picked; without one it opens the browser's dialog.
 */
export async function passkeySignIn(
  context: StepContext<EmailData>,
  signal?: AbortSignal,
): Promise<Transition | undefined> {
  const { passkeys, backend } = context;
  if (!passkeys) {
    if (signal) return undefined;
    throw passkeysUnavailable();
  }
  const quiet = <Value>(work: Promise<Value>): Promise<Value | undefined> =>
    signal ? work.catch(() => undefined) : work;
  const created = await quiet(backend.create(signInRequest(context)));
  if (!created) return undefined;
  const { flow } = created;
  const assertion = await passkeys
    .get(flow.passkeyRequestOptions, signal ? { autofill: true, signal } : {})
    .catch((error: unknown) => {
      abandon(backend, flow.name);
      if (signal || passkeyCancelled(error)) return undefined;
      throw error;
    });
  if (assertion === undefined) return undefined;
  try {
    return context.route(await backend.advance(flow.name, { passkeyAssertion: assertion }));
  } catch (error) {
    abandon(backend, flow.name);
    if (signal?.aborted) return undefined;
    // Arriving again arms the autofill with a new challenge.
    return { step: "email", data: context.data, error: flowError(error) };
  }
}
