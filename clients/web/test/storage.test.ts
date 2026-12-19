import { describe, expect, test } from "vitest";
import { localStorageStorage, memoryStorage } from "../src/core/storage.js";

function fakeStorage(overrides: Partial<Storage> = {}) {
  const items = new Map<string, string>();
  return {
    items,
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    removeItem: (key: string) => void items.delete(key),
    ...overrides,
  };
}

describe("memoryStorage", () => {
  test("keeps one value for the page and shares it with no tab", () => {
    const storage = memoryStorage();
    expect(storage.shared).toBe(false);
    expect(storage.get()).toBeNull();
    void storage.set("ea_rt_1");
    expect(storage.get()).toBe("ea_rt_1");
    void storage.remove();
    expect(storage.get()).toBeNull();
  });
});

describe("localStorageStorage", () => {
  test("reads and writes its key", () => {
    const backing = fakeStorage();
    const storage = localStorageStorage("auth-session:test", backing);

    expect(storage.shared).toBe(true);
    void storage.set("ea_rt_1");
    expect(backing.items.get("auth-session:test")).toBe("ea_rt_1");
    expect(storage.get()).toBe("ea_rt_1");
    void storage.remove();
    expect(backing.items.size).toBe(0);
    expect(storage.get()).toBeNull();
  });

  test("is memory where the browser offers no storage", () => {
    const storage = localStorageStorage("auth-session:test", null);

    void storage.set("ea_rt_1");
    expect(storage.shared).toBe(false);
    expect(storage.get()).toBe("ea_rt_1");
  });

  test("falls back to memory, unshared, when a write is refused", () => {
    const backing = fakeStorage({
      setItem: () => {
        throw new DOMException("full", "QuotaExceededError");
      },
    });
    const storage = localStorageStorage("auth-session:test", backing);

    void storage.set("ea_rt_1");
    expect(storage.shared).toBe(false);
    expect(storage.get()).toBe("ea_rt_1");
    void storage.remove();
    expect(storage.get()).toBeNull();
  });
});
