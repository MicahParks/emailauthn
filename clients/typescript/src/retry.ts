import { Code, ConnectError, type Interceptor } from "@connectrpc/connect";
import { reasonOf } from "./errors.js";
import { ErrorReason } from "./gen/emailauthn/v1/error_reason_pb.js";
import { RetryInfoSchema } from "./gen/google/rpc/error_details_pb.js";

export const defaultMaxRetries = 2;
export const defaultMaxRetryDelayMs = 2000;

const maxJitterMs = 100;

export function retryRateLimited(maxRetries: number, maxRetryDelayMs: number): Interceptor {
  return (next) => async (request) => {
    for (let retries = 0; ; retries++) {
      try {
        return await next(request);
      } catch (error) {
        const delay = request.stream ? undefined : rateLimitDelayMs(error, maxRetryDelayMs);
        if (delay === undefined || retries >= maxRetries) {
          throw error;
        }
        await sleep(delay + Math.random() * maxJitterMs, request.signal).catch(() => {
          throw error;
        });
      }
    }
  };
}

function rateLimitDelayMs(error: unknown, maxRetryDelayMs: number): number | undefined {
  if (!(error instanceof ConnectError) || error.code !== Code.ResourceExhausted) {
    return undefined;
  }
  if (reasonOf(error) !== ErrorReason.RATE_LIMITED) {
    return undefined;
  }
  const delay = error.findDetails(RetryInfoSchema)[0]?.retryDelay;
  if (!delay) {
    return undefined;
  }
  const ms = Math.max(Number(delay.seconds) * 1000 + delay.nanos / 1e6, 0);
  return ms <= maxRetryDelayMs ? ms : undefined;
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(signal.reason);
      return;
    }
    const abort = () => {
      clearTimeout(timer);
      reject(signal.reason);
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", abort);
      resolve();
    }, ms);
    signal.addEventListener("abort", abort, { once: true });
  });
}
