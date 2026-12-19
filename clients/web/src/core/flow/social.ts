import { EmailauthnError } from "../errors.js";
import type { FlowView } from "./backend.js";
import { type Step, type StepContext, type Transition, flowError } from "./machine.js";
import { abandon, emailStart, signInRequest } from "./shared.js";

/** An answer to `start_social` that names no authorization URI to send the page to. */
export function noPlaceToContinue(): EmailauthnError {
  return new EmailauthnError({ code: "internal", message: "the answer named no place to continue" });
}

/** The page is with a social provider, or back from one with the result its return carried. */
export interface SocialData {
  /** The provider's id in the project; "" once back, when the flow knows it. */
  provider: string;
  /** The `flow_result` of the return; "" while the page is on its way out. */
  result: string;
}

/**
 * Sends the page to a social provider: on the flow the step rests on, or on a new one when the user has
 * given no address yet.
 */
export async function startSocial(
  context: StepContext<unknown>,
  provider: string,
  flow?: FlowView,
): Promise<Transition<"social", SocialData>> {
  const name = flow?.name ?? (await context.backend.create(signInRequest(context))).flow.name;
  const { returnUri } = context.options;
  try {
    const update = await context.backend.advance(name, { startSocial: { provider, ...(returnUri && { returnUri }) } });
    const uri = update.extras.authorizationUri;
    if (!uri) throw noPlaceToContinue();
    context.leave(uri);
  } catch (error) {
    if (!flow) abandon(context.backend, name);
    throw error;
  }
  return { step: "social", data: { provider, result: "" } };
}

/** Finishes what a social provider's return carried, on the flow this browser left the page with. */
async function finishReturn(context: StepContext<SocialData>): Promise<Transition | undefined> {
  const { result } = context.data;
  if (!result) return undefined;
  try {
    const flow = await context.backend.current?.();
    if (!flow) {
      throw new EmailauthnError({
        code: "failed_precondition",
        reason: "FLOW_EXPIRED",
        message: "this browser holds no flow for the result",
      });
    }
    return context.route(await context.backend.advance(flow, { socialResult: result }));
  } catch (error) {
    return { ...emailStart(), error: flowError(error) };
  }
}

export const socialStep = {
  id: "social",
  enter: finishReturn,
  actions: { restart: () => emailStart() },
} satisfies Step<"social", SocialData>;
