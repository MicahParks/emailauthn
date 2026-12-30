import type { ProjectConfig } from "../config.js";
import { EmailauthnError, flowEnded } from "../errors.js";
import type { StringKey } from "../i18n/index.js";
import type { Passkeys } from "../passkeys.js";
import type { FlowBackend, FlowUpdate } from "./backend.js";

export interface FlowError {
  /** The `ErrorReason`, or "" when the failure carried none. */
  reason: string;
  code: string;
  /** The strings-table entry to show the user. */
  message: StringKey;
  /** The server's own words, for a developer; never shown to the user. */
  detail: string;
}

const messages: Record<string, StringKey> = {
  CODE_INCORRECT: "errorCodeIncorrect",
  CHALLENGE_FAILED: "errorChallengeFailed",
  CHALLENGE_EXPIRED: "errorChallengeExpired",
  CHALLENGE_ALREADY_VERIFIED: "errorChallengeUsed",
  RATE_LIMITED: "errorRateLimited",
  EMAIL_INVALID: "errorEmailInvalid",
  EMAIL_SEND_FAILED: "errorEmailSend",
  EMAIL_PROVIDER_NOT_CONFIGURED: "errorEmailSend",
  EMAIL_NOT_ALLOWED: "errorEmailNotAllowed",
  CAPTCHA_REQUIRED: "errorCaptcha",
  CAPTCHA_FAILED: "errorCaptcha",
  PASSWORD_INCORRECT: "errorPasswordIncorrect",
  PASSWORD_BREACHED: "errorPasswordBreached",
  PASSWORD_NOT_SET: "errorPasswordIncorrect",
  TOO_MANY_ATTEMPTS: "errorTooManyAttempts",
  TOTP_INCORRECT: "errorTotpIncorrect",
  TOTP_ENROLLMENT_EXPIRED: "errorTotpSetupExpired",
  RECOVERY_CODE_INCORRECT: "errorRecoveryCodeIncorrect",
  PASSKEY_INVALID: "errorPasskeyInvalid",
  PASSKEY_ORIGIN_NOT_ALLOWED: "errorPasskeyUnavailable",
  PASSKEY_UNAVAILABLE: "errorPasskeyUnavailable",
  PASSKEY_ALREADY_REGISTERED: "errorPasskeyExists",
  SOCIAL_EMAIL_MISSING: "errorSocialEmail",
  SOCIAL_PROVIDER_ERROR: "errorSocialFailed",
  SOCIAL_RESULT_INVALID: "errorSocialFailed",
  SOCIAL_IDENTITY_IN_USE: "errorSocialInUse",
  SIGN_UPS_DISABLED: "errorSignUpsDisabled",
  USER_BLOCKED: "errorUserBlocked",
  EMAIL_ALREADY_IN_USE: "errorEmailInUse",
  ONE_EMAIL_PER_USER: "errorOneEmail",
  PRIMARY_EMAIL_REQUIRED: "errorPrimaryEmail",
  LAST_SIGN_IN_METHOD: "errorLastSignInMethod",
  LIMIT_REACHED: "errorLimitReached",
  REAUTHENTICATION_REQUIRED: "errorReauthenticate",
};

/** `PASSWORD_TOO_WEAK` by the rule the password broke. */
const weaknesses: Record<string, StringKey> = {
  min_length: "errorPasswordShort",
  max_length: "errorPasswordLong",
  common: "errorPasswordCommon",
  repetitive: "errorPasswordRepetitive",
  context: "errorPasswordContext",
};

export function flowError(error: unknown): FlowError {
  const known = EmailauthnError.from(error);
  const offline = known.status === 0 && known.code === "unavailable";
  const weak =
    known.reason === "PASSWORD_TOO_WEAK" ? (weaknesses[known.metadata["rule"] ?? ""] ?? "errorPasswordWeak") : null;
  return {
    reason: known.reason,
    code: known.code,
    message:
      weak ??
      messages[known.reason] ??
      (flowEnded(known.reason) ? "errorFlowEnded" : undefined) ??
      (offline ? "errorNetwork" : "errorUnavailable"),
    detail: known.message,
  };
}

/** True for a failure that ends the flow: only a new flow can go on. */
export function endsFlow(error: FlowError): boolean {
  return flowEnded(error.reason);
}

export interface FlowOptions {
  /** The BCP 47 tag the emails are written in. */
  locale: string;
  /** Where a magic link points; the project's first redirect URI when unset. */
  redirectUri?: string | undefined;
  /** Which credentials the email carries; the project's default when unset. */
  preset?: "code" | "link" | "code-and-link" | undefined;
  /** Where a social provider sends the user back: one of the project's redirect URIs, the page that runs the flow. */
  returnUri?: string | undefined;
}

export interface Transition<Id extends string = string, Data = unknown> {
  step: Id;
  data: Data;
  /** A failure to show on the step the flow arrives at. */
  error?: FlowError;
}

export interface StepContext<Data> {
  readonly data: Data;
  readonly backend: FlowBackend;
  readonly config: ProjectConfig;
  readonly options: FlowOptions;
  /** A fresh CAPTCHA token when the project requires one, else undefined. */
  captcha(): Promise<string | undefined>;
  /** The step that shows what the server answered: the next factor, the end, or a stop. */
  route(update: FlowUpdate): Transition;
  /** The browser's WebAuthn, or null where it has none. */
  readonly passkeys: Passkeys | null;
  /** Sends the page to a social provider. */
  leave(url: string): void;
  now(): number;
}

type Outcome = Transition | void;

/**
 * One screen of the sign-in flow. An action answers where the flow goes next; answering the step's own
 * id replaces its data in place, answering nothing stays put, and throwing shows the failure on the step.
 */
export interface Step<Id extends string = string, Data = unknown> {
  readonly id: Id;
  /** Runs when the flow arrives at the step, for a step that works without the user acting. */
  readonly enter?: (context: StepContext<Data>) => Promise<Outcome>;
  /** Runs every `everyMs` while the flow rests at the step and `active` says so, unseen: for what another device decides. */
  readonly poll?: {
    readonly everyMs: number;
    active(data: Data): boolean;
    run(context: StepContext<Data>): Promise<Outcome>;
  };
  /**
   * Runs beside the user's actions from each arrival at the step until the flow moves again, when `signal`
   * aborts: for what the browser answers in its own time, as a passkey picked from a field's autofill.
   */
  readonly beside?: (context: StepContext<Data>, signal: AbortSignal) => Promise<Outcome>;
  /** The actions `beside` ends for, as a browser answers one passkey request at a time; it starts again when the flow stays. */
  readonly alone?: readonly string[];
  // The payload is each action's own: `Flow.send` checks it against the step it is given.
  readonly actions: Readonly<Record<string, (context: StepContext<Data>, payload: any) => Promise<Outcome> | Outcome>>;
}

export interface FlowState {
  readonly step: string;
  readonly data: unknown;
  /** The action in flight, `"enter"` while a step's own work runs, or null. */
  readonly busy: string | null;
  readonly error: FlowError | null;
}

export interface FlowInit {
  steps: readonly Step<string, never>[];
  initial: Transition;
  backend: FlowBackend;
  config: ProjectConfig;
  options: FlowOptions;
  route: (update: FlowUpdate, context: StepContext<unknown>) => Transition;
  captcha?: () => Promise<string | undefined>;
  /** The browser's WebAuthn; null turns passkeys off. */
  passkeys?: Passkeys | null;
  /** Sends the page to a social provider; `location.assign` unless given. */
  leave?: (url: string) => void;
  /** True while polling should wait, as when the page is hidden. */
  paused?: () => boolean;
  now?: () => number;
}

export type StepData<S> = S extends Step<string, infer Data> ? Data : never;
type Payload<S, A extends string> = S extends { actions: Record<A, (context: never, ...payload: infer P) => unknown> }
  ? P
  : never;

export class Flow {
  options: FlowOptions;
  private readonly steps: Map<string, Step>;
  private readonly init: FlowInit;
  private readonly listeners = new Set<() => void>();
  private state: FlowState;
  private arrival = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private aside: AbortController | undefined;
  private disposed = false;
  private entered: Promise<void> | undefined;

  constructor(init: FlowInit) {
    this.init = init;
    this.options = init.options;
    this.steps = new Map(init.steps.map((step) => [step.id, step as unknown as Step]));
    this.state = { step: "", data: undefined, busy: null, error: null };
    this.go(init.initial);
  }

  readonly getState = (): FlowState => this.state;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  /** The step's data when the flow is at it, else undefined. */
  at<S extends Step<string, never>>(step: S): StepData<S> | undefined {
    return this.state.step === step.id ? (this.state.data as StepData<S>) : undefined;
  }

  /**
   * Runs one of the current step's actions, once the step's own first call has answered; ignored while another
   * action is in flight or the flow has moved on.
   */
  async send<S extends Step<string, never>, A extends string & keyof S["actions"]>(
    step: S,
    action: A,
    ...payload: Payload<S, A>
  ): Promise<void> {
    if (this.state.step !== step.id) return;
    if (this.state.busy === "enter") {
      this.set({ ...this.state, busy: action });
      await this.entered;
      if (this.disposed || this.state.step !== step.id) return;
    }
    if (this.state.busy) return;
    const { actions, alone } = this.steps.get(step.id) ?? {};
    const handler = actions?.[action];
    if (!handler) return;
    if (alone?.includes(action)) this.aside?.abort();
    await this.work(action, () => handler(this.context(), payload[0]));
  }

  /** Moves the flow from outside a step: a session that appeared, a restart. */
  go(next: Transition): void {
    if (!this.steps.has(next.step)) throw new Error(`The sign-in flow has no step "${next.step}".`);
    const entering = next.step !== this.state.step;
    this.arrival++;
    this.aside?.abort();
    this.aside = undefined;
    this.set({ step: next.step, data: next.data, busy: null, error: next.error ?? null });
    this.accompany();
    const enter = entering ? this.steps.get(next.step)?.enter : undefined;
    if (enter) this.entered = this.work("enter", () => enter(this.context()));
    else this.watch();
  }

  /** Stops polling; the flow is not used again. */
  dispose(): void {
    this.disposed = true;
    clearTimeout(this.timer);
    this.aside?.abort();
  }

  private accompany(): void {
    const beside = this.steps.get(this.state.step)?.beside;
    if (!beside || this.disposed) return;
    const arrival = this.arrival;
    const aside = new AbortController();
    this.aside = aside;
    beside(this.context(), aside.signal)
      .catch(() => undefined)
      .then((next) => {
        if (next && arrival === this.arrival && !this.disposed && !this.state.busy) this.go(next);
      });
  }

  private watch(): void {
    clearTimeout(this.timer);
    const poll = this.steps.get(this.state.step)?.poll;
    if (this.disposed || !poll?.active(this.state.data)) return;
    const arrival = this.arrival;
    this.timer = setTimeout(() => {
      if (this.state.busy || this.init.paused?.()) {
        this.watch();
        return;
      }
      poll
        .run(this.context())
        .catch(() => undefined)
        .then((next) => {
          if (arrival !== this.arrival || this.disposed) return;
          if (next && !this.state.busy) this.go(next);
          else this.watch();
        });
    }, poll.everyMs);
  }

  private async work(name: string, run: () => Promise<Outcome> | Outcome): Promise<void> {
    const arrival = this.arrival;
    this.set({ ...this.state, busy: name, error: null });
    try {
      const next = await run();
      if (arrival !== this.arrival) return;
      if (next) {
        this.go(next);
        return;
      }
      this.set({ ...this.state, busy: null });
    } catch (error) {
      if (arrival !== this.arrival) return;
      this.set({ ...this.state, busy: null, error: flowError(error) });
    }
    if (this.aside?.signal.aborted) this.accompany();
    this.watch();
  }

  private context(): StepContext<unknown> {
    const context: StepContext<unknown> = {
      data: this.state.data,
      backend: this.init.backend,
      config: this.init.config,
      options: this.options,
      captcha: async () => (this.init.config.captcha ? this.init.captcha?.() : undefined),
      route: (update) => this.init.route(update, context),
      passkeys: this.init.passkeys ?? null,
      leave: this.init.leave ?? ((url) => globalThis.location?.assign(url)),
      now: this.init.now ?? Date.now,
    };
    return context;
  }

  private set(state: FlowState): void {
    this.state = state;
    for (const listener of [...this.listeners]) listener();
  }
}
