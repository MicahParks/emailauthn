import { readFile, stat } from "node:fs/promises";
import { resolve } from "node:path";

import { expect } from "@playwright/test";

const BACKEND_LOG = resolve(import.meta.dirname, "../../.dev/backend.log");
const LOGGED_EMAIL =
  /msg="local mode: email logged, not sent" to=(\S+) subject=(?:"(?:[^"\\]|\\.)*"|\S+) code=(\d+) link="?([^\s"]*)/;

export async function logOffset(): Promise<number> {
  return (await stat(BACKEND_LOG)).size;
}

type Logged = { code: string; link: string };

async function loggedEmail(to: string, offset: number): Promise<Logged | undefined> {
  const log = (await readFile(BACKEND_LOG)).subarray(offset).toString("utf8");
  for (const line of log.split("\n").reverse()) {
    const match = LOGGED_EMAIL.exec(line);
    if (match && match[1] === to) return { code: match[2], link: match[3] };
  }
}

export async function sentEmail(to: string, offset: number): Promise<Logged> {
  let email: Logged | undefined;
  await expect
    .poll(async () => (email = await loggedEmail(to, offset)), {
      message: `the backend logs an email to ${to} with a sign-in code (just logs-backend)`,
    })
    .toBeDefined();
  return email!;
}

export async function sentCode(to: string, offset: number): Promise<string> {
  return (await sentEmail(to, offset)).code;
}

export function uniqueEmail(label: string): string {
  return `e2e-${label}-${crypto.randomUUID()}@example.com`;
}
