import type { FlowUpdate, FlowView } from "./backend.js";
import type { Step, StepContext, Transition } from "./machine.js";
import { presentPasskey } from "./passkey.js";
import { onFlow, startAgain } from "./shared.js";

export type SecondFactor = "totp" | "recovery-code" | "passkey";

/** The first factor passed and the flow waits for a second one; `method` is the one on screen. */
export interface SecondFactorData {
  flow: FlowView;
  method: SecondFactor;
}

/** The second factors in the order they are offered: the first the flow takes shows first. */
export const secondFactors: readonly SecondFactor[] = ["totp", "passkey", "recovery-code"];

export function routeSecondFactor(update: FlowUpdate): Transition | null {
  const { flow } = update;
  if (flow.step !== "second-factor") return null;
  const method = secondFactors.find((factor) => flow.factors.includes(factor)) ?? "totp";
  return { step: "second-factor", data: { flow, method } satisfies SecondFactorData };
}

export const secondFactorStep = {
  id: "second-factor",
  actions: {
    submit: (context: StepContext<SecondFactorData>, payload: { code: string }): Promise<Transition> => {
      const { flow, method } = context.data;
      const code = payload.code.trim();
      const input = method === "recovery-code" ? { recoveryCode: code } : { totpCode: code };
      return onFlow(context, () => context.backend.advance(flow.name, input));
    },
    passkey: (context: StepContext<SecondFactorData>) => presentPasskey(context, "second-factor"),
    use: (context: StepContext<SecondFactorData>, payload: { method: SecondFactor }): Transition => ({
      step: "second-factor",
      data: { ...context.data, method: payload.method },
    }),
    restart: startAgain,
  },
} satisfies Step<"second-factor", SecondFactorData>;
