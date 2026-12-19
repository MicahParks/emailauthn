import { EmailauthnError } from "../errors.js";
import type { FlowUpdate, FlowView, LinkApprovalView } from "./backend.js";
import type { Step, StepContext, Transition } from "./machine.js";
import { passkeySignIn } from "./passkey.js";
import {
  type DoneData,
  type EmailData,
  type SentData,
  emailInput,
  abandon,
  emailStart,
  onFlow,
  signInRequest,
  startAgain,
  takesAddress,
  withCaptcha,
} from "./shared.js";
import { startSocial } from "./social.js";

export type LinkFailure = "invalid" | "expired" | "used";

export interface LandingData {
  token: string;
  failure: LinkFailure | null;
}

/** The link belongs to a flow another browser started: whoever opened it decides. */
export interface ApprovalData {
  token: string;
  approval: LinkApprovalView;
}

/** Another browser approved this flow: the user says whether its address is theirs. */
export interface ConfirmApprovalData {
  flow: FlowView;
}

export interface DecidedData {
  decision: "approve" | "deny";
}

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const defaultResendMs = 30_000;
const pollMs = 3_000;

/** The screen for a flow that waits for an emailed code or link, or null when it waits for something else. */
export function routeEmail(update: FlowUpdate, now: () => number): Transition | null {
  const { flow } = update;
  if (flow.step === "identify") return emailStart(flow.email);
  const challenge = flow.emailChallenge;
  if (!challenge || (flow.step !== "first-factor" && flow.step !== "confirm-email")) return null;
  const data: SentData = {
    flow,
    resendAt: challenge.resendTime ?? now() + defaultResendMs,
    resent: false,
    watching: challenge.link,
  };
  if (flow.step === "confirm-email") return { step: "confirm-email", data };
  return { step: challenge.code ? "code" : "link", data };
}

async function resend(context: StepContext<SentData>): Promise<Transition | undefined> {
  if (context.now() < context.data.resendAt) return undefined;
  const next = await withCaptcha(context, { sendEmail: emailInput(context.options) });
  return next.step === "code" || next.step === "link" || next.step === "confirm-email"
    ? { ...next, data: { ...(next.data as SentData), resent: true } }
    : next;
}

function submitCode(context: StepContext<SentData>, payload: { code: string }): Promise<Transition> {
  return onFlow(context, () => context.backend.advance(context.data.flow.name, { emailCode: payload.code }));
}

function change(context: StepContext<SentData>, step: "code" | "link"): Transition<"email", EmailData> {
  return { step: "email", data: { email: context.data.flow.email, pending: { step, data: context.data } } };
}

/** To the password, for a flow that takes one too; the emailed challenge stays good to come back to. */
function password(context: StepContext<SentData>, step: "code" | "link"): Transition {
  return { step: "password", data: { flow: context.data.flow, sent: { step, data: context.data } } };
}

const watch: NonNullable<Step<string, SentData>["poll"]> = {
  everyMs: pollMs,
  active: (data) => data.watching,
  run: async (context) => {
    const update = await context.backend.get(context.data.flow.name);
    if (update.completion || update.flow.confirmApproval || update.flow.state !== "completed") {
      const moved = update.completion || update.flow.state !== "active" || update.flow.step !== context.data.flow.step;
      return moved ? context.route(update) : undefined;
    }
    // Finished, and another tab of this browser took the result: the session arrives from that tab.
    const step = context.data.flow.emailChallenge?.code ? "code" : "link";
    return { step, data: { ...context.data, watching: false } };
  },
};

export const emailStep = {
  id: "email",
  beside: async (context: StepContext<EmailData>, signal: AbortSignal): Promise<Transition | undefined> => {
    const { firstFactors } = context.config;
    if (!firstFactors.includes("passkey") || !takesAddress(firstFactors)) return undefined;
    if (!(await context.passkeys?.autofill())) return undefined;
    return signal.aborted ? undefined : passkeySignIn(context, signal);
  },
  alone: ["passkey"],
  actions: {
    submit: async (context: StepContext<EmailData>, payload: { email: string }): Promise<Transition> => {
      const email = payload.email.trim();
      if (!emailPattern.test(email)) {
        throw new EmailauthnError({
          code: "invalid_argument",
          reason: "EMAIL_INVALID",
          message: "not an email address",
        });
      }
      // With a password to ask for, the email waits until the user asks for it.
      const { firstFactors } = context.config;
      const atOnce = !firstFactors.includes("password") && firstFactors.some((factor) => factor.startsWith("email-"));
      const captchaToken = atOnce ? await context.captcha() : undefined;
      const update = await context.backend.create({
        ...signInRequest(context),
        email,
        ...(atOnce && { sendEmail: emailInput(context.options) }),
        ...(captchaToken && { captchaToken }),
      });
      abandon(context.backend, context.data.pending?.data.flow.name ?? "");
      return context.route(update);
    },
    back: (context: StepContext<EmailData>) => context.data.pending ?? undefined,
    passkey: (context: StepContext<EmailData>) => passkeySignIn(context),
    social: (context: StepContext<EmailData>, payload: { provider: string }) => startSocial(context, payload.provider),
  },
} satisfies Step<"email", EmailData>;

export const codeStep = {
  id: "code",
  poll: watch,
  actions: {
    submit: submitCode,
    resend,
    change: (context: StepContext<SentData>) => change(context, "code"),
    password: (context: StepContext<SentData>) => password(context, "code"),
  },
} satisfies Step<"code", SentData>;

export const linkStep = {
  id: "link",
  poll: watch,
  actions: {
    resend,
    change: (context: StepContext<SentData>) => change(context, "link"),
    password: (context: StepContext<SentData>) => password(context, "link"),
  },
} satisfies Step<"link", SentData>;

/** A social sign-in that waits for the code emailed to the address the provider gave. */
export const confirmEmailStep = {
  id: "confirm-email",
  actions: { submit: submitCode, resend, restart: startAgain },
} satisfies Step<"confirm-email", SentData>;

const linkFailures: Record<string, LinkFailure> = {
  LINK_TOKEN_INVALID: "invalid",
  CHALLENGE_EXPIRED: "expired",
  FLOW_EXPIRED: "expired",
  CHALLENGE_ALREADY_VERIFIED: "used",
  FLOW_COMPLETED: "used",
};

async function land(context: StepContext<LandingData>): Promise<Transition> {
  const { token } = context.data;
  try {
    const outcome = await context.backend.verifyLink(token);
    if (outcome.kind === "flow") return context.route(outcome.update);
    if (outcome.kind === "approval")
      return { step: "approval", data: { token, approval: outcome.approval } satisfies ApprovalData };
    return { step: "decided", data: { decision: outcome.decision } satisfies DecidedData };
  } catch (error) {
    const failure = linkFailures[EmailauthnError.from(error).reason];
    if (!failure) throw error;
    return { step: "landing", data: { token, failure } satisfies LandingData };
  }
}

/** Where a magic link lands: verifies the link's token as soon as the flow arrives. */
export const landingStep = {
  id: "landing",
  enter: land,
  actions: {
    retry: land,
    restart: () => emailStart(),
  },
} satisfies Step<"landing", LandingData>;

async function decide(
  context: StepContext<ApprovalData>,
  decision: "approve" | "deny",
): Promise<Transition | undefined> {
  if (decision === "approve" && !context.data.approval.approvable) return undefined;
  const outcome = await context.backend.verifyLink(context.data.token, decision);
  if (outcome.kind === "flow") return context.route(outcome.update);
  return { step: "decided", data: { decision } satisfies DecidedData };
}

/** Asks whoever opened a link whether the device that asked for it may sign in. */
export const approvalStep = {
  id: "approval",
  actions: {
    approve: (context: StepContext<ApprovalData>) => decide(context, "approve"),
    deny: (context: StepContext<ApprovalData>) => decide(context, "deny"),
    restart: () => emailStart(),
  },
} satisfies Step<"approval", ApprovalData>;

/** Asks, where the sign-in started, before it goes on as the address another browser approved. */
export const confirmApprovalStep = {
  id: "confirm-approval",
  actions: {
    continue: (context: StepContext<ConfirmApprovalData>) =>
      onFlow(context, () => context.backend.confirm(context.data.flow.name)),
    restart: startAgain,
  },
} satisfies Step<"confirm-approval", ConfirmApprovalData>;

export const decidedStep = {
  id: "decided",
  actions: { restart: () => emailStart() },
} satisfies Step<"decided", DecidedData>;

export const doneStep: Step<"done", DoneData> = { id: "done", actions: {} };
