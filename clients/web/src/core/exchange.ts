import type { SessionUser } from "./token.js";

export interface SessionTokens {
  accessToken: string;
  /** Epoch milliseconds. */
  accessTokenExpireTime: number;
  refreshToken: string;
}

/** What the backend lets the browser keep. A backend that keeps the whole session in its own cookie returns nothing. */
export interface BackendSession {
  accessToken?: string;
  /** RFC 3339, or epoch milliseconds. */
  accessTokenExpireTime?: string | number;
  user?: Partial<SessionUser>;
}

/** Hands a new session's tokens to the customer's backend, which keeps the refresh token out of the browser. */
export interface BackendExchange {
  signIn(tokens: SessionTokens): Promise<BackendSession | void>;
  /** The current session, refreshed when it needs to be; null when there is none. */
  refresh(): Promise<BackendSession | null>;
  signOut(): Promise<void>;
}

export interface BackendExchangeOptions {
  fetch?: typeof globalThis.fetch;
  headers?: Record<string, string>;
}

/**
 * A `BackendExchange` over three POSTs with the page's cookies: `endpoint` takes the new tokens as JSON,
 * `endpoint/refresh` answers the current session (401 when there is none), `endpoint/sign-out` ends it.
 */
export function backendExchange(endpoint: string, options: BackendExchangeOptions = {}): BackendExchange {
  const base = endpoint.replace(/\/+$/, "");
  const post = async (path: string, body?: object): Promise<Response> => {
    const fetchImpl = options.fetch ?? globalThis.fetch;
    return fetchImpl(base + path, {
      method: "POST",
      credentials: "include",
      headers: { ...(body && { "Content-Type": "application/json" }), ...options.headers },
      ...(body && { body: JSON.stringify(body) }),
    });
  };
  const session = async (response: Response): Promise<BackendSession> => {
    if (!response.ok) throw new Error(`The session endpoint answered ${response.status}.`);
    const body: unknown = await response.json().catch(() => undefined);
    return typeof body === "object" && body !== null ? (body as BackendSession) : {};
  };
  return {
    signIn: async (tokens) =>
      session(
        await post("", {
          accessToken: tokens.accessToken,
          accessTokenExpireTime: new Date(tokens.accessTokenExpireTime).toISOString(),
          refreshToken: tokens.refreshToken,
        }),
      ),
    refresh: async () => {
      const response = await post("/refresh");
      return response.status === 401 ? null : session(response);
    },
    signOut: async () => {
      await session(await post("/sign-out"));
    },
  };
}
