import { type Api, createApi } from "./api.js";
import { type ProjectConfig, type ProjectConfigOverrides, defaultProjectConfig, mergeProjectConfig } from "./config.js";
import { EmailauthnError, notSignedIn } from "./errors.js";
import type { BackendExchange } from "./exchange.js";
import { type FlowBackend, productBackend } from "./flow/backend.js";
import { SessionManager } from "./session.js";
import { type TokenStorage, localStorageStorage, memoryStorage, sessionStorageStorage } from "./storage.js";

export interface EmailauthnOptions {
  /** The instance's public URL plus `/api`, such as `https://auth.example.com/api`. */
  baseUrl: string;
  /** A publishable key, `ea_pk_…`. Never a secret key. */
  publishableKey: string;
  /**
   * Where the refresh token is kept: `"local"` (the default) is `localStorage`, shared by every tab;
   * `"memory"` ends the session with the page. The access token is only ever in memory.
   */
  storage?: "local" | "memory" | TokenStorage;
  /** Hand new sessions to your backend, which keeps the refresh token; `storage` is then unused. */
  exchange?: BackendExchange;
  /** Names the `localStorage` entry and the channel between tabs. Defaults to one per `baseUrl`. */
  storageKey?: string;
  /** Replaces, field by field, what the instance reports about the project. */
  config?: ProjectConfigOverrides;
  fetch?: typeof globalThis.fetch;
}

export interface Emailauthn {
  readonly options: Readonly<EmailauthnOptions>;
  readonly api: Api;
  readonly session: SessionManager;
  /** What the sign-in flow calls: `emailauthn.v1` with this client's key, ending in this client's session. */
  readonly flowBackend: FlowBackend;
  /**
   * The same calls with the signed-in user's access token: the flows a user starts for itself, to prove
   * who it is again, to verify an address, or to link a social account.
   */
  readonly userFlowBackend: FlowBackend;
  /** `GetProjectConfig`, fetched once. An instance that cannot answer is asked again the next time. */
  config(): Promise<ProjectConfig>;
  /** Calls an `emailauthn.v1` procedure as the signed-in user, with its access token: the self-service RPCs. */
  asUser<Response>(procedure: string, request: object): Promise<Response>;
}

const clients = new Map<string, Emailauthn>();
const defaultListeners = new Set<() => void>();
let fallback: Emailauthn | null = null;

/**
 * The client for one instance and key. A second call with the same `baseUrl`, `publishableKey`, and
 * `storageKey` answers the first call's client, so every element and hook of a page shares one session.
 */
export function createEmailauthn(options: EmailauthnOptions): Emailauthn {
  const baseUrl = options.baseUrl.replace(/\/+$/, "");
  const storageKey = options.storageKey ?? `auth-session:${baseUrl}`;
  const id = [baseUrl, options.publishableKey, storageKey].join("\n");
  const existing = clients.get(id);
  if (existing) return existing;

  const api = createApi({
    baseUrl,
    publishableKey: options.publishableKey,
    ...(options.fetch && { fetch: options.fetch }),
  });
  const storage =
    typeof options.storage === "object"
      ? options.storage
      : options.storage === "memory" || options.exchange
        ? memoryStorage()
        : localStorageStorage(storageKey);
  const session = new SessionManager({ api, storage, exchange: options.exchange, name: storageKey });
  // Out of `localStorage`, the flow in progress is kept for the tab alone: enough to come back from a social provider.
  const heldFlow =
    options.storage === undefined || options.storage === "local"
      ? localStorageStorage(`${storageKey}:flow`)
      : sessionStorageStorage(`${storageKey}:flow`);
  const product = productBackend(api, session, heldFlow);
  let config: Promise<ProjectConfig> | undefined;
  const fetchConfig = (): Promise<ProjectConfig> => {
    config ??= product.config().then(
      (fetched) => mergeProjectConfig(fetched, options.config),
      (error: unknown) => {
        config = undefined;
        console.error("The project's config could not be fetched; the sign-in UI assumes email codes.", error);
        return mergeProjectConfig(defaultProjectConfig, options.config);
      },
    );
    return config;
  };
  const client: Emailauthn = {
    options: { ...options, baseUrl, storageKey },
    api,
    session,
    flowBackend: { ...product, config: fetchConfig },
    userFlowBackend: { ...productBackend(api, session, heldFlow, true), config: fetchConfig },
    config: fetchConfig,
    asUser: async (procedure, request) => {
      const call = async (forceRefresh: boolean) => {
        const bearer = await session.getAccessToken({ forceRefresh });
        if (!bearer) throw notSignedIn();
        return api.call<never>(procedure, request, { bearer });
      };
      return call(false).catch((error: unknown) => {
        if (EmailauthnError.from(error).code !== "unauthenticated" || session.getState().status !== "signed-in")
          throw error;
        return call(true);
      });
    },
  };
  clients.set(id, client);
  return client;
}

/** Creates the client that elements with no `base-url` and `publishable-key` of their own use. */
export function configure(options: EmailauthnOptions): Emailauthn {
  fallback = createEmailauthn(options);
  for (const listener of [...defaultListeners]) listener();
  return fallback;
}

export function defaultClient(): Emailauthn | null {
  return fallback;
}

export function onDefaultClient(listener: () => void): () => void {
  defaultListeners.add(listener);
  return () => {
    defaultListeners.delete(listener);
  };
}
