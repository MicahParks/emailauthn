import type { ProjectConfig } from "../../core/config.js";
import type { FlowView } from "../../core/flow/backend.js";
import type { Flow, FlowError, FlowState } from "../../core/flow/machine.js";
import type { Strings } from "../../core/i18n/index.js";
import type { Passkeys } from "../../core/passkeys.js";

/** What a step looks like: built when the flow arrives at the step, then kept in step with its state. */
export interface StepView {
  readonly element: HTMLElement;
  update(state: FlowState): void;
  /** Moves focus to where the user continues: the step's field, or its heading. */
  focus(): void;
  /** True when the state calls for another view of the same step, as when it switches methods. */
  stale?(state: FlowState): boolean;
  destroy?(): void;
}

/** What an element that runs a flow gives a view. */
export interface ViewHost {
  readonly flow: Flow;
  readonly text: Strings;
  readonly locale: string;
  readonly config: ProjectConfig;
  /** The browser's WebAuthn, or null where passkeys cannot be used. */
  readonly passkeys: Passkeys | null;
  /** "Sign in", or "Sign in to Acme" when the product is named. */
  readonly title: string;
  /** True when the element asks for link-only emails. */
  readonly linkOnly: boolean;
  /** False where a flow that is over has nothing to start again, as in the profile's dialog. */
  readonly restartable: boolean;
  /** Where the CAPTCHA widget shows; a view that sends an email places it. */
  readonly captcha: HTMLElement;
  heading(title: string): HTMLHeadingElement;
  /** A failure in the user's words; "" for none. */
  failure(error: FlowError | null): string;
}

export type StepViewFactory = (host: ViewHost, state: FlowState) => StepView;

/** The heading of a step by what its flow is for. */
export function flowTitle(host: ViewHost, flow: FlowView): string {
  if (flow.step === "confirm-email") return host.text.confirmTitle;
  if (flow.intent === "reset-password") return host.text.resetTitle;
  if (flow.intent === "verify-email" || flow.intent === "change-email") return host.text.verifyTitle;
  if (flow.intent === "reauthenticate") return host.text.reauthTitle;
  return host.title;
}

/** True for a flow the signed-in user started: its views name the address plainly and offer no other one. */
export function ownFlow(flow: FlowView): boolean {
  return ["verify-email", "change-email", "reauthenticate", "link-identity"].includes(flow.intent);
}
