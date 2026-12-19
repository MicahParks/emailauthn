import { createClient } from "@connectrpc/connect";
import type {
  EmailauthnError,
  FlowBackend,
  FlowUpdate,
  LinkOutcome,
  ProjectConfig as SignInConfig,
} from "@micahparks/emailauthn-web/core";
import { transport } from "~/api/transport";
import {
  LoginService,
  type AdvanceLoginResponse,
  type Login,
  type LoginCompletion,
  type VerifyLoginLinkResponse,
} from "~/gen/emailauthn/hosted/v1/login_service_pb";
import { FlowState, FlowStep } from "~/gen/emailauthn/v1/flow_pb";
import { LinkDecision } from "~/gen/emailauthn/v1/flow_service_pb";
import type { ProjectConfig } from "~/gen/emailauthn/v1/project_config_pb";
import {
  approvalOf,
  callError,
  calling,
  completionFor,
  flowInput,
  signInConfig,
  updateOf,
  viewOf,
} from "~/signin/wire";

const client = createClient(LoginService, transport);

type LoginEnd = "" | "expired" | "failed" | "blocked" | "unbound" | "taken" | "restart";

interface LoginState {
  login: Login | undefined;
  error: EmailauthnError | undefined;
  end: LoginEnd;
  completion: LoginCompletion | undefined;
  finishing: boolean;
  stuck: boolean;
  asking: boolean;
  confirming: boolean;
  confirmFailed: boolean;
}

export interface HostedLogin {
  backend: FlowBackend;
  subscribe(listener: () => void): () => void;
  getState(): LoginState;
  load(): void;
  leave(): void;
  confirm(): void;
  useAnother(): void;
}

const ends: Record<string, LoginEnd> = {
  FLOW_EXPIRED: "expired",
  FLOW_FAILED: "failed",
  FLOW_CANCELLED: "failed",
  FLOW_TOKEN_INVALID: "unbound",
};

const returnEnds: Record<string, LoginEnd> = {
  ...ends,
  FLOW_COMPLETED: "taken",
  USER_BLOCKED: "blocked",
};

export function completed(login: Login | undefined): boolean {
  return login?.flow?.state === FlowState.COMPLETED;
}

function clientConfig(
  config: ProjectConfig | undefined,
  login: { clientName: string; clientLogoUri?: string } | undefined,
): SignInConfig {
  const shown = signInConfig(config);
  if (!login) return shown;
  return {
    ...shown,
    branding: {
      ...shown.branding,
      productName: login.clientName,
      logoUrl: login.clientLogoUri ?? "",
      logoDarkUrl: "",
      iconUrl: "",
    },
  };
}

export function hostedLogin(name: string): HostedLogin {
  let state: LoginState = {
    login: undefined,
    error: undefined,
    end: "",
    completion: undefined,
    finishing: false,
    stuck: false,
    asking: false,
    confirming: false,
    confirmFailed: false,
  };
  let loading: Promise<Login> | undefined;
  let proceeding: Promise<FlowUpdate> | undefined;
  let kept: LoginCompletion | undefined;
  let approved = false;
  const listeners = new Set<() => void>();

  const set = (next: Partial<LoginState>) => {
    state = { ...state, ...next };
    for (const listener of [...listeners]) listener();
  };
  const accept = (login: Login | undefined): Login => {
    const next = login && !(completed(state.login) && !completed(login)) ? login : state.login;
    if (!next) throw new Error("the answer carried no login");
    if (next !== state.login) set({ login: next });
    return next;
  };
  const call = async <Response>(work: () => Promise<Response>): Promise<Response> => {
    try {
      return await work();
    } catch (error) {
      const known = callError(error);
      const end = ends[known.reason];
      if (end && state.login) set({ end });
      throw known;
    }
  };

  const load = (): Promise<Login> =>
    (loading ??= calling(() => client.getLogin({ name })).then(
      (response) => {
        set({ error: undefined });
        const login = accept(response.login);
        if (login.confirmAddress !== "") set({ asking: true });
        else if (completed(login) && !login.confirmApproval) void proceed().catch(() => undefined);
        return login;
      },
      (error: EmailauthnError) => {
        loading = undefined;
        set({ error });
        throw error;
      },
    ));

  const view = (login: Login) =>
    viewOf(login.flow, login.name, approved || (completed(login) && !login.confirmApproval));
  const resting = (login: Login): FlowUpdate => updateOf(view(login), null, {});
  const finished = (login: Login): FlowUpdate =>
    updateOf(
      view(login),
      login.errorMessage === "" ? completionFor(login.flow?.email ?? "") : null,
      {},
    );

  const settle = (login: Login): Promise<FlowUpdate> | FlowUpdate =>
    completed(login) && (approved || !login.confirmApproval) ? proceed() : resting(login);

  const update = (response: AdvanceLoginResponse): Promise<FlowUpdate> | FlowUpdate => {
    const login = accept(response.login);
    const completion = response.completion;
    if (!completion) {
      if (login.confirmApproval && approved && response.recoveryCodes.length === 0)
        return proceed();
      return updateOf(view(login), null, response);
    }
    if (response.recoveryCodes.length > 0) {
      kept = completion;
      return updateOf(view(login), null, { recoveryCodes: response.recoveryCodes });
    }
    set({ completion });
    return finished(login);
  };

  const advance = (
    input: Parameters<FlowBackend["advance"]>[1],
    captchaToken = "",
  ): Promise<AdvanceLoginResponse> =>
    call(() => client.advanceLogin({ name, input: flowInput(input), captchaToken }));

  const proceed = (): Promise<FlowUpdate> =>
    (proceeding ??= (async () => {
      set({ finishing: !approved, stuck: false });
      try {
        const { completion } = await client.continueLogin({ name, confirmed: approved });
        const fresh = await client.getLogin({ name }).then(
          (response) => accept(response.login),
          () => accept(undefined),
        );
        set({ completion, finishing: false });
        return finished(fresh);
      } catch (error) {
        proceeding = undefined;
        const known = callError(error);
        const end = returnEnds[known.reason];
        const denied = (state.login?.errorMessage ?? "") !== "";
        set({ finishing: false, ...(end ? { end } : { stuck: !approved || denied }) });
        if (!end) throw known;
        return resting(accept(undefined));
      }
    })());

  const confirmSession = async (): Promise<void> => {
    try {
      const { completion } = await client.confirmLogin({ name });
      set({ completion });
    } catch (error) {
      const known = callError(error);
      const end = returnEnds[known.reason];
      if (end) set({ end });
      else if (known.reason === "FLOW_STEP_INVALID") set({ asking: false });
      else throw known;
    }
  };

  const confirm = async (): Promise<void> => {
    if (state.confirming || !state.asking) return;
    set({ confirming: true, confirmFailed: false });
    try {
      await confirmSession();
      set({ confirming: false });
    } catch {
      set({ confirming: false, confirmFailed: true });
    }
  };

  const backend: FlowBackend = {
    config: async () => {
      const login = await load();
      return clientConfig(login.projectConfig, login);
    },
    resume: async () => {
      const login = await load();
      const flow = login.flow;
      const underWay = flow?.state === FlowState.ACTIVE && flow.step !== FlowStep.IDENTIFY;
      return underWay || login.confirmApproval ? resting(login) : null;
    },
    current: async () => name,
    create: async (request) => {
      const login = await load();
      if (!request.email) return resting(state.login ?? login);
      if ((state.login ?? login).flow?.step !== FlowStep.IDENTIFY) {
        await advance({ restart: {} }).then(
          (response) => accept(response.login),
          (error: EmailauthnError) => {
            if (error.reason === "FLOW_STEP_INVALID") set({ end: "restart" });
            throw error;
          },
        );
      }
      let response = await advance({ identify: { email: request.email } }, request.captchaToken);
      const flow = response.login?.flow;
      const unsent =
        flow?.state === FlowState.ACTIVE &&
        flow.step === FlowStep.FIRST_FACTOR &&
        !flow.emailChallenge;
      if (request.sendEmail && unsent) {
        response = await advance({ sendEmail: request.sendEmail }, request.captchaToken);
      }
      return update(response);
    },
    advance: async (_flow, input, captchaToken) => {
      if (input.cancel) return resting(accept(undefined));
      return update(await advance(input, captchaToken));
    },
    get: async () => {
      if (kept) {
        const completion = kept;
        kept = undefined;
        set({ completion });
        return finished(accept(undefined));
      }
      return settle(accept((await call(() => client.getLogin({ name }))).login));
    },
    confirm: async () => {
      approved = true;
      return settle(accept((await call(() => client.getLogin({ name }))).login));
    },
    verifyLink: async () => {
      throw new Error("a login's page lands no link");
    },
  };

  return {
    backend,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    getState: () => state,
    load: () => void load().catch(() => undefined),
    leave: () => void proceed().catch(() => undefined),
    confirm: () => void confirm(),
    useAnother: () => set({ asking: false, confirmFailed: false }),
  };
}

const landings = new Map<string, Promise<VerifyLoginLinkResponse>>();

export function landLink(token: string): Promise<VerifyLoginLinkResponse> {
  let landing = landings.get(token);
  if (!landing) {
    landing = calling(() => client.verifyLoginLink({ linkToken: token }));
    landings.set(token, landing);
  }
  return landing;
}

export function approvalBackend(token: string): FlowBackend {
  const unused = async (): Promise<never> => {
    throw new Error("a link's page starts no sign-in");
  };
  const outcome = (
    response: VerifyLoginLinkResponse,
    decision?: "approve" | "deny",
  ): LinkOutcome => {
    if (response.decided && decision) return { kind: "decided", decision };
    if (response.approval) return { kind: "approval", approval: approvalOf(response.approval) };
    throw new Error("the link's answer asked for no decision");
  };
  return {
    config: async () => clientConfig((await landLink(token)).projectConfig, undefined),
    create: unused,
    advance: unused,
    get: unused,
    confirm: unused,
    verifyLink: async (_token, decision) => {
      if (!decision) return outcome(await landLink(token));
      const response = await calling(() =>
        client.verifyLoginLink({
          linkToken: token,
          decision: decision === "approve" ? LinkDecision.APPROVE : LinkDecision.DENY,
        }),
      );
      return outcome(response, decision);
    },
  };
}
