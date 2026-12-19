import { EmailauthnError } from "../errors.js";
import { browserPasskeys } from "../passkeys.js";
import type { FlowUpdate, FlowView } from "./backend.js";
import {
  type ConfirmApprovalData,
  type LandingData,
  approvalStep,
  codeStep,
  confirmApprovalStep,
  confirmEmailStep,
  decidedStep,
  doneStep,
  emailStep,
  landingStep,
  linkStep,
  routeEmail,
} from "./email.js";
import { type RecoveryCodesData, enrollStep, recoveryCodesStep, routeEnroll } from "./enroll.js";
import { Flow, type FlowInit, type Step, type StepContext, type Transition, flowError } from "./machine.js";
import { chooseStep, newPasswordStep, passwordStep, routePassword } from "./password.js";
import { routeSecondFactor, secondFactorStep } from "./second.js";
import { doneTransition, emailStart } from "./shared.js";
import { type SocialData, socialStep } from "./social.js";

/**
 * One part of signing in, as one module: the steps it adds to the flow, which of them shows what the
 * server waits for, and how it picks a flow back up from the page's URL after the user left the page to
 * prove something (a magic link, a social provider).
 */
export interface Method {
  readonly id: string;
  readonly steps: readonly Step<string, never>[];
  /** The step for what the server answered, or null when the answer is another method's. */
  readonly route: (update: FlowUpdate, now: () => number) => Transition | null;
  /** The step a URL resumes at, and the query parameters it spent. */
  readonly resume?: (query: URLSearchParams) => { transition: Transition; spent: readonly string[] } | null;
}

export const emailMethod: Method = {
  id: "email",
  steps: [emailStep, codeStep, linkStep, confirmEmailStep, landingStep, approvalStep, confirmApprovalStep, decidedStep],
  route: routeEmail,
  resume: (query) => {
    const token = query.get("token");
    if (!token) return null;
    return { transition: { step: "landing", data: { token, failure: null } satisfies LandingData }, spent: ["token"] };
  },
};

export const passwordMethod: Method = {
  id: "password",
  steps: [passwordStep, chooseStep, newPasswordStep],
  route: routePassword,
};

export const secondFactorMethod: Method = {
  id: "second-factor",
  steps: [secondFactorStep],
  route: routeSecondFactor,
};

export const enrollMethod: Method = {
  id: "enroll",
  steps: [enrollStep, recoveryCodesStep],
  route: routeEnroll,
};

export const socialMethod: Method = {
  id: "social",
  steps: [socialStep],
  route: () => null,
  resume: (query) => {
    const result = query.get("flow_result");
    if (!result) return null;
    const data: SocialData = { provider: "", result };
    return { transition: { step: "social", data }, spent: ["flow_result"] };
  },
};

/** Every method this version renders, in the order they claim what the server answered. */
const methods: readonly Method[] = [emailMethod, passwordMethod, secondFactorMethod, enrollMethod, socialMethod];

/** The first factors a sign-in can start from at the address step. */
const startable: readonly string[] = ["email-code", "email-link", "password", "passkey", "social"];

/** The flow waits for something no method of this version shows. */
export interface StoppedData {
  flow: FlowView;
}

/** Declines what may be skipped, and otherwise says the page cannot go on. */
export const stoppedStep = {
  id: "stopped",
  enter: async (context: StepContext<StoppedData>): Promise<Transition | undefined> => {
    const { flow } = context.data;
    if (!flow.skippable || !flow.name) return undefined;
    return context.route(await context.backend.advance(flow.name, { skip: {} }));
  },
  actions: { restart: () => emailStart() },
} satisfies Step<"stopped", StoppedData>;

export interface Resumed {
  transition: Transition;
  /** The URL without the parameters the flow spent, for `history.replaceState`. */
  url: string;
}

/** The step a page's URL resumes a flow at; `except` names query parameters to leave for someone else. */
export function resumeFromUrl(href: string, except: readonly string[] = []): Resumed | null {
  const url = new URL(href);
  for (const name of except) url.searchParams.delete(name);
  for (const method of methods) {
    const resumed = method.resume?.(url.searchParams);
    if (!resumed) continue;
    const rest = new URL(href);
    for (const name of resumed.spent) rest.searchParams.delete(name);
    return { transition: resumed.transition, url: rest.href };
  }
  return null;
}

/** The step that shows what a flow answered: an approval to confirm first, then recovery codes, then the end, then what it waits for. */
export function routeSignIn(update: FlowUpdate, now: () => number = Date.now): Transition {
  const { flow } = update;
  if (flow.confirmApproval) return { step: "confirm-approval", data: { flow } satisfies ConfirmApprovalData };
  const codes = update.extras.recoveryCodes;
  if (codes?.length) {
    const data: RecoveryCodesData = { codes, update: { ...update, extras: {} } };
    return { step: "recovery-codes", data };
  }
  if (update.completion) return doneTransition(update.completion, flow.intent);
  if (flow.state !== "active") {
    const ended = new EmailauthnError({
      code: "failed_precondition",
      reason: `FLOW_${flow.state.toUpperCase()}`,
      message: `the flow is ${flow.state}`,
    });
    return { ...emailStart(flow.email), error: flowError(ended) };
  }
  for (const method of methods) {
    const next = method.route(update, now);
    if (next) return next;
  }
  return { step: "stopped", data: { flow } satisfies StoppedData };
}

export type SignInFlowInit = Omit<FlowInit, "steps" | "initial" | "route"> & {
  initial?: Transition | undefined;
  /** A flow already under way to go on from, in place of `initial`: one the user started for itself. */
  update?: FlowUpdate | undefined;
};

/** The sign-in flow for what the project enables, starting at the address unless told otherwise. */
export function createSignInFlow(init: SignInFlowInit): Flow {
  const now = init.now ?? Date.now;
  const stopped: Transition = {
    step: "stopped",
    data: { flow: { ...emptyFlow, step: "identify" } } satisfies StoppedData,
  };
  const start = init.config.firstFactors.some((factor) => startable.includes(factor)) ? emailStart() : stopped;
  return new Flow({
    ...init,
    passkeys: init.passkeys === undefined ? browserPasskeys() : init.passkeys,
    steps: [...methods.flatMap((method) => method.steps), stoppedStep, doneStep],
    route: (update) => routeSignIn(update, now),
    initial: init.initial ?? (init.update ? routeSignIn(init.update, now) : start),
  });
}

const emptyFlow: FlowView = {
  name: "",
  intent: "sign-in",
  state: "active",
  step: "",
  email: "",
  factors: [],
  emailChallenge: null,
  captchaRequired: false,
  skippable: false,
  confirmApproval: false,
  passkeyRequestOptions: "",
  passkeyCreationOptions: "",
  enrollment: null,
  passwordChangeReason: "",
  pendingSocialProvider: "",
  raw: {},
};
