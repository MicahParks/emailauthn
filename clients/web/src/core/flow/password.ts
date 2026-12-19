import type { FlowUpdate, FlowView } from "./backend.js";
import type { Step, StepContext, Transition } from "./machine.js";
import { presentPasskey } from "./passkey.js";
import { type SentData, abandon, emailInput, emailStart, onFlow, withCaptcha } from "./shared.js";
import { startSocial } from "./social.js";

/**
 * The flow knows the address and waits for a first factor the user picks: the password when the flow
 * takes one, an emailed code or link, a passkey, or a social provider.
 */
export interface FactorData {
  flow: FlowView;
  /** The emailed challenge the user stepped away from, to return to without another email. */
  sent: Transition<"code", SentData> | Transition<"link", SentData> | null;
}

export interface NewPasswordData {
  flow: FlowView;
}

/** The screen for a flow that waits for a first factor it has emailed nothing for, or for a new password. */
export function routePassword(update: FlowUpdate): Transition | null {
  const { flow } = update;
  if (flow.step === "new-password") return { step: "new-password", data: { flow } satisfies NewPasswordData };
  if (flow.step !== "first-factor") return null;
  const data: FactorData = { flow, sent: null };
  return { step: flow.factors.includes("password") ? "password" : "choose", data };
}

function factorActions(step: "password" | "choose") {
  return {
    submit: (context: StepContext<FactorData>, payload: { password: string }): Promise<Transition> =>
      withCaptcha(context, { password: payload.password }),
    email: (context: StepContext<FactorData>): Transition | Promise<Transition> =>
      context.data.sent ?? withCaptcha(context, { sendEmail: emailInput(context.options) }),
    /** Turns the sign-in into a password reset, which emails the address. */
    forgot: (context: StepContext<FactorData>): Promise<Transition> => withCaptcha(context, { forgotPassword: {} }),
    passkey: (context: StepContext<FactorData>) => presentPasskey(context, step),
    social: (context: StepContext<FactorData>, payload: { provider: string }) =>
      startSocial(context, payload.provider, context.data.flow),
    change: (context: StepContext<FactorData>) => {
      abandon(context.backend, context.data.flow.name);
      return emailStart(context.data.flow.email);
    },
  };
}

export const passwordStep = { id: "password", actions: factorActions("password") } satisfies Step<
  "password",
  FactorData
>;

/** A first factor without a password to type: the ways the flow offers, as buttons. */
export const chooseStep = { id: "choose", actions: factorActions("choose") } satisfies Step<"choose", FactorData>;

/** Asks for a new password: after a reset, at sign-up, or because the old one must go. */
export const newPasswordStep = {
  id: "new-password",
  actions: {
    submit: (context: StepContext<NewPasswordData>, payload: { password: string }): Promise<Transition> =>
      onFlow(context, () => context.backend.advance(context.data.flow.name, { newPassword: payload.password })),
    skip: (context: StepContext<NewPasswordData>): Promise<Transition> =>
      onFlow(context, () => context.backend.advance(context.data.flow.name, { skip: {} })),
  },
} satisfies Step<"new-password", NewPasswordData>;
