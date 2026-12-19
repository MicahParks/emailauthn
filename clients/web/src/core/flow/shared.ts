import type { ProjectConfig } from "../config.js";
import type { CreateFlowRequest, SendEmailInput } from "../wire.js";
import type { Completion, FlowBackend, FlowUpdate, FlowView } from "./backend.js";
import { type FlowError, type FlowOptions, type StepContext, type Transition, endsFlow, flowError } from "./machine.js";

/** The first screen: asks for the address. `pending` is the emailed challenge the user stepped back from. */
export interface EmailData {
  email: string;
  pending: Transition<"code", SentData> | Transition<"link", SentData> | null;
}

/** An email is on its way: the flow waits for its code, or for its link to be opened. */
export interface SentData {
  flow: FlowView;
  /** Epoch milliseconds before which another email is not sent. */
  resendAt: number;
  /** True when this email replaced an earlier one. */
  resent: boolean;
  /** True while the flow may finish away from this page: its link opened in another tab, or approved on another device. */
  watching: boolean;
}

export interface DoneData {
  completion: Completion;
  /** What the finished flow was for, as `FlowView.intent` says it; "" when no flow finished here and the session says it all. */
  intent: string;
}

const presets: Record<NonNullable<FlowOptions["preset"]>, NonNullable<SendEmailInput["preset"]>> = {
  code: "EMAIL_PRESET_CODE_ONLY",
  link: "EMAIL_PRESET_LINK_ONLY",
  "code-and-link": "EMAIL_PRESET_CODE_AND_LINK",
};

export function emailInput(options: FlowOptions): SendEmailInput {
  return {
    locale: options.locale,
    ...(options.preset && { preset: presets[options.preset] }),
    ...(options.redirectUri && { redirectUri: options.redirectUri }),
  };
}

/**
 * A sign-in flow as this UI starts one: it renders the offer to add a passkey, so it asks for the offer
 * where the browser can make one.
 */
export function signInRequest(context: Pick<StepContext<unknown>, "options" | "passkeys">): CreateFlowRequest {
  return {
    intent: "FLOW_INTENT_SIGN_IN",
    locale: context.options.locale,
    ...(context.passkeys && { offerEnrollment: true }),
  };
}

/** Whether the address step asks for an address: a project may take only what needs none, a passkey or a provider. */
export function takesAddress(factors: ProjectConfig["firstFactors"]): boolean {
  return factors.some((factor) => factor === "password" || factor.startsWith("email-"));
}

export function emailStart(email = ""): Transition<"email", EmailData> {
  return { step: "email", data: { email, pending: null } };
}

export function doneTransition(completion: Completion, intent = ""): Transition<"done", DoneData> {
  return { step: "done", data: { completion, intent } };
}

/** Back to the address with the reason, when the failure ended the flow: only a new flow can go on. */
export function emailAfterEnd(email: string, failure: FlowError): Transition<"email", EmailData> | null {
  return endsFlow(failure) ? { ...emailStart(email), error: failure } : null;
}

/** Runs a call on the flow; a flow that ended returns to the address with the reason. */
export async function onFlow(
  context: StepContext<{ flow: FlowView }>,
  call: () => Promise<FlowUpdate>,
): Promise<Transition> {
  try {
    return context.route(await call());
  } catch (error) {
    const back = emailAfterEnd(context.data.flow.email, flowError(error));
    if (!back) throw error;
    return back;
  }
}

/** Advances the flow the step rests on, with a CAPTCHA token when the flow still asks for one. */
export async function withCaptcha(
  context: StepContext<{ flow: FlowView }>,
  input: Parameters<StepContext<unknown>["backend"]["advance"]>[1],
): Promise<Transition> {
  const { flow } = context.data;
  const captchaToken = flow.captchaRequired ? await context.captcha() : undefined;
  return onFlow(context, () => context.backend.advance(flow.name, input, captchaToken));
}

/** Ends a flow the user walked away from, without waiting for the answer. */
export function abandon(backend: FlowBackend, flow: string): void {
  if (flow) void backend.advance(flow, { cancel: {} }).catch(() => undefined);
}

/** Leaves the flow the step rests on and starts again at the address. */
export function startAgain(context: StepContext<{ flow: FlowView }>): Transition<"email", EmailData> {
  abandon(context.backend, context.data.flow.name);
  return emailStart();
}
