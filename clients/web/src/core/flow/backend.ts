import type { Api, CallOptions } from "../api.js";
import { type Factor, type ProjectConfig, projectConfigFromWire } from "../config.js";
import { EmailauthnError, endsSession, flowEnded, notSignedIn } from "../errors.js";
import type { SessionManager } from "../session.js";
import { type TokenStorage, memoryStorage } from "../storage.js";
import { type SessionUser, noUser, resourceId } from "../token.js";
import {
  type AdvanceFlowResponse,
  type CreateFlowRequest,
  type FlowInput,
  type LinkApproval,
  type SignInResult,
  type Flow as WireFlow,
  enumText,
  timestampMs,
} from "../wire.js";

/** The emailed code or link a flow waits for. */
export interface EmailChallenge {
  code: boolean;
  link: boolean;
  codeLength: number;
  /** Epoch milliseconds, or null when unknown. */
  expireTime: number | null;
  /** Epoch milliseconds before which another email is not sent. */
  resendTime: number | null;
}

/** A flow as the UI reads it. Before a proof it never says anything about a user. */
export interface FlowView {
  /** The flow's resource name. */
  name: string;
  /** `sign-in`, `reauthenticate`, `verify-email`, `change-email`, `reset-password`, or `link-identity`. */
  intent: string;
  /** `active`, `completed`, `failed`, `expired`, or `cancelled`. */
  state: string;
  /** `identify`, `first-factor`, `confirm-email`, `new-password`, `second-factor`, `enroll`, or `done`. */
  step: string;
  /** The address entered, echoed. */
  email: string;
  /** What may be submitted now. */
  factors: readonly Factor[];
  emailChallenge: EmailChallenge | null;
  /** True when the project requires a CAPTCHA and this flow has not passed one. */
  captchaRequired: boolean;
  /** True when the step accepts `skip`. */
  skippable: boolean;
  /** True while a flow approved from another browser waits for the user to continue as `email`: `confirm` goes on. */
  confirmApproval: boolean;
  /** WebAuthn request options as JSON text while a passkey may be presented, else "". */
  passkeyRequestOptions: string;
  /** WebAuthn creation options as JSON text once a passkey registration began, else "". */
  passkeyCreationOptions: string;
  /** At `enroll`: whether the flow goes on only with a second factor, and which may be added. */
  enrollment: { required: boolean; factors: readonly Factor[] } | null;
  /** At `new-password`, why one is asked: `reset`, `sign-up`, `required`, or `breached`. */
  passwordChangeReason: string;
  /** At `confirm-email`: the social provider whose sign-in the emailed code confirms. */
  pendingSocialProvider: string;
  /** The flow as the server sent it, for what a later step reads. */
  raw: WireFlow;
}

/** What finishing a flow produced. */
export interface Completion {
  user: SessionUser;
  /** True when this flow created the user. */
  userCreated: boolean;
}

export interface FlowUpdate {
  flow: FlowView;
  /**
   * Set when the flow finished here; the page is then signed in. A flow that finished while handing out
   * recovery codes carries none: `get` answers it once the codes were shown.
   */
  completion: Completion | null;
  /** What else the answer carried: a TOTP enrollment, recovery codes, where a social sign-in continues. */
  extras: Pick<AdvanceFlowResponse, "totpEnrollment" | "recoveryCodes" | "authorizationUri">;
}

/** A flow another browser started, shown to whoever opened its link. */
export interface LinkApprovalView {
  intent: string;
  ipAddress: string;
  userAgent: string;
  /** Epoch milliseconds, or null when unknown. */
  createTime: number | null;
  /** False when the flow completes only where it started. */
  approvable: boolean;
}

export type LinkOutcome =
  | { kind: "flow"; update: FlowUpdate }
  | { kind: "approval"; approval: LinkApprovalView }
  | { kind: "decided"; decision: "approve" | "deny" };

/**
 * What the sign-in flow asks of a server: `FlowService` and `GetProjectConfig`, without the transport.
 * `productBackend` answers with `emailauthn.v1` and a publishable key; the hosted sign-in page answers
 * with its own API and its cookie.
 */
export interface FlowBackend {
  config(): Promise<ProjectConfig>;
  create(request: CreateFlowRequest): Promise<FlowUpdate>;
  advance(flow: string, input: FlowInput, captchaToken?: string): Promise<FlowUpdate>;
  /** Reads a flow. */
  get(flow: string): Promise<FlowUpdate>;
  /** Goes on with a flow another browser approved, once the user said its address is theirs; a finished one is collected. */
  confirm(flow: string): Promise<FlowUpdate>;
  /** Verifies a magic link's token, or decides a flow another browser started. */
  verifyLink(token: string, decision?: "approve" | "deny"): Promise<LinkOutcome>;
  /** The flow this browser left the page on, for a social provider's return; null when there is none. */
  current?(): Promise<string | null>;
  /**
   * A flow already under way that the page opens on in place of the address step, as the hosted sign-in
   * page's does after a reload; null when there is none, or when it still waits for an address.
   */
  resume?(): Promise<FlowUpdate | null>;
}

/** `confirmed` says the user already continued as the address of a flow another browser approved. */
export function flowView(flow: WireFlow = {}, confirmed = false): FlowView {
  const challenge = flow.emailChallenge;
  const preset = enumText(challenge?.preset, "EMAIL_PRESET");
  const state = enumText(flow.state, "FLOW_STATE");
  return {
    name: flow.name ?? "",
    intent: enumText(flow.intent, "FLOW_INTENT"),
    state,
    step: enumText(flow.step, "FLOW_STEP"),
    email: flow.email ?? "",
    factors: (flow.factors ?? []).map((factor) => enumText(factor, "AUTH_FACTOR")),
    emailChallenge: challenge
      ? {
          code: preset !== "link-only",
          link: preset !== "code-only",
          codeLength: challenge.codeLength || 6,
          expireTime: timestampMs(challenge.expireTime),
          resendTime: timestampMs(challenge.resendTime),
        }
      : null,
    captchaRequired: flow.captchaRequired === true,
    skippable: flow.skippable === true,
    confirmApproval: flow.approvedElsewhere === true && !confirmed && (state === "active" || state === "completed"),
    passkeyRequestOptions: flow.passkeyRequestOptions ?? "",
    passkeyCreationOptions: flow.passkeyCreationOptions ?? "",
    enrollment: flow.enrollment
      ? {
          required: flow.enrollment.required === true,
          factors: (flow.enrollment.factors ?? []).map((factor) => enumText(factor, "AUTH_FACTOR")),
        }
      : null,
    passwordChangeReason: enumText(flow.passwordChangeReason, "PASSWORD_CHANGE_REASON"),
    pendingSocialProvider: flow.pendingSocialProvider ?? "",
    raw: flow,
  };
}

function approvalView(approval: LinkApproval): LinkApprovalView {
  return {
    intent: enumText(approval.intent, "FLOW_INTENT"),
    ipAddress: approval.ipAddress ?? "",
    userAgent: approval.userAgent ?? "",
    createTime: timestampMs(approval.createTime),
    approvable: approval.approvable === true,
  };
}

interface HeldFlow {
  name: string;
  token: string;
  expireTime: number;
}

/** A finished flow whose result waits for this browser to collect it. */
function uncollected({ flow, result }: AdvanceFlowResponse): boolean {
  return flow?.approvedElsewhere === true && enumText(flow.state, "FLOW_STATE") === "completed" && !result;
}

const decisions = { approve: "LINK_DECISION_APPROVE", deny: "LINK_DECISION_DENY" } as const;
const flowLifetimeMs = 30 * 60_000;

/**
 * `held` keeps the token of the flow this browser started where its other tabs can read it, so a magic
 * link opened in a new tab completes the flow instead of asking for an approval, and where the page finds
 * it again after a social provider sent the user back. With `asUser`, every call carries the signed-in
 * user's access token in place of the publishable key: the flows a user starts for itself.
 */
export function productBackend(
  api: Api,
  session: SessionManager,
  held: TokenStorage = memoryStorage(),
  asUser = false,
): FlowBackend {
  const tokens = new Map<string, HeldFlow>();
  const links = new Map<string, Promise<LinkOutcome>>();
  const kept = new Map<string, AdvanceFlowResponse>();
  const confirmed = new Set<string>();

  const caller = async (): Promise<CallOptions> => {
    if (!asUser) return {};
    const bearer = await session.getAccessToken();
    if (!bearer) throw notSignedIn();
    return { bearer };
  };

  /** Puts a flow this page started where the browser finds it again: another tab, or this one after it left. */
  const hold = async (name: string): Promise<void> => {
    const record = tokens.get(name);
    if (record) await held.set(JSON.stringify(record));
  };
  const holding = async (): Promise<HeldFlow | null> => {
    try {
      const record = JSON.parse((await held.get()) ?? "null") as HeldFlow | null;
      return record && typeof record.token === "string" && record.expireTime > Date.now() ? record : null;
    } catch {
      return null;
    }
  };

  const complete = async (result: SignInResult): Promise<Completion> => {
    const name = result.user?.name ?? "";
    const user: SessionUser = {
      name,
      id: resourceId(name),
      email: result.user?.email ?? "",
      emailVerified: Boolean(result.user?.emailVerifyTime),
      claims: {},
    };
    if (!result.accessToken) return { user, userCreated: result.userCreated === true };
    await session.adopt(
      {
        accessToken: result.accessToken,
        accessTokenExpireTime: timestampMs(result.accessTokenExpireTime) ?? 0,
        refreshToken: result.refreshToken ?? "",
      },
      user,
    );
    return { user: session.getState().user ?? user, userCreated: result.userCreated === true };
  };

  /** Lets go of a flow that is over, so no tab and no return picks it up again. */
  const release = async (name: string): Promise<void> => {
    tokens.delete(name);
    if ((await holding())?.name === name) await held.remove();
  };
  const calling = async <T>(name: string, call: (options: CallOptions) => Promise<T>): Promise<T> => {
    try {
      return await call(await caller());
    } catch (error) {
      if (flowEnded(EmailauthnError.from(error).reason)) await release(name);
      // The page learns that its session is over now, not when the access token runs out.
      if (asUser && endsSession(error)) await session.refresh().catch(() => undefined);
      throw error;
    }
  };

  const update = async (response: AdvanceFlowResponse): Promise<FlowUpdate> => {
    const flow = flowView(response.flow, confirmed.has(response.flow?.name ?? ""));
    if (flow.state !== "active" && !uncollected(response)) await release(flow.name);
    // Recovery codes are shown once: the session waits until they were, so no page moves on before.
    const codes = response.result !== undefined && (response.recoveryCodes?.length ?? 0) > 0;
    if (codes) kept.set(flow.name, { flow: response.flow ?? {}, result: response.result! });
    let completion = response.result && !codes ? await complete(response.result) : null;
    // Another tab of this browser finished the user's own flow: the session it belongs to is this page's already.
    if (asUser && flow.state === "completed" && !response.result && !uncollected(response)) {
      completion = { user: session.getState().user ?? noUser, userCreated: false };
    }
    return {
      flow,
      completion,
      extras: {
        ...(response.totpEnrollment && { totpEnrollment: response.totpEnrollment }),
        ...(response.recoveryCodes && { recoveryCodes: response.recoveryCodes }),
        ...(response.authorizationUri && { authorizationUri: response.authorizationUri }),
      },
    };
  };

  const tokenOf = async (name: string): Promise<string | undefined> => {
    const known = tokens.get(name);
    if (known) return known.token;
    const record = await holding();
    return record?.name === name ? record.token : undefined;
  };

  /** Takes the result of a flow another browser approved, once the user confirmed it and saw any recovery codes. */
  const settle = async (response: AdvanceFlowResponse): Promise<FlowUpdate> => {
    const name = response.flow?.name ?? "";
    if (!uncollected(response) || !confirmed.has(name) || response.recoveryCodes?.length) return update(response);
    const flowToken = await tokenOf(name);
    return update(
      await calling(name, (options) =>
        api.advanceFlow({ name, ...(flowToken && { flowToken }), collect: { confirmed: true } }, options),
      ),
    );
  };

  const get = async (flow: string): Promise<FlowUpdate> => {
    const finished = kept.get(flow);
    if (finished) {
      kept.delete(flow);
      return update(finished);
    }
    const flowToken = await tokenOf(flow);
    const read = await calling(flow, (options) =>
      api.getFlow({ name: flow, ...(flowToken && { flowToken }) }, options),
    );
    return settle({ flow: read.flow ?? {} });
  };

  return {
    config: async () => projectConfigFromWire((await api.getProjectConfig()).projectConfig ?? {}),
    create: async (request) => {
      const response = await calling("", (options) => api.createFlow(request, options));
      const name = response.flow?.name;
      if (name && response.flowToken) {
        const expireTime = timestampMs(response.flow?.expireTime) ?? Date.now() + flowLifetimeMs;
        tokens.set(name, { name, token: response.flowToken, expireTime });
        // A flow with no address emails nothing and waits for no other tab: it is held once the page leaves on it.
        if (request.email || asUser) await hold(name);
      }
      return update(response);
    },
    advance: async (flow, input, captchaToken) => {
      const flowToken = await tokenOf(flow);
      const response = await calling(flow, (options) =>
        api.advanceFlow(
          { name: flow, ...(flowToken && { flowToken }), input, ...(captchaToken && { captchaToken }) },
          options,
        ),
      );
      if (response.authorizationUri) await hold(flow);
      return settle(response);
    },
    get,
    confirm: (flow) => {
      confirmed.add(flow);
      return get(flow);
    },
    verifyLink: (token, decision) => {
      const key = `${decision ?? ""} ${token}`;
      let pending = links.get(key);
      if (!pending) {
        pending = (async (): Promise<LinkOutcome> => {
          const record = await holding();
          const response = await calling("", (options) =>
            api.verifyEmailLink(
              {
                linkToken: token,
                ...(record && { flowToken: record.token }),
                ...(decision && { decision: decisions[decision] }),
              },
              options,
            ),
          );
          if (response.decided && decision) return { kind: "decided", decision };
          if (response.approval) return { kind: "approval", approval: approvalView(response.approval) };
          if (record && response.flow?.name === record.name) tokens.set(record.name, record);
          return { kind: "flow", update: await update(response) };
        })();
        links.set(key, pending);
        pending.catch(() => links.delete(key));
      }
      return pending;
    },
    current: async () => (await holding())?.name ?? null,
  };
}
