import type { Api } from "./api.js";
import { endsSession } from "./errors.js";
import type { BackendExchange, BackendSession, SessionTokens } from "./exchange.js";
import type { TokenStorage } from "./storage.js";
import { type SessionUser, noUser, readAccessToken } from "./token.js";
import { timestampMs } from "./wire.js";

export type SessionStatus = "loading" | "signed-in" | "signed-out";

export interface SessionState {
  readonly status: SessionStatus;
  readonly user: SessionUser | null;
  /** `projects/{project}/users/{user}/sessions/{session}` */
  readonly sessionName: string | null;
  /** Null while signed out, and when a backend exchange keeps the whole session in its own cookie. */
  readonly accessToken: string | null;
  /** Epoch milliseconds. */
  readonly accessTokenExpireTime: number | null;
}

const empty = { user: null, sessionName: null, accessToken: null, accessTokenExpireTime: null };

export const loadingState: SessionState = Object.freeze({ status: "loading", ...empty });
const signedOutState: SessionState = Object.freeze({ status: "signed-out", ...empty });

export interface SessionChannel {
  post(message: unknown): void;
  listen(listener: (message: unknown) => void): void;
  close(): void;
}

/** What the session manager needs from the page; replaced in tests. */
export interface SessionEnvironment {
  now(): number;
  random(): number;
  channel(name: string): SessionChannel | null;
  lock<T>(name: string, run: () => Promise<T>): Promise<T>;
  /** Calls back when the page is shown again or the network returns. */
  onWake(listener: () => void): () => void;
}

export function browserEnvironment(): SessionEnvironment {
  return {
    now: () => Date.now(),
    random: () => Math.random(),
    channel: (name) => {
      if (typeof BroadcastChannel === "undefined") return null;
      const channel = new BroadcastChannel(name);
      return {
        post: (message) => channel.postMessage(message),
        listen: (listener) => {
          channel.onmessage = (event) => listener(event.data);
        },
        close: () => channel.close(),
      };
    },
    lock: (name, run) => {
      const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
      return locks ? (locks.request(name, run) as Promise<Awaited<ReturnType<typeof run>>>) : run();
    },
    onWake: (listener) => {
      if (typeof document === "undefined") return () => undefined;
      const shown = () => {
        if (document.visibilityState === "visible") listener();
      };
      document.addEventListener("visibilitychange", shown);
      addEventListener("pageshow", listener);
      addEventListener("online", listener);
      return () => {
        document.removeEventListener("visibilitychange", shown);
        removeEventListener("pageshow", listener);
        removeEventListener("online", listener);
      };
    },
  };
}

export interface SessionManagerOptions {
  api: Api;
  storage: TokenStorage;
  exchange?: BackendExchange | undefined;
  /** Names the BroadcastChannel and the lock the tabs of one origin share. */
  name: string;
  env?: SessionEnvironment;
}

export interface GetAccessTokenOptions {
  forceRefresh?: boolean;
}

const maxLeadMs = 60_000;
const maxJitterMs = 5_000;
const maxTimerMs = 2 ** 31 - 1;
const retryDelaysMs = [1_000, 2_000, 4_000, 15_000, 30_000, 60_000];

/**
 * Holds one session for the page: the access token in memory, the refresh token in its storage. It rotates the
 * tokens shortly before the access token expires, and keeps every tab of the origin on the same session.
 */
export class SessionManager {
  private readonly api: Api;
  private readonly storage: TokenStorage;
  private readonly exchange: BackendExchange | undefined;
  private readonly name: string;
  private readonly env: SessionEnvironment;
  private readonly listeners = new Set<() => void>();
  private state: SessionState = loadingState;
  private started: Promise<void> | null = null;
  private refreshing: Promise<void> | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private channel: SessionChannel | null = null;
  private unwake: (() => void) | null = null;
  private generation = 0;
  private failures = 0;
  private leadMs = 0;

  constructor(options: SessionManagerOptions) {
    this.api = options.api;
    this.storage = options.storage;
    this.exchange = options.exchange;
    this.name = options.name;
    this.env = options.env ?? browserEnvironment();
  }

  readonly getState = (): SessionState => this.state;

  /** Calls `listener` after every change of state, and restores the stored session on first use. */
  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    void this.start();
    return () => {
      this.listeners.delete(listener);
    };
  };

  /** Restores the stored session. Resolves once the state is known, or the first attempt to learn it failed. */
  start(): Promise<void> {
    this.started ??= this.restore();
    return this.started;
  }

  stop(): void {
    clearTimeout(this.timer);
    this.channel?.close();
    this.channel = null;
    this.unwake?.();
    this.unwake = null;
    this.started = null;
  }

  /**
   * A valid access token, refreshed first when it is about to expire; null when signed out. One that could not
   * be refreshed is answered for as long as it is good.
   */
  readonly getAccessToken = async (options: GetAccessTokenOptions = {}): Promise<string | null> => {
    const started = this.started !== null;
    await this.start();
    if (options.forceRefresh && started) await this.forced();
    else if (this.state.status !== "signed-out" && !this.fresh()) {
      await this.run(false).catch((error: unknown) => {
        if (!this.usable()) throw error;
      });
    }
    return this.state.accessToken;
  };

  /** `fetch` with the access token as a bearer token; a 401 refreshes the session and sends the request once more. */
  readonly fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const send = (token: string | null): Promise<Response> => {
      const request = new Request(input instanceof Request ? input.clone() : input, init);
      if (token) request.headers.set("Authorization", `Bearer ${token}`);
      return globalThis.fetch(request);
    };
    const token = await this.getAccessToken();
    const response = await send(token);
    if (response.status !== 401 || !token) return response;
    const next = await this.getAccessToken({ forceRefresh: true });
    return next && next !== token ? send(next) : response;
  };

  readonly refresh = (): Promise<void> => (this.started ? this.forced() : this.start());

  /** Makes a session a flow finished with the page's session. A reauthentication carries no refresh token and keeps the stored one. */
  async adopt(tokens: SessionTokens, user: SessionUser | null = null): Promise<void> {
    await this.start();
    await this.refreshing?.catch(() => undefined);
    this.generation++;
    if (this.exchange && tokens.refreshToken) {
      const session = (await this.exchange.signIn(tokens)) ?? {};
      this.signedIn(session, user ?? readAccessToken(tokens.accessToken)?.user ?? null);
    } else {
      if (tokens.refreshToken) await this.storage.set(tokens.refreshToken);
      this.signedIn(tokens, user);
    }
    this.failures = 0;
    this.broadcast();
  }

  /** Forgets the session in every tab and revokes it. */
  readonly signOut = async (): Promise<void> => {
    await this.start();
    await this.refreshing?.catch(() => undefined);
    if (this.exchange) {
      await this.exchange.signOut();
      this.signedOut();
      this.broadcast();
      return;
    }
    const refreshToken = await this.storage.get();
    await this.storage.remove();
    this.signedOut();
    this.broadcast();
    if (refreshToken) await this.api.revokeSession({ refreshToken }, { keepalive: true }).catch(() => undefined);
  };

  private get shared(): boolean {
    return this.exchange !== undefined || this.storage.shared;
  }

  private async restore(): Promise<void> {
    if (this.shared) {
      this.channel = this.env.channel(this.name);
      this.channel?.listen((message) => this.receive(message));
    }
    this.unwake = this.env.onWake(() => void this.wake());
    await this.run(false).catch(() => undefined);
  }

  private async forced(): Promise<void> {
    const before = this.state.accessToken;
    if (this.refreshing) {
      await this.refreshing.catch(() => undefined);
      if (this.state.accessToken !== before) return;
    }
    await this.run(true);
  }

  private run(force: boolean): Promise<void> {
    this.refreshing ??= this.attempt(force).finally(() => {
      this.refreshing = null;
    });
    return this.refreshing;
  }

  private async attempt(force: boolean): Promise<void> {
    const generation = this.generation;
    clearTimeout(this.timer);
    try {
      await this.env.lock(`${this.name}:refresh`, () => this.rotate(force, generation));
      this.failures = 0;
      this.schedule();
    } catch (error) {
      if (generation !== this.generation) return;
      if (endsSession(error)) {
        await this.storage.remove();
        this.signedOut();
        this.broadcast();
        return;
      }
      const delay = retryDelaysMs[Math.min(this.failures, retryDelaysMs.length - 1)]!;
      this.failures++;
      this.timer = setTimeout(() => void this.run(false).catch(() => undefined), delay);
      throw error;
    }
  }

  private async rotate(force: boolean, generation: number): Promise<void> {
    if (!force && this.fresh()) return;
    if (this.exchange) {
      const session = await this.exchange.refresh();
      if (generation !== this.generation) return;
      if (session) this.signedIn(session, this.state.user);
      else this.signedOut();
      this.broadcast();
      return;
    }
    const refreshToken = await this.storage.get();
    if (!refreshToken) {
      if (generation === this.generation) this.signedOut();
      return;
    }
    const response = await this.api.refreshSession({ refreshToken });
    if (generation !== this.generation) return;
    if (response.refreshToken) await this.storage.set(response.refreshToken);
    this.signedIn(response, null);
    this.broadcast();
  }

  private fresh(): boolean {
    const { status, accessTokenExpireTime } = this.state;
    if (status !== "signed-in") return false;
    return accessTokenExpireTime === null || accessTokenExpireTime - this.env.now() > this.leadMs;
  }

  /** True while the token at hand is still good, though it is due for a refresh. */
  private usable(): boolean {
    const { accessToken, accessTokenExpireTime } = this.state;
    return accessToken !== null && (accessTokenExpireTime ?? 0) > this.env.now();
  }

  private signedIn(session: BackendSession, fallback: SessionUser | null): void {
    const accessToken = session.accessToken || null;
    const claims = accessToken ? readAccessToken(accessToken) : null;
    const expire = session.accessTokenExpireTime;
    const known = claims?.user ?? fallback;
    this.apply({
      status: "signed-in",
      user: known || session.user ? { ...noUser, ...known, ...session.user } : null,
      sessionName: claims?.sessionName || null,
      accessToken,
      accessTokenExpireTime: accessToken
        ? ((typeof expire === "number" ? expire : timestampMs(expire)) ?? claims?.expireTime ?? null)
        : null,
    });
  }

  private signedOut(): void {
    this.generation++;
    this.apply(signedOutState);
  }

  private apply(state: SessionState): void {
    const expire = state.accessTokenExpireTime;
    this.leadMs = expire === null ? 0 : Math.min(maxLeadMs, Math.max(expire - this.env.now(), 0) / 4);
    if (state !== this.state) {
      this.state = state;
      for (const listener of [...this.listeners]) listener();
    }
    this.schedule();
  }

  private schedule(): void {
    clearTimeout(this.timer);
    const expire = this.state.accessTokenExpireTime;
    if (this.state.status !== "signed-in" || expire === null) return;
    const jitter = this.env.random() * Math.min(maxJitterMs, this.leadMs / 2);
    const delay = Math.max(expire - this.leadMs + jitter - this.env.now(), 0);
    this.timer = setTimeout(() => void this.run(false).catch(() => undefined), Math.min(delay, maxTimerMs));
  }

  private broadcast(): void {
    this.channel?.post({ session: this.state });
  }

  private receive(data: unknown): void {
    const state = (data as { session?: SessionState } | null)?.session;
    if (state?.status === "signed-in") this.apply({ ...state });
    else if (state?.status === "signed-out") this.signedOut();
  }

  private async wake(): Promise<void> {
    if (this.refreshing) return;
    const { status } = this.state;
    if (this.exchange) {
      if (status === "signed-out") return;
    } else if (status === "signed-in" && !(await this.storage.get())) {
      this.signedOut();
      return;
    }
    if (!this.fresh() && (status !== "signed-out" || this.shared)) await this.run(false).catch(() => undefined);
  }
}
