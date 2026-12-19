import { EmailauthnError, errorFromResponse } from "./errors.js";
import {
  type AdvanceFlowRequest,
  type AdvanceFlowResponse,
  type CreateFlowRequest,
  type CreateFlowResponse,
  type GetFlowRequest,
  type GetFlowResponse,
  type GetProjectConfigResponse,
  type RefreshSessionRequest,
  type RefreshSessionResponse,
  type RevokeSessionRequest,
  type RevokeSessionResponse,
  type VerifyEmailLinkRequest,
  type VerifyEmailLinkResponse,
  procedures,
} from "./wire.js";

export const defaultMaxRetries = 2;
export const defaultMaxRetryDelayMs = 2000;

const maxJitterMs = 100;

export interface ApiOptions {
  baseUrl: string;
  publishableKey: string;
  fetch?: typeof globalThis.fetch;
  maxRetries?: number;
  maxRetryDelayMs?: number;
}

export interface CallOptions {
  signal?: AbortSignal;
  keepalive?: boolean;
  /** Sent in place of the publishable key: a user's access token, for the RPCs a user calls for itself. */
  bearer?: string;
}

export interface Api {
  createFlow(request: CreateFlowRequest, options?: CallOptions): Promise<CreateFlowResponse>;
  getFlow(request: GetFlowRequest, options?: CallOptions): Promise<GetFlowResponse>;
  advanceFlow(request: AdvanceFlowRequest, options?: CallOptions): Promise<AdvanceFlowResponse>;
  verifyEmailLink(request: VerifyEmailLinkRequest, options?: CallOptions): Promise<VerifyEmailLinkResponse>;
  refreshSession(request: RefreshSessionRequest, options?: CallOptions): Promise<RefreshSessionResponse>;
  revokeSession(request: RevokeSessionRequest, options?: CallOptions): Promise<RevokeSessionResponse>;
  getProjectConfig(options?: CallOptions): Promise<GetProjectConfigResponse>;
  /** Any `emailauthn.v1` procedure by name, such as `emailauthn.v1.UserEmailService/ListUserEmails`. */
  call<Response>(procedure: string, request: object, options?: CallOptions): Promise<Response>;
}

export function createApi(options: ApiOptions): Api {
  const base = options.baseUrl.replace(/\/+$/, "");
  const maxRetries = options.maxRetries ?? defaultMaxRetries;
  const maxRetryDelayMs = options.maxRetryDelayMs ?? defaultMaxRetryDelayMs;

  const send = async (procedure: string, request: object, call: CallOptions): Promise<unknown> => {
    const fetchImpl = options.fetch ?? globalThis.fetch;
    let response: Response;
    try {
      response = await fetchImpl(`${base}/${procedure}`, {
        method: "POST",
        headers: {
          Authorization: `Bearer ${call.bearer ?? options.publishableKey}`,
          "Connect-Protocol-Version": "1",
          "Content-Type": "application/json",
        },
        body: JSON.stringify(request),
        credentials: "omit",
        ...(call.signal && { signal: call.signal }),
        ...(call.keepalive && { keepalive: true }),
      });
    } catch (error) {
      if (call.signal?.aborted) throw error;
      throw new EmailauthnError({
        code: "unavailable",
        message: "The request did not reach the server.",
        cause: error,
      });
    }
    const body: unknown = await response.json().catch(() => undefined);
    if (!response.ok) throw errorFromResponse(response.status, body);
    return body ?? {};
  };

  const call = async <Response>(procedure: string, request: object, call: CallOptions = {}): Promise<Response> => {
    for (let retries = 0; ; retries++) {
      try {
        return (await send(procedure, request, call)) as Response;
      } catch (error) {
        const delay = rateLimitDelayMs(error, maxRetryDelayMs);
        if (delay === undefined || retries >= maxRetries) throw error;
        await sleep(delay + Math.random() * maxJitterMs, call.signal).catch(() => {
          throw error;
        });
      }
    }
  };

  return {
    createFlow: (request, options) => call(procedures.createFlow, request, options),
    getFlow: (request, options) => call(procedures.getFlow, request, options),
    advanceFlow: (request, options) => call(procedures.advanceFlow, request, options),
    verifyEmailLink: (request, options) => call(procedures.verifyEmailLink, request, options),
    refreshSession: (request, options) => call(procedures.refreshSession, request, options),
    revokeSession: (request, options) => call(procedures.revokeSession, request, options),
    getProjectConfig: (options) => call(procedures.getProjectConfig, {}, options),
    call,
  };
}

function rateLimitDelayMs(error: unknown, maxRetryDelayMs: number): number | undefined {
  if (!(error instanceof EmailauthnError) || error.reason !== "RATE_LIMITED") return undefined;
  const delay = error.retryDelayMs;
  return delay !== undefined && delay <= maxRetryDelayMs ? Math.max(delay, 0) : undefined;
}

function sleep(ms: number, signal: AbortSignal | undefined): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const abort = () => {
      clearTimeout(timer);
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", abort);
      resolve();
    }, ms);
    signal?.addEventListener("abort", abort, { once: true });
  });
}
