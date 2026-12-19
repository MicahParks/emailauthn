import { passkeyCancelled } from "../passkeys.js";
import type { FlowUpdate, FlowView } from "./backend.js";
import { type Step, type StepContext, type Transition, flowError } from "./machine.js";
import { passkeysUnavailable } from "./passkey.js";
import { emailAfterEnd, onFlow } from "./shared.js";

/** The key of an authenticator app's enrollment, to scan or to type. */
export interface TotpSetup {
  secret: string;
  /** The key as an `otpauth://` URI, for a QR code. */
  uri: string;
}

/**
 * The flow offers a second factor to add: one the project requires before it goes on, or a passkey it
 * suggests. `method` is the one being set up; "" shows the choice.
 */
export interface EnrollData {
  flow: FlowView;
  method: "" | "totp" | "passkey";
  totp: TotpSetup | null;
}

/** Recovery codes, shown once; `update` is what the flow answered beside them, to go on from. */
export interface RecoveryCodesData {
  codes: readonly string[];
  update: FlowUpdate;
}

export function routeEnroll(update: FlowUpdate): Transition | null {
  const { flow } = update;
  if (flow.step !== "enroll") return null;
  return { step: "enroll", data: { flow, method: "", totp: null } satisfies EnrollData };
}

async function beginTotp(context: StepContext<EnrollData>): Promise<Transition> {
  const update = await context.backend.advance(context.data.flow.name, { beginTotpEnrollment: {} });
  const setup = update.extras.totpEnrollment;
  if (!setup?.secret) return context.route(update);
  const data: EnrollData = {
    flow: update.flow,
    method: "totp",
    totp: { secret: setup.secret, uri: setup.otpauthUri ?? "" },
  };
  return { step: "enroll", data };
}

/** Opens the passkey registration when the flow offers one, so the browser's dialog follows the click at once. */
async function prepare(context: StepContext<EnrollData>): Promise<Transition | undefined> {
  const { flow, method } = context.data;
  const factors = flow.enrollment?.factors ?? [];
  if (method !== "") return undefined;
  if (flow.enrollment?.required && factors.length === 1 && factors[0] === "totp") return beginTotp(context);
  if (!factors.includes("passkey") || !context.passkeys || flow.passkeyCreationOptions) return undefined;
  const begun = await context.backend.advance(flow.name, { beginPasskeyRegistration: {} });
  return begun.flow.step === "enroll" ? { step: "enroll", data: { ...context.data, flow: begun.flow } } : undefined;
}

async function addPasskey(context: StepContext<EnrollData>): Promise<Transition | undefined> {
  const { backend, passkeys } = context;
  if (!passkeys) throw passkeysUnavailable();
  let { flow } = context.data;
  if (!flow.passkeyCreationOptions) flow = (await backend.advance(flow.name, { beginPasskeyRegistration: {} })).flow;
  const held: EnrollData = { ...context.data, flow };
  let credential: string;
  try {
    credential = await passkeys.create(flow.passkeyCreationOptions);
  } catch (error) {
    if (passkeyCancelled(error)) return { step: "enroll", data: held };
    throw error;
  }
  try {
    return context.route(await backend.advance(flow.name, { passkeyRegistration: { credential } }));
  } catch (error) {
    const failure = flowError(error);
    return (
      emailAfterEnd(flow.email, failure) ?? {
        step: "enroll",
        data: { ...held, flow: { ...flow, passkeyCreationOptions: "" } },
        error: failure,
      }
    );
  }
}

export const enrollStep = {
  id: "enroll",
  enter: prepare,
  actions: {
    totp: (context: StepContext<EnrollData>): Promise<Transition> =>
      beginTotp(context).catch((error: unknown) => onFlow(context, () => Promise.reject(error))),
    confirm: (context: StepContext<EnrollData>, payload: { code: string }): Promise<Transition> =>
      onFlow(context, () => context.backend.advance(context.data.flow.name, { confirmTotpEnrollment: payload.code })),
    passkey: addPasskey,
    skip: (context: StepContext<EnrollData>): Promise<Transition> =>
      onFlow(context, () => context.backend.advance(context.data.flow.name, { skip: {} })),
    back: (context: StepContext<EnrollData>): Transition => ({
      step: "enroll",
      data: { ...context.data, method: "", totp: null },
    }),
  },
} satisfies Step<"enroll", EnrollData>;

/** Holds the flow until the user has the codes: they are shown once. */
export const recoveryCodesStep = {
  id: "recovery-codes",
  actions: {
    continue: async (context: StepContext<RecoveryCodesData>): Promise<Transition> => {
      const { update } = context.data;
      if (update.completion || update.flow.step !== "done") return context.route(update);
      return onFlow({ ...context, data: update }, () => context.backend.get(update.flow.name));
    },
  },
} satisfies Step<"recovery-codes", RecoveryCodesData>;
