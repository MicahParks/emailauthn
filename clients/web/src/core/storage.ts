export type MaybePromise<T> = T | Promise<T>;

/** Where a session's refresh token is kept between page loads. */
export interface TokenStorage {
  /** True when every tab of the origin reads the same value; the session manager then coordinates tabs. */
  readonly shared: boolean;
  get(): MaybePromise<string | null>;
  set(refreshToken: string): MaybePromise<void>;
  remove(): MaybePromise<void>;
}

export function memoryStorage(): TokenStorage {
  let value: string | null = null;
  return {
    shared: false,
    get: () => value,
    set: (refreshToken) => {
      value = refreshToken;
    },
    remove: () => {
      value = null;
    },
  };
}

type StorageLike = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export function browserStorage(name: "localStorage" | "sessionStorage"): StorageLike | null {
  try {
    return globalThis[name] ?? null;
  } catch {
    return null;
  }
}

/**
 * Keeps the refresh token in `localStorage` under `key`. Where the browser offers none (a sandboxed frame,
 * blocked storage, a server render) or refuses a write, the token stays in memory for the page's life.
 */
export function localStorageStorage(
  key: string,
  storage: StorageLike | null = browserStorage("localStorage"),
): TokenStorage {
  return webStorage(key, storage, true);
}

/**
 * Keeps a value in `sessionStorage` under `key`: one tab's, kept while the tab leaves the page and comes
 * back, as a social sign-in does. In memory where the browser offers none.
 */
export function sessionStorageStorage(
  key: string,
  storage: StorageLike | null = browserStorage("sessionStorage"),
): TokenStorage {
  return webStorage(key, storage, false);
}

function webStorage(key: string, storage: StorageLike | null, everyTab: boolean): TokenStorage {
  const memory = memoryStorage();
  if (!storage) return memory;
  let usable = true;
  return {
    get shared() {
      return everyTab && usable;
    },
    get: () => (usable ? storage.getItem(key) : memory.get()),
    set: (value) => {
      if (usable) {
        try {
          storage.setItem(key, value);
          return;
        } catch {
          usable = false;
        }
      }
      return memory.set(value);
    },
    remove: () => {
      void memory.remove();
      try {
        storage.removeItem(key);
      } catch {
        usable = false;
      }
    },
  };
}
