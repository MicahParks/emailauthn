import type { Api } from "../src/core/api.js";
import { EmailauthnError } from "../src/core/errors.js";
import type {
  AdvanceFlowRequest,
  AdvanceFlowResponse,
  ChangePasswordRequest,
  CreateFlowRequest,
  CreateFlowResponse,
  FinishPasskeyRegistrationRequest,
  Flow,
  FlowInput,
  GetFlowRequest,
  GetFlowResponse,
  GetProjectConfigResponse,
  Passkey,
  ProjectConfig,
  RefreshSessionRequest,
  RefreshSessionResponse,
  RevokeSessionRequest,
  RevokeSessionResponse,
  RevokeUserSessionsRequest,
  SendEmailInput,
  Session,
  SignInResult,
  SocialIdentity,
  TotpEnrollment,
  UpdatePasskeyRequest,
  User,
  UserEmail,
  VerifyEmailLinkRequest,
  VerifyEmailLinkResponse,
} from "../src/core/wire.js";
import type { SessionChannel, SessionEnvironment } from "../src/core/session.js";
import type { TokenStorage } from "../src/core/storage.js";

function base64(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes));
}

function base64url(text: string): string {
  return base64(new TextEncoder().encode(text)).replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
}

export function accessToken(claims: Record<string, unknown>): string {
  return [base64url(JSON.stringify({ alg: "EdDSA", typ: "JWT" })), base64url(JSON.stringify(claims)), "signature"].join(
    ".",
  );
}

function lengthDelimited(field: number, payload: Uint8Array): number[] {
  return [(field << 3) | 2, payload.length, ...payload];
}

function varint(field: number, value: number): number[] {
  const bytes: number[] = [];
  for (let rest = value; ; rest = Math.floor(rest / 128)) {
    if (rest < 128) {
      bytes.push(rest);
      break;
    }
    bytes.push((rest % 128) | 0x80);
  }
  return [field << 3, ...bytes];
}

export function errorInfoDetail(
  reason: string,
  domain = "emailauthn.com",
  metadata: Readonly<Record<string, string>> = {},
): { type: string; value: string } {
  const encode = (text: string) => new TextEncoder().encode(text);
  const entries = Object.entries(metadata).flatMap(([key, value]) =>
    lengthDelimited(3, Uint8Array.from([...lengthDelimited(1, encode(key)), ...lengthDelimited(2, encode(value))])),
  );
  const bytes = [...lengthDelimited(1, encode(reason)), ...lengthDelimited(2, encode(domain)), ...entries];
  return { type: "google.rpc.ErrorInfo", value: base64(Uint8Array.from(bytes)).replaceAll("=", "") };
}

export function retryInfoDetail(seconds: number, nanos = 0): { type: string; value: string } {
  const duration = Uint8Array.from([...varint(1, seconds), ...varint(2, nanos)]);
  return { type: "google.rpc.RetryInfo", value: base64(Uint8Array.from(lengthDelimited(1, duration))) };
}

export function connectError(code: string, reason: string, status: number, extra: object[] = []): Response {
  return Response.json(
    { code, message: `the server says ${reason}`, details: [errorInfoDetail(reason), ...extra] },
    { status },
  );
}

export function reasonError(
  reason: string,
  code = "failed_precondition",
  metadata: Record<string, string> = {},
): EmailauthnError {
  return new EmailauthnError({ code, reason, status: 400, message: `the server says ${reason}`, metadata });
}

/**
 * What a browser answers a WebAuthn ceremony with, as far as the fake instance reads it: the credential's
 * id and the challenge it signed.
 */
export function fakeCredential(options: string, id = "credential-1"): string {
  const { challenge } = JSON.parse(options) as { challenge: string };
  return JSON.stringify({
    id,
    rawId: id,
    type: "public-key",
    response: { clientDataJSON: base64url(JSON.stringify({ challenge })) },
  });
}

/** The tabs of one origin: what they share (storage, channels, locks) and how they hear of each other. */
export class Origin {
  readonly stored = new Map<string, string>();
  /** Set to false to lose every message between tabs, as a frozen page does. */
  delivers = true;
  private readonly channels = new Set<{ name: string; listener: ((message: unknown) => void) | null }>();
  private readonly locks = new Map<string, Promise<unknown>>();
  private readonly wakers = new Set<() => void>();

  storage(key = "session"): TokenStorage {
    return {
      shared: true,
      get: () => this.stored.get(key) ?? null,
      set: (value) => {
        this.stored.set(key, value);
      },
      remove: () => {
        this.stored.delete(key);
      },
    };
  }

  env(): SessionEnvironment {
    return {
      now: () => Date.now(),
      random: () => 0,
      channel: (name) => this.channel(name),
      lock: (name, run) => {
        const turn = (this.locks.get(name) ?? Promise.resolve()).then(run, run);
        this.locks.set(
          name,
          turn.catch(() => undefined),
        );
        return turn;
      },
      onWake: (listener) => {
        this.wakers.add(listener);
        return () => this.wakers.delete(listener);
      },
    };
  }

  wake(): void {
    for (const waker of [...this.wakers]) waker();
  }

  private channel(name: string): SessionChannel {
    const own: { name: string; listener: ((message: unknown) => void) | null } = { name, listener: null };
    this.channels.add(own);
    return {
      post: (message) => {
        if (!this.delivers) return;
        const copy = structuredClone(message);
        for (const other of this.channels) {
          if (other !== own && other.name === name) queueMicrotask(() => other.listener?.(structuredClone(copy)));
        }
      },
      listen: (listener) => {
        own.listener = listener;
      },
      close: () => {
        this.channels.delete(own);
      },
    };
  }
}

export const userName = "projects/acme/users/0190a1be-0000-7000-8000-000000000001";
export const sessionName = `${userName}/sessions/0190a1be-0000-7000-8000-000000000002`;
export const rightCode = "123456";
/** The code the fake takes as the authenticator app's. */
export const rightTotp = "246810";
export const totpKey = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP";
/** The key of an enrollment begun after the last one expired. */
export const renewedTotpKey = "KRSXG5CTMVRXEZLUKRSXG5CTMVRXEZLU";

interface FakeFlow {
  flow: Flow;
  token: string;
  linkToken: string;
  /** Finished by an approval from another browser; its result waits for the browser that started it. */
  uncollected: boolean;
  /** The assurance level proven so far. */
  aal: number;
  /** The WebAuthn challenge the flow waits on. */
  challenge: string;
  /** What a social provider's return must carry. */
  socialResult: string;
  provider: string;
  /** Why the flow asks for a new password before it ends: a `PASSWORD_CHANGE_REASON_…`, or "". */
  passwordReason: string;
  /** Recovery codes the next answer hands out. */
  codes: string[];
  /** True when the caller renders the offer to add a passkey. */
  offers: boolean;
}

interface FakePasskey extends Passkey {
  credentialId: string;
}

/** What the fake's one user has to sign in with. */
interface FakeUser {
  /** "" when the user has none. */
  password: string;
  /** Set to have the next sign-in ask for a new password: `REQUIRED` or `BREACHED`. */
  passwordChange: "" | "REQUIRED" | "BREACHED";
  totp: boolean;
  recoveryCodes: string[];
  passkeys: FakePasskey[];
  identities: SocialIdentity[];
  emails: UserEmail[];
  sessions: Session[];
  /** True once the user declined the offer to add a passkey. */
  promptDismissed: boolean;
}

type Method =
  | "CreateFlow"
  | "GetFlow"
  | "AdvanceFlow"
  | "VerifyEmailLink"
  | "RefreshSession"
  | "RevokeSession"
  | "GetProjectConfig"
  | "GetUser"
  | "DeleteUserEmail"
  | "SetPrimaryUserEmail"
  | "ChangePassword"
  | "DeleteUserPassword"
  | "BeginTotpEnrollment"
  | "ConfirmTotpEnrollment"
  | "DeleteTotpFactor"
  | "RegenerateRecoveryCodes"
  | "BeginPasskeyRegistration"
  | "FinishPasskeyRegistration"
  | "ListPasskeys"
  | "UpdatePasskey"
  | "DeletePasskey"
  | "ListSocialIdentities"
  | "DeleteSocialIdentity"
  | "ListSessions"
  | "RevokeUserSessions";

const userFlows: readonly string[] = [
  "FLOW_INTENT_REAUTHENTICATE",
  "FLOW_INTENT_VERIFY_EMAIL",
  "FLOW_INTENT_CHANGE_EMAIL",
  "FLOW_INTENT_LINK_IDENTITY",
];
const provesAddress = (intent: string | undefined) =>
  intent === "FLOW_INTENT_VERIFY_EMAIL" || intent === "FLOW_INTENT_CHANGE_EMAIL";
const commonPasswords: readonly string[] = ["password", "password123", "12345678", "qwertyuiop"];

/**
 * One project of an instance as a browser sees it, following the identity contract's messages: flows
 * that move identify → first factor → new password, second factor, enrollment → done for every factor
 * (emailed codes and links with approval across browsers, passwords, passkeys, social providers, TOTP,
 * recovery codes), a session whose refresh token rotates with a 10-second grace, the project's config,
 * and what the one user does to its own account with its access token. Every address is that user's and
 * is answered alike, as the instance answers. WebAuthn is not verified: a credential passes when it
 * signed the challenge the fake gave and names a passkey the user has.
 */
export class FakeInstance {
  lifetimeMs = 300_000;
  counter = 0;
  rotatedAt = 0;
  revoked = false;
  refreshes = 0;
  revokes = 0;
  /** Thrown by the next refreshes, one each. */
  failures: unknown[] = [];
  issuer = "https://auth.example.com/projects/acme";
  email = "ada@example.com";
  /** Emails sent, on every flow. */
  sent = 0;
  userCreated = false;
  /** Digits a code is drawn with; the right code is `rightCode` whatever this says. */
  codeLength = rightCode.length;
  /** Holds a proven flow at a step no version of the UI knows, one it may skip or not. */
  futureStep: "" | "required" | "skippable" = "";
  /** Whether a new user is asked for a password after another first factor. */
  passwordAtSignUp: "off" | "optional" | "required" = "off";
  /** Whether a sign-in offers a user without a passkey to add one. */
  passkeyPrompt = false;
  /** False once the user's sign-in is too old for what the project guards with a recent one. */
  recent = true;
  /** True once the enrollment begun last has outlived its key, until another is begun. */
  enrollmentExpired = false;
  /** Passwords the breach check knows. */
  breached: string[] = ["correct horse battery staple"];
  /** Where a social provider may send the user back. */
  redirectUris: string[] = [];
  /** What the social provider answers: the address it vouches for, whether the project confirms it by email, or an error. */
  social = { email: "ada@example.com", confirm: false, error: "" };
  /** The provider's own page, which the tests stand in for. */
  providerUri = "https://provider.example.com/authorize";
  user: FakeUser = {
    password: "",
    passwordChange: "",
    totp: false,
    recoveryCodes: [],
    passkeys: [],
    identities: [],
    emails: [],
    sessions: [
      {
        name: sessionName,
        createTime: "2026-12-01T09:00:00Z",
        lastRefreshTime: "2026-12-12T08:30:00Z",
        ipAddress: "203.0.113.7",
        userAgent:
          "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/160.0.0.0 Safari/537.36",
        current: true,
      },
      {
        name: `${userName}/sessions/0190a1be-0000-7000-8000-000000000003`,
        createTime: "2026-11-20T18:12:00Z",
        lastRefreshTime: "2026-12-10T21:45:00Z",
        ipAddress: "198.51.100.24",
        userAgent:
          "Mozilla/5.0 (iPhone; CPU iPhone OS 20_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/20.1 Mobile/15E148 Safari/604.1",
      },
    ],
    promptDismissed: false,
  };
  config: ProjectConfig = {
    name: "projects/acme/projectConfig",
    firstFactors: ["AUTH_FACTOR_EMAIL_CODE"],
    emailPreset: "EMAIL_PRESET_CODE_ONLY",
    mfa: "MFA_MODE_OFF",
    signUpsEnabled: true,
    captcha: { provider: "CAPTCHA_PROVIDER_NONE" },
    locales: ["de", "en", "es", "fr", "it", "ja", "nl", "pt-BR"],
  };
  readonly calls: { method: Method; request: Record<string, unknown> }[] = [];
  readonly flows = new Map<string, FakeFlow>();
  private readonly refusals = new Map<Method, unknown[]>();
  private readonly registrations = new Map<string, string>();
  private challenges = 0;
  private batches = 0;
  private minted = 0;

  get refreshToken(): string {
    return `ea_rt_${this.counter}`;
  }

  /** The newest flow. */
  get last(): FakeFlow {
    const last = [...this.flows.values()].at(-1);
    if (!last) throw new Error("no flow was created");
    return last;
  }

  /** Makes the next calls of a method fail, one failure each. */
  fail(method: Method, ...failures: unknown[]): void {
    this.refusals.set(method, [...(this.refusals.get(method) ?? []), ...failures]);
  }

  requests(method: Method): Record<string, unknown>[] {
    return this.calls.filter((call) => call.method === method).map((call) => call.request);
  }

  /** Turns a factor on in the project's config, with what the config says about it. */
  enable(...factors: ("password" | "passkey" | "social" | "totp")[]): void {
    const first = new Set(this.config.firstFactors);
    const second = new Set(this.config.secondFactors);
    for (const factor of factors) {
      if (factor === "password") {
        first.add("AUTH_FACTOR_PASSWORD");
        this.config.password = { minLength: 8, maxLength: 128 };
      } else if (factor === "passkey") {
        first.add("AUTH_FACTOR_PASSKEY");
        this.config.passkeys = { enabled: true, rpId: "localhost" };
      } else if (factor === "social") {
        first.add("AUTH_FACTOR_SOCIAL");
        this.config.socialProviders = [
          { id: "google", kind: "SOCIAL_PROVIDER_KIND_GOOGLE", displayName: "Google" },
          { id: "github", kind: "SOCIAL_PROVIDER_KIND_GITHUB", displayName: "GitHub" },
        ];
      } else {
        second.add("AUTH_FACTOR_TOTP");
        second.add("AUTH_FACTOR_RECOVERY_CODE");
        if (this.config.mfa === "MFA_MODE_OFF") this.config.mfa = "MFA_MODE_OPTIONAL";
      }
    }
    this.config.firstFactors = [...first];
    this.config.secondFactors = [...second];
  }

  tokens(): { accessToken: string; accessTokenExpireTime: string; refreshToken: string } {
    const expire = Date.now() + this.lifetimeMs;
    return {
      accessToken: accessToken({
        iss: this.issuer,
        sub: "0190a1be-0000-7000-8000-000000000001",
        sid: "0190a1be-0000-7000-8000-000000000002",
        email: this.email,
        email_verified: true,
        exp: Math.floor(expire / 1000),
        claims: { plan: "pro" },
        n: this.counter,
        jti: ++this.minted,
      }),
      accessTokenExpireTime: new Date(expire).toISOString(),
      refreshToken: this.refreshToken,
    };
  }

  /**
   * Answers one call as the instance would, or throws the `EmailauthnError` it would answer with.
   * `asUser` says the call carried the user's access token in place of the publishable key.
   */
  handle(method: Method, request: Record<string, unknown>, asUser = false): object {
    this.calls.push({ method, request });
    const refusal = this.refusals.get(method)?.shift();
    if (refusal) throw refusal;
    switch (method) {
      case "CreateFlow":
        return this.createFlow(request as unknown as CreateFlowRequest, asUser);
      case "GetFlow":
        return this.getFlow(request as unknown as GetFlowRequest);
      case "AdvanceFlow":
        return this.advanceFlow(request as unknown as AdvanceFlowRequest);
      case "VerifyEmailLink":
        return this.verifyEmailLink(request as unknown as VerifyEmailLinkRequest);
      case "RefreshSession":
        return this.refreshSession(request as unknown as RefreshSessionRequest);
      case "RevokeSession":
        return this.revokeSession(request as unknown as RevokeSessionRequest);
      case "GetProjectConfig":
        return { projectConfig: this.config } satisfies GetProjectConfigResponse;
      default:
        if (!asUser) throw new EmailauthnError({ code: "unauthenticated", status: 401, message: "not a user" });
        return this.account(method, request);
    }
  }

  readonly api: Api = {
    createFlow: async (request, options) => this.handle("CreateFlow", { ...request }, options?.bearer !== undefined),
    getFlow: async (request) => this.handle("GetFlow", { ...request }),
    advanceFlow: async (request) => this.handle("AdvanceFlow", { ...request }),
    verifyEmailLink: async (request) => this.handle("VerifyEmailLink", { ...request }),
    refreshSession: async (request) => this.handle("RefreshSession", { ...request }),
    revokeSession: async (request) => this.handle("RevokeSession", { ...request }),
    getProjectConfig: async () => this.handle("GetProjectConfig", {}),
    call: async <Response>(procedure: string, request: object, options?: { bearer?: string }) =>
      this.handle(procedure.split("/").at(-1) as Method, { ...request }, options?.bearer !== undefined) as Response,
  };

  private get captchaRequired(): boolean {
    return (this.config.captcha?.provider ?? "CAPTCHA_PROVIDER_NONE") !== "CAPTCHA_PROVIDER_NONE";
  }

  private has(list: string[] | undefined, factor: string): boolean {
    return list?.includes(`AUTH_FACTOR_${factor}`) ?? false;
  }

  private emailFactors(): string[] {
    const first = (this.config.firstFactors ?? []).filter((factor) => factor.startsWith("AUTH_FACTOR_EMAIL_"));
    return first.length > 0 ? first : ["AUTH_FACTOR_EMAIL_CODE"];
  }

  /** What a flow takes at the step it is on, before anything is proven. */
  private offer(held: FakeFlow): void {
    const { flow } = held;
    const first = this.config.firstFactors ?? [];
    if (flow.intent === "FLOW_INTENT_SIGN_IN") {
      flow.factors =
        flow.step === "FLOW_STEP_IDENTIFY"
          ? first.filter((factor) => factor === "AUTH_FACTOR_PASSKEY" || factor === "AUTH_FACTOR_SOCIAL")
          : [...first];
    } else if (flow.intent === "FLOW_INTENT_REAUTHENTICATE") {
      flow.factors = [
        ...this.emailFactors(),
        ...(this.user.password ? ["AUTH_FACTOR_PASSWORD"] : []),
        ...(this.user.passkeys.length > 0 ? ["AUTH_FACTOR_PASSKEY"] : []),
      ];
    } else if (flow.intent === "FLOW_INTENT_LINK_IDENTITY") {
      flow.factors = ["AUTH_FACTOR_SOCIAL"];
    } else {
      flow.factors = this.emailFactors();
    }
    if (flow.factors.includes("AUTH_FACTOR_PASSKEY")) this.challenge(held, flow.intent !== "FLOW_INTENT_SIGN_IN");
    else delete flow.passkeyRequestOptions;
  }

  /** Gives the flow a new WebAuthn challenge to sign; `known` names the user's passkeys, as after a proof. */
  private challenge(held: FakeFlow, known: boolean): void {
    held.challenge = base64url(`challenge-${++this.challenges}`);
    held.flow.passkeyRequestOptions = JSON.stringify({
      challenge: held.challenge,
      timeout: 300_000,
      rpId: this.config.passkeys?.rpId || "localhost",
      allowCredentials: known
        ? this.user.passkeys.map((passkey) => ({ type: "public-key", id: passkey.credentialId }))
        : [],
      userVerification: "preferred",
    });
  }

  private creationOptions(challenge: string): string {
    return JSON.stringify({
      rp: { id: this.config.passkeys?.rpId || "localhost", name: "Acme" },
      user: { id: base64url("0190a1be-0001"), name: this.email, displayName: this.email },
      challenge,
      pubKeyCredParams: [
        { type: "public-key", alg: -7 },
        { type: "public-key", alg: -257 },
      ],
      timeout: 300_000,
      excludeCredentials: this.user.passkeys.map((passkey) => ({ type: "public-key", id: passkey.credentialId })),
      authenticatorSelection: { residentKey: "required", userVerification: "preferred" },
      attestation: "none",
    });
  }

  /** The id of a credential that signed the challenge; anything else is refused. */
  private signed(credential: string, challenge: string): string {
    try {
      const parsed = JSON.parse(credential) as { id?: string; response?: { clientDataJSON?: string } };
      const encoded = (parsed.response?.clientDataJSON ?? "").replaceAll("-", "+").replaceAll("_", "/");
      const client = JSON.parse(atob(encoded)) as { challenge?: string };
      if (parsed.id && challenge !== "" && client.challenge === challenge) return parsed.id;
    } catch {
      // Not a credential at all.
    }
    throw reasonError("PASSKEY_INVALID", "invalid_argument");
  }

  private emailAtOnce(flow: Flow): boolean {
    if (flow.intent === "FLOW_INTENT_LINK_IDENTITY") return false;
    if (provesAddress(flow.intent)) return true;
    return (flow.factors ?? []).every((factor) => factor.startsWith("AUTH_FACTOR_EMAIL_"));
  }

  private createFlow(request: CreateFlowRequest, asUser: boolean): CreateFlowResponse {
    if (asUser !== userFlows.includes(request.intent)) {
      throw new EmailauthnError({ code: "permission_denied", status: 403, message: "not this caller's intent" });
    }
    if (request.intent !== "FLOW_INTENT_REAUTHENTICATE" && asUser) this.requireRecent();
    const id = `f${this.flows.size + 1}`;
    const now = Date.now();
    const created: FakeFlow = {
      flow: {
        name: `projects/acme/flows/${id}`,
        intent: request.intent,
        state: "FLOW_STATE_ACTIVE",
        step: asUser ? "FLOW_STEP_FIRST_FACTOR" : "FLOW_STEP_IDENTIFY",
        createTime: new Date(now).toISOString(),
        expireTime: new Date(now + 30 * 60_000).toISOString(),
        remainingAttempts: 10,
        requiredAal: request.minAal ?? 1,
        ...(this.captchaRequired && { captchaRequired: true }),
      },
      token: `ea_ft_${id}`,
      linkToken: "",
      uncollected: false,
      aal: 0,
      challenge: "",
      socialResult: "",
      provider: "",
      passwordReason: "",
      codes: [],
      offers: request.offerEnrollment === true,
    };
    const { flow } = created;
    if (provesAddress(request.intent)) {
      if (!request.email) throw reasonError("EMAIL_INVALID", "invalid_argument");
      if (request.email === "taken@example.com") throw reasonError("EMAIL_ALREADY_IN_USE", "already_exists");
      flow.email = request.email.trim().toLowerCase();
      const own = this.emails().some((email) => email.address === flow.email);
      if (request.intent === "FLOW_INTENT_CHANGE_EMAIL" && flow.email === this.email) {
        throw reasonError("EMAIL_ALREADY_IN_USE", "already_exists");
      }
      if (request.intent === "FLOW_INTENT_VERIFY_EMAIL" && this.config.oneEmailPerUser && !own) {
        throw reasonError("ONE_EMAIL_PER_USER");
      }
    } else if (asUser) {
      flow.email = this.email;
    }
    this.offer(created);
    if (request.email && !asUser) this.identify(created, request.email);
    if (flow.step === "FLOW_STEP_FIRST_FACTOR" && (request.sendEmail || this.emailAtOnce(flow))) {
      this.send(created, request.sendEmail ?? {}, request.captchaToken);
    }
    this.flows.set(flow.name!, created);
    return { flow: { ...flow }, flowToken: created.token };
  }

  private getFlow(request: GetFlowRequest): GetFlowResponse {
    return { flow: { ...this.held(request.name, request.flowToken).flow } };
  }

  private advanceFlow(request: AdvanceFlowRequest): AdvanceFlowResponse {
    const held = this.held(request.name, request.flowToken);
    const { flow } = held;
    if (request.collect) {
      if (!held.uncollected) throw reasonError("FLOW_COMPLETED");
      if (!request.collect.confirmed) throw reasonError("CONFIRMATION_REQUIRED");
      held.uncollected = false;
      return { flow: { ...flow }, result: this.result() };
    }
    if (flow.state !== "FLOW_STATE_ACTIVE")
      throw reasonError(flow.state === "FLOW_STATE_COMPLETED" ? "FLOW_COMPLETED" : "FLOW_EXPIRED");
    const input = request.input ?? {};
    if (input.cancel) {
      flow.state = "FLOW_STATE_CANCELLED";
      return { flow: { ...flow } };
    }
    if (input.restart) {
      flow.step = "FLOW_STEP_IDENTIFY";
      delete flow.emailChallenge;
      this.offer(held);
      return { flow: { ...flow } };
    }
    const answer =
      flow.step === "FLOW_STEP_IDENTIFY" || flow.step === "FLOW_STEP_FIRST_FACTOR"
        ? this.firstFactor(held, input, request.captchaToken)
        : flow.step === "FLOW_STEP_CONFIRM_EMAIL"
          ? this.confirmEmail(held, input, request.captchaToken)
          : flow.step === "FLOW_STEP_NEW_PASSWORD"
            ? this.newPassword(held, input)
            : flow.step === "FLOW_STEP_SECOND_FACTOR"
              ? this.secondFactor(held, input)
              : flow.step === "FLOW_STEP_ENROLL"
                ? this.enroll(held, input)
                : input.skip && flow.skippable
                  ? this.finish(held)
                  : null;
    if (!answer) throw reasonError("FLOW_STEP_INVALID");
    return answer;
  }

  private firstFactor(held: FakeFlow, input: FlowInput, captchaToken: string | undefined): AdvanceFlowResponse | null {
    const { flow } = held;
    const identified = flow.step === "FLOW_STEP_FIRST_FACTOR";
    const offered = (factor: string) => this.has(flow.factors, factor);
    if (input.identify && flow.intent === "FLOW_INTENT_SIGN_IN") {
      this.identify(held, input.identify.email);
      if (this.emailAtOnce(flow)) this.send(held, {}, captchaToken);
    } else if (input.sendEmail && identified && (offered("EMAIL_CODE") || offered("EMAIL_LINK"))) {
      this.resend(held, input.sendEmail, captchaToken);
    } else if (input.emailCode !== undefined && identified && flow.emailChallenge) {
      this.checkCode(held, input.emailCode);
      return this.proved(held, "email");
    } else if (input.password !== undefined && identified && offered("PASSWORD")) {
      this.passCaptcha(flow, captchaToken);
      if (this.user.password === "" || input.password !== this.user.password) {
        this.spend(held, "PASSWORD_INCORRECT");
      }
      return this.proved(held, "pwd");
    } else if (input.forgotPassword && identified && offered("PASSWORD") && flow.intent === "FLOW_INTENT_SIGN_IN") {
      this.send(held, {}, captchaToken);
      flow.intent = "FLOW_INTENT_RESET_PASSWORD";
      this.offer(held);
    } else if (input.passkeyAssertion !== undefined && offered("PASSKEY")) {
      this.present(held, input.passkeyAssertion);
      return this.proved(held, "passkey");
    } else if (input.startSocial && offered("SOCIAL")) {
      return this.startSocial(held, input.startSocial);
    } else if (input.socialResult !== undefined && offered("SOCIAL")) {
      return this.socialResult(held, input.socialResult);
    } else {
      return null;
    }
    return { flow: { ...flow } };
  }

  private confirmEmail(held: FakeFlow, input: FlowInput, captchaToken: string | undefined): AdvanceFlowResponse | null {
    if (input.sendEmail) {
      this.resend(held, input.sendEmail, captchaToken);
      return { flow: { ...held.flow } };
    }
    if (input.emailCode === undefined) return null;
    this.checkCode(held, input.emailCode);
    this.linkIdentity(held.provider);
    delete held.flow.pendingSocialProvider;
    return this.proved(held, "social");
  }

  private newPassword(held: FakeFlow, input: FlowInput): AdvanceFlowResponse | null {
    const { flow } = held;
    const signUp = held.passwordReason === "PASSWORD_CHANGE_REASON_SIGN_UP";
    if (input.newPassword !== undefined) {
      this.checkPassword(input.newPassword);
      this.user.password = input.newPassword;
      this.user.passwordChange = "";
    } else if (!(input.skip && flow.skippable)) {
      return null;
    }
    held.passwordReason = "";
    delete flow.passwordChangeReason;
    delete flow.skippable;
    return signUp ? this.afterPassword(held) : this.passwordOrComplete(held);
  }

  private secondFactor(held: FakeFlow, input: FlowInput): AdvanceFlowResponse | null {
    const offered = (factor: string) => this.has(held.flow.factors, factor);
    if (input.totpCode !== undefined && offered("TOTP")) {
      if (input.totpCode !== rightTotp) this.spend(held, "TOTP_INCORRECT");
    } else if (input.recoveryCode !== undefined && offered("RECOVERY_CODE")) {
      const code = input.recoveryCode.trim().toLowerCase();
      if (!this.user.recoveryCodes.includes(code)) this.spend(held, "RECOVERY_CODE_INCORRECT");
      this.user.recoveryCodes = this.user.recoveryCodes.filter((other) => other !== code);
    } else if (input.passkeyAssertion !== undefined && offered("PASSKEY")) {
      this.present(held, input.passkeyAssertion);
    } else {
      return null;
    }
    held.aal = 2;
    held.flow.amr = [...(held.flow.amr ?? []), "mfa"];
    delete held.flow.passkeyRequestOptions;
    return this.passwordOrComplete(held);
  }

  private enroll(held: FakeFlow, input: FlowInput): AdvanceFlowResponse | null {
    const { flow } = held;
    const offered = (factor: string) => this.has(flow.enrollment?.factors, factor);
    const required = flow.enrollment?.required === true;
    if (input.skip && flow.skippable) {
      this.user.promptDismissed = true;
      return this.finish(held);
    }
    if (input.beginTotpEnrollment && offered("TOTP")) {
      return { flow: { ...flow }, totpEnrollment: this.totpEnrollment() };
    }
    if (input.confirmTotpEnrollment !== undefined && offered("TOTP")) {
      this.requireEnrollment();
      if (input.confirmTotpEnrollment !== rightTotp) throw reasonError("TOTP_INCORRECT", "invalid_argument");
      held.codes = this.firstSecondFactor();
      this.user.totp = true;
      held.aal = 2;
      return this.finish(held);
    }
    if (input.beginPasskeyRegistration && offered("PASSKEY")) {
      held.challenge = base64url(`challenge-${++this.challenges}`);
      flow.passkeyCreationOptions = this.creationOptions(held.challenge);
      return { flow: { ...flow } };
    }
    if (input.passkeyRegistration && offered("PASSKEY")) {
      const challenge = held.challenge;
      held.challenge = "";
      delete flow.passkeyCreationOptions;
      const id = this.signed(input.passkeyRegistration.credential, challenge);
      if (required) held.codes = this.firstSecondFactor();
      this.addPasskey(id, input.passkeyRegistration.displayName);
      if (required) held.aal = 2;
      return this.finish(held);
    }
    return null;
  }

  private verifyEmailLink(request: VerifyEmailLinkRequest): VerifyEmailLinkResponse {
    const held = [...this.flows.values()].find((flow) => flow.linkToken !== "" && flow.linkToken === request.linkToken);
    if (!held) throw reasonError("LINK_TOKEN_INVALID", "invalid_argument");
    const { flow } = held;
    if (flow.state === "FLOW_STATE_COMPLETED") throw reasonError("CHALLENGE_ALREADY_VERIFIED");
    if (flow.state !== "FLOW_STATE_ACTIVE") throw reasonError("CHALLENGE_EXPIRED");
    if (request.flowToken === held.token) return this.proved(held, "email");
    const decision = request.decision ?? "LINK_DECISION_UNSPECIFIED";
    if (decision === "LINK_DECISION_UNSPECIFIED") {
      return {
        approval: {
          intent: flow.intent ?? "",
          ipAddress: "203.0.113.7",
          userAgent:
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/160.0.0.0 Safari/537.36",
          createTime: flow.createTime ?? "",
          approvable: flow.intent === "FLOW_INTENT_SIGN_IN" || flow.intent === "FLOW_INTENT_RESET_PASSWORD",
        },
      };
    }
    if (decision === "LINK_DECISION_DENY") {
      flow.state = "FLOW_STATE_CANCELLED";
    } else {
      flow.approvedElsewhere = true;
      this.proved(held, "email");
    }
    return { decided: true };
  }

  private refreshSession({ refreshToken }: RefreshSessionRequest): RefreshSessionResponse {
    this.refreshes++;
    const failure = this.failures.shift();
    if (failure) throw failure;
    if (this.revoked) throw reasonError("SESSION_REVOKED");
    const previous = `ea_rt_${this.counter - 1}`;
    if (refreshToken === previous && Date.now() - this.rotatedAt <= 10_000) return this.tokens();
    if (refreshToken !== this.refreshToken) {
      this.revoked = true;
      throw reasonError("REFRESH_TOKEN_REUSED");
    }
    this.counter++;
    this.rotatedAt = Date.now();
    return { session: { name: sessionName }, ...this.tokens() };
  }

  private revokeSession({ name, refreshToken }: RevokeSessionRequest): RevokeSessionResponse {
    this.revokes++;
    if (name) {
      this.user.sessions = this.user.sessions.filter((session) => session.name !== name);
      if (name === sessionName) this.revoked = true;
    } else if (refreshToken === this.refreshToken) {
      this.revoked = true;
    }
    return {};
  }

  /** What the signed-in user does to its own account. */
  private account(method: Method, request: Record<string, unknown>): object {
    const { user } = this;
    const named = String(request["name"] ?? "");
    switch (method) {
      case "GetUser":
        return { user: this.wireUser(true) };
      case "DeleteUserEmail": {
        this.requireRecent();
        if (this.emails().find((email) => email.name === named)?.primary) throw reasonError("PRIMARY_EMAIL_REQUIRED");
        user.emails = this.emails().filter((email) => email.name !== named);
        return {};
      }
      case "SetPrimaryUserEmail": {
        this.requireRecent();
        const next = this.emails().find((email) => email.name === named);
        if (!next) throw reasonError("NOT_FOUND", "not_found");
        user.emails = this.emails().map((email) => ({ ...email, primary: email.name === named }));
        this.email = next.address ?? this.email;
        return { userEmail: next };
      }
      case "ChangePassword": {
        const change = request as unknown as ChangePasswordRequest;
        if (change.currentPassword === undefined) this.requireRecent();
        else if (change.currentPassword !== user.password) throw reasonError("PASSWORD_INCORRECT", "invalid_argument");
        this.checkPassword(change.newPassword);
        user.password = change.newPassword;
        if (change.revokeOtherSessions) user.sessions = user.sessions.filter((session) => session.current);
        return {};
      }
      case "DeleteUserPassword":
        this.requireRecent();
        user.password = "";
        return {};
      case "BeginTotpEnrollment":
        this.requireRecent();
        return { enrollment: this.totpEnrollment() };
      case "ConfirmTotpEnrollment": {
        this.requireEnrollment();
        if (request["code"] !== rightTotp) throw reasonError("TOTP_INCORRECT", "invalid_argument");
        const recoveryCodes = this.firstSecondFactor();
        user.totp = true;
        return { recoveryCodes };
      }
      case "DeleteTotpFactor":
        this.requireRecent();
        user.totp = false;
        user.recoveryCodes = [];
        return {};
      case "RegenerateRecoveryCodes":
        this.requireRecent();
        user.recoveryCodes = this.newCodes();
        return { recoveryCodes: [...user.recoveryCodes] };
      case "BeginPasskeyRegistration": {
        this.requireRecent();
        const registration = `registration-${this.registrations.size + 1}`;
        const challenge = base64url(`challenge-${++this.challenges}`);
        this.registrations.set(registration, challenge);
        return { registration, creationOptions: this.creationOptions(challenge) };
      }
      case "FinishPasskeyRegistration": {
        const finish = request as unknown as FinishPasskeyRegistrationRequest;
        const challenge = this.registrations.get(finish.registration) ?? "";
        this.registrations.delete(finish.registration);
        return { passkey: this.addPasskey(this.signed(finish.credential, challenge), finish.displayName) };
      }
      case "ListPasskeys":
        return { passkeys: user.passkeys.map((passkey) => ({ ...passkey })) };
      case "UpdatePasskey": {
        const { passkey } = request as unknown as UpdatePasskeyRequest;
        const found = user.passkeys.find((other) => other.name === passkey.name);
        if (!found) throw new EmailauthnError({ code: "not_found", status: 404, message: "no such passkey" });
        found.displayName = passkey.displayName ?? "";
        return { ...found };
      }
      case "DeletePasskey":
        this.requireRecent();
        user.passkeys = user.passkeys.filter((passkey) => passkey.name !== named);
        return {};
      case "ListSocialIdentities":
        return { socialIdentities: user.identities.map((identity) => ({ ...identity })) };
      case "DeleteSocialIdentity":
        this.requireRecent();
        if (!this.has(this.config.firstFactors, "EMAIL_CODE") && !user.password && user.passkeys.length === 0) {
          throw reasonError("LAST_SIGN_IN_METHOD");
        }
        user.identities = user.identities.filter((identity) => identity.name !== named);
        return {};
      case "ListSessions":
        return { sessions: user.sessions.map((session) => ({ ...session })) };
      case "RevokeUserSessions": {
        const { keepCurrent } = request as unknown as RevokeUserSessionsRequest;
        user.sessions = user.sessions.filter((session) => keepCurrent && session.current);
        if (!keepCurrent) this.revoked = true;
        return {};
      }
      default:
        throw new EmailauthnError({ code: "unimplemented", status: 404, message: `${method} is not in the fake` });
    }
  }

  private requireRecent(): void {
    if (this.recent) return;
    throw reasonError("REAUTHENTICATION_REQUIRED", "failed_precondition", {
      required_aal: this.user.totp ? "2" : "1",
      max_age_seconds: "600",
    });
  }

  private checkPassword(password: string): void {
    const { minLength = 8, maxLength = 128 } = this.config.password ?? {};
    const weak = (rule: string) => reasonError("PASSWORD_TOO_WEAK", "invalid_argument", { rule });
    const length = [...password].length;
    if (length < minLength) throw weak("min_length");
    if (length > maxLength) throw weak("max_length");
    if (commonPasswords.includes(password.toLowerCase())) throw weak("common");
    if (/^(.)\1+$/u.test(password)) throw weak("repetitive");
    if (password.toLowerCase().includes(this.email.split("@")[0] ?? this.email)) throw weak("context");
    if (this.breached.includes(password)) throw reasonError("PASSWORD_BREACHED", "invalid_argument");
  }

  private totpEnrollment(): TotpEnrollment {
    const secret = this.enrollmentExpired ? renewedTotpKey : totpKey;
    this.enrollmentExpired = false;
    return {
      secret,
      otpauthUri: `otpauth://totp/Acme:${encodeURIComponent(this.email)}?secret=${secret}&issuer=Acme&algorithm=SHA1&digits=6&period=30`,
      expireTime: new Date(Date.now() + 600_000).toISOString(),
    };
  }

  private requireEnrollment(): void {
    if (this.enrollmentExpired) throw reasonError("TOTP_ENROLLMENT_EXPIRED", "failed_precondition");
  }

  private newCodes(): string[] {
    const batch = ++this.batches;
    return Array.from({ length: 10 }, (_, index) => `${batch}k${index}m-7q2t-w8zr-4hcx`);
  }

  /** The recovery codes a user's first second factor comes with; none when it already has a second factor. */
  private firstSecondFactor(): string[] {
    if (this.user.totp || this.user.recoveryCodes.length > 0) return [];
    this.user.recoveryCodes = this.newCodes();
    return [...this.user.recoveryCodes];
  }

  private addPasskey(credentialId: string, displayName: string | undefined): Passkey {
    if (this.user.passkeys.some((passkey) => passkey.credentialId === credentialId)) {
      throw reasonError("PASSKEY_ALREADY_REGISTERED", "already_exists");
    }
    const passkey: FakePasskey = {
      name: `${userName}/passkeys/p${this.user.passkeys.length + 1}-${credentialId.slice(0, 6)}`,
      displayName: displayName || `Passkey ${this.user.passkeys.length + 1}`,
      createTime: new Date().toISOString(),
      credentialId,
    };
    this.user.passkeys.push(passkey);
    return passkey;
  }

  private present(held: FakeFlow, assertion: string): void {
    const challenge = held.challenge;
    // A challenge is spent by the try, right or wrong.
    this.challenge(held, held.flow.intent !== "FLOW_INTENT_SIGN_IN" || held.aal > 0);
    const id = this.signed(assertion, challenge);
    const passkey = this.user.passkeys.find((other) => other.credentialId === id);
    if (!passkey) throw reasonError("PASSKEY_INVALID", "invalid_argument");
    passkey.lastUseTime = new Date().toISOString();
  }

  private startSocial(held: FakeFlow, start: NonNullable<FlowInput["startSocial"]>): AdvanceFlowResponse {
    const { flow } = held;
    if (!this.config.socialProviders?.some((provider) => provider.id === start.provider)) {
      throw reasonError("FACTOR_NOT_ENABLED");
    }
    if (!start.returnUri || !this.redirectUris.includes(start.returnUri)) {
      throw reasonError("REDIRECT_URI_NOT_ALLOWED", "invalid_argument");
    }
    held.provider = start.provider;
    held.socialResult = `result-${flow.name!.split("/").at(-1)}-${++this.challenges}`;
    const query = new URLSearchParams({ return_uri: start.returnUri, flow_result: held.socialResult });
    return { flow: { ...flow }, authorizationUri: `${this.providerUri}?${query}` };
  }

  private socialResult(held: FakeFlow, result: string): AdvanceFlowResponse {
    const { flow } = held;
    if (held.socialResult === "" || result !== held.socialResult) {
      throw reasonError("SOCIAL_RESULT_INVALID", "invalid_argument");
    }
    held.socialResult = "";
    if (this.social.error) {
      throw reasonError("SOCIAL_PROVIDER_ERROR", "failed_precondition", {
        provider: held.provider,
        provider_error: this.social.error,
      });
    }
    if (flow.intent === "FLOW_INTENT_LINK_IDENTITY") {
      if (this.user.identities.some((identity) => identity.provider === held.provider)) {
        throw reasonError("SOCIAL_IDENTITY_IN_USE", "already_exists");
      }
      this.linkIdentity(held.provider);
      return this.finish(held);
    }
    this.email = this.social.email;
    flow.email = this.email;
    if (this.social.confirm) {
      flow.step = "FLOW_STEP_CONFIRM_EMAIL";
      flow.factors = ["AUTH_FACTOR_EMAIL_CODE"];
      flow.pendingSocialProvider = held.provider;
      delete flow.passkeyRequestOptions;
      this.send(held, { preset: "EMAIL_PRESET_CODE_ONLY" }, "-");
      return { flow: { ...flow } };
    }
    this.linkIdentity(held.provider);
    return this.proved(held, "social");
  }

  private linkIdentity(provider: string): void {
    if (this.user.identities.some((identity) => identity.provider === provider)) return;
    this.user.identities.push({
      name: `${userName}/socialIdentities/${provider}`,
      provider,
      email: this.social.email,
    });
  }

  private held(name: string, token: string | undefined): FakeFlow {
    const held = this.flows.get(name);
    if (!held || held.token !== token)
      throw new EmailauthnError({
        code: "unauthenticated",
        reason: "FLOW_TOKEN_INVALID",
        status: 401,
        message: "no such flow",
      });
    return held;
  }

  private identify(held: FakeFlow, email: string): void {
    this.email = email.trim().toLowerCase();
    held.flow.email = this.email;
    held.flow.step = "FLOW_STEP_FIRST_FACTOR";
    this.offer(held);
  }

  /** Spends one of the flow's attempts on a wrong proof; the last one fails the flow. */
  private spend(held: FakeFlow, reason: string): never {
    const { flow } = held;
    flow.remainingAttempts = (flow.remainingAttempts ?? 10) - 1;
    if (flow.remainingAttempts > 0) throw reasonError(reason, "invalid_argument");
    flow.state = "FLOW_STATE_FAILED";
    throw reasonError("FLOW_FAILED");
  }

  private checkCode(held: FakeFlow, code: string): void {
    if (code !== rightCode) this.spend(held, "CODE_INCORRECT");
  }

  private resend(held: FakeFlow, options: SendEmailInput, captchaToken: string | undefined): void {
    const resendTime = Date.parse(held.flow.emailChallenge?.resendTime ?? "");
    if (Date.now() < resendTime)
      throw new EmailauthnError({
        code: "resource_exhausted",
        reason: "RATE_LIMITED",
        status: 429,
        message: "too soon",
      });
    this.send(held, options, captchaToken);
  }

  private passCaptcha(flow: FakeFlow["flow"], captchaToken: string | undefined): void {
    if (!flow.captchaRequired) return;
    if (!captchaToken) throw reasonError("CAPTCHA_REQUIRED");
    if (captchaToken === "wrong") throw reasonError("CAPTCHA_FAILED");
    delete flow.captchaRequired;
  }

  private send(held: FakeFlow, options: SendEmailInput, captchaToken: string | undefined): void {
    const { flow } = held;
    this.passCaptcha(flow, captchaToken);
    this.sent++;
    const now = Date.now();
    const sends = Number(held.linkToken.split("-").at(-1) ?? 0) + 1;
    held.linkToken = `link-${flow.name!.split("/").at(-1)}-${sends}`;
    flow.emailChallenge = {
      preset: options.preset ?? this.config.emailPreset ?? "EMAIL_PRESET_CODE_ONLY",
      codeLength: this.codeLength,
      expireTime: new Date(now + 600_000).toISOString(),
      remainingAttempts: 5,
      resendTime: new Date(now + 30_000).toISOString(),
    };
  }

  /** A first factor passed: the flow goes on to whatever the project and the user's account ask next. */
  private proved(held: FakeFlow, method: string): AdvanceFlowResponse {
    const { flow } = held;
    delete flow.emailChallenge;
    delete flow.passkeyRequestOptions;
    held.linkToken = "";
    held.aal = Math.max(held.aal, 1);
    flow.amr = [...(flow.amr ?? []), method];
    if (flow.intent === "FLOW_INTENT_CHANGE_EMAIL") {
      const address = flow.email ?? "";
      const kept = this.emails().filter((email) => !email.primary && email.address !== address);
      this.user.emails = [
        { name: `${userName}/emails/changed`, address, verifyTime: new Date().toISOString(), primary: true },
        ...kept,
      ];
      this.email = address;
      return this.finish(held);
    }
    if (flow.intent === "FLOW_INTENT_VERIFY_EMAIL") {
      const address = flow.email ?? "";
      const known = this.emails().find((email) => email.address === address);
      if (known) known.verifyTime = new Date().toISOString();
      else {
        this.user.emails = [
          ...this.emails(),
          {
            name: `${userName}/emails/e${this.emails().length + 1}`,
            address,
            verifyTime: new Date().toISOString(),
            primary: false,
          },
        ];
      }
      return this.finish(held);
    }
    if (this.futureStep) {
      flow.step = "FLOW_STEP_FUTURE";
      flow.factors = [];
      if (this.futureStep === "skippable") flow.skippable = true;
      return { flow: { ...flow } };
    }
    if (flow.intent === "FLOW_INTENT_RESET_PASSWORD") {
      held.passwordReason = "PASSWORD_CHANGE_REASON_RESET";
    } else if (
      flow.intent === "FLOW_INTENT_SIGN_IN" &&
      this.userCreated &&
      this.config.password &&
      this.passwordAtSignUp !== "off" &&
      method !== "pwd"
    ) {
      held.passwordReason = "PASSWORD_CHANGE_REASON_SIGN_UP";
      return this.askPassword(held);
    } else if (flow.intent === "FLOW_INTENT_SIGN_IN" && this.user.passwordChange && method === "pwd") {
      held.passwordReason = `PASSWORD_CHANGE_REASON_${this.user.passwordChange}`;
    }
    return this.afterPassword(held);
  }

  private askPassword(held: FakeFlow): AdvanceFlowResponse {
    const { flow } = held;
    flow.step = "FLOW_STEP_NEW_PASSWORD";
    flow.factors = [];
    flow.passwordChangeReason = held.passwordReason;
    if (held.passwordReason === "PASSWORD_CHANGE_REASON_SIGN_UP" && this.passwordAtSignUp === "optional") {
      flow.skippable = true;
    }
    return { flow: { ...flow } };
  }

  /** The second factors the user can show now; recovery codes only beside one that counts. */
  private secondFactors(held: FakeFlow): string[] {
    const { flow } = held;
    const second = this.config.secondFactors ?? [];
    if (this.config.mfa === "MFA_MODE_OFF" && flow.intent !== "FLOW_INTENT_RESET_PASSWORD") return [];
    const counting = [
      ...(this.user.totp && this.has(second, "TOTP") ? ["AUTH_FACTOR_TOTP"] : []),
      ...(this.user.passkeys.length > 0 && this.has(second, "PASSKEY") && !flow.amr?.includes("passkey")
        ? ["AUTH_FACTOR_PASSKEY"]
        : []),
    ];
    if (counting.length === 0) return [];
    return [...counting, ...(this.user.recoveryCodes.length > 0 ? ["AUTH_FACTOR_RECOVERY_CODE"] : [])];
  }

  private afterPassword(held: FakeFlow): AdvanceFlowResponse {
    const { flow } = held;
    const second = this.secondFactors(held);
    const mfa = this.config.mfa;
    let required = flow.requiredAal ?? 1;
    if (
      mfa === "MFA_MODE_REQUIRED" ||
      (second.length > 0 && (mfa === "MFA_MODE_OPTIONAL" || flow.intent === "FLOW_INTENT_RESET_PASSWORD"))
    ) {
      required = 2;
    }
    flow.requiredAal = required;
    if (held.aal >= required) return this.passwordOrComplete(held);
    if (second.length > 0) {
      flow.step = "FLOW_STEP_SECOND_FACTOR";
      flow.factors = second;
      if (second.includes("AUTH_FACTOR_PASSKEY")) this.challenge(held, true);
      return { flow: { ...flow } };
    }
    if (mfa === "MFA_MODE_REQUIRED") {
      flow.step = "FLOW_STEP_ENROLL";
      flow.factors = [];
      flow.enrollment = {
        required: true,
        factors: (this.config.secondFactors ?? []).filter(
          (factor) =>
            factor === "AUTH_FACTOR_TOTP" || (factor === "AUTH_FACTOR_PASSKEY" && this.config.passkeys?.enabled),
        ),
      };
      return { flow: { ...flow } };
    }
    flow.requiredAal = held.aal;
    return this.passwordOrComplete(held);
  }

  private passwordOrComplete(held: FakeFlow): AdvanceFlowResponse {
    const { flow } = held;
    if (held.passwordReason) return this.askPassword(held);
    const offer =
      flow.step !== "FLOW_STEP_ENROLL" &&
      held.offers &&
      this.passkeyPrompt &&
      this.config.passkeys?.enabled === true &&
      (flow.intent === "FLOW_INTENT_SIGN_IN" || flow.intent === "FLOW_INTENT_RESET_PASSWORD") &&
      !this.user.promptDismissed &&
      this.user.passkeys.length === 0;
    if (!offer) return this.finish(held);
    flow.step = "FLOW_STEP_ENROLL";
    flow.factors = [];
    flow.enrollment = { required: false, factors: ["AUTH_FACTOR_PASSKEY"] };
    flow.skippable = true;
    return { flow: { ...flow } };
  }

  private finish(held: FakeFlow): AdvanceFlowResponse {
    const { flow } = held;
    flow.state = "FLOW_STATE_COMPLETED";
    flow.step = "FLOW_STEP_DONE";
    flow.factors = [];
    delete flow.skippable;
    delete flow.enrollment;
    delete flow.passkeyRequestOptions;
    delete flow.passkeyCreationOptions;
    const recoveryCodes = held.codes.splice(0);
    const answer: AdvanceFlowResponse = { flow: { ...flow }, ...(recoveryCodes.length > 0 && { recoveryCodes }) };
    if (provesAddress(flow.intent) || flow.intent === "FLOW_INTENT_LINK_IDENTITY") {
      return { ...answer, result: { user: this.wireUser() } };
    }
    this.recent = true;
    if (flow.intent === "FLOW_INTENT_REAUTHENTICATE") {
      const { accessToken, accessTokenExpireTime } = this.tokens();
      return {
        ...answer,
        result: { user: this.wireUser(), session: { name: sessionName }, accessToken, accessTokenExpireTime },
      };
    }
    if (flow.approvedElsewhere) {
      held.uncollected = true;
      return answer;
    }
    return { ...answer, result: this.result() };
  }

  /** The user's addresses: the one it signed in with until it has others. */
  private emails(): UserEmail[] {
    if (!this.user.emails.some((email) => email.address === this.email)) {
      this.user.emails = [
        {
          name: `${userName}/emails/e1`,
          address: this.email,
          verifyTime: "2026-12-01T09:00:00Z",
          primary: true,
        },
      ];
    }
    return this.user.emails;
  }

  private wireUser(full = false): User {
    const { user } = this;
    return {
      name: userName,
      email: this.email,
      emailVerifyTime: "2026-12-01T09:00:00Z",
      ...(full && {
        emails: this.emails().map((email) => ({ ...email })),
        credentials: {
          passwordSet: user.password !== "",
          totpEnrolled: user.totp,
          passkeyCount: user.passkeys.length,
          recoveryCodesRemaining: user.recoveryCodes.length,
          socialProviders: user.identities.map((identity) => identity.provider ?? ""),
          mfaEnrolled: user.totp,
        },
      }),
    };
  }

  private result(): SignInResult {
    this.counter++;
    this.rotatedAt = 0;
    this.revoked = false;
    return {
      user: this.wireUser(),
      userCreated: this.userCreated,
      session: { name: sessionName },
      ...this.tokens(),
    };
  }
}
