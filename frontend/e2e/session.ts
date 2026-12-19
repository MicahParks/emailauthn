import { mkdirSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";

import { test as base, type APIRequestContext } from "@playwright/test";

import { dashboard, dashboardContext, signIn } from "./api";

const DIR = resolve(tmpdir(), "emailauthn-e2e");
const LOCK = resolve(DIR, "sign-in.lock");
const LOCK_AGE = 60_000;
const SESSION_AGE = 7 * 60_000;

async function locked<T>(work: () => Promise<T>): Promise<T> {
  mkdirSync(DIR, { recursive: true });
  for (;;) {
    try {
      mkdirSync(LOCK);
      break;
    } catch {
      const held = statSync(LOCK, { throwIfNoEntry: false });
      if (held && Date.now() - held.mtimeMs > LOCK_AGE) {
        rmSync(LOCK, { recursive: true, force: true });
      }
      await new Promise((done) => setTimeout(done, 100));
    }
  }
  try {
    return await work();
  } finally {
    rmSync(LOCK, { recursive: true, force: true });
  }
}

export async function signedInContext(email: string): Promise<APIRequestContext> {
  const context = await dashboardContext();
  await locked(() => signIn(context, email));
  return context;
}

export async function signOut(context: APIRequestContext): Promise<void> {
  await dashboard(context, "SignInService/SignOut").catch(() => {});
  await context.dispose();
}

type SignedIn = (email: string) => Promise<string>;

export const test = base.extend<object, { signedIn: SignedIn }>({
  signedIn: [
    async ({}, use) => {
      const sessions = new Map<string, { path: Promise<string>; since: number }>();
      await use((email) => {
        const held = sessions.get(email);
        if (held && Date.now() - held.since < SESSION_AGE) return held.path;
        const path = (async () => {
          const file = resolve(DIR, `${process.pid}-${email}.json`);
          const context = await signedInContext(email);
          await context.storageState({ path: file });
          await context.dispose();
          return file;
        })();
        sessions.set(email, { path, since: Date.now() });
        path.catch(() => {
          if (sessions.get(email)?.path === path) sessions.delete(email);
        });
        return path;
      });
      for (const { path } of sessions.values()) {
        const file = await path;
        await signOut(await dashboardContext(file));
        rmSync(file, { force: true });
      }
    },
    { scope: "worker" },
  ],
});
