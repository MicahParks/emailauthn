import type { Setting } from "~/gen/emailauthn/setup/v1/setup_pb";
import { NAMES, type Answers, type StepId } from "./model";

const STORAGE_KEY = "emailauthn-setup";

export type Saved = {
  version: string;
  loadedFrom: string;
  answers: Answers;
  done: StepId[];
  secrets: string[];
  downloaded: boolean;
};

function secretValues(answers: Answers, settings: Setting[]): Record<string, string> {
  const values: Record<string, string> = {
    [NAMES.licenseKey]: answers.licenseKey,
    [NAMES.postgresPassword]: answers.postgresPassword,
  };
  for (const setting of settings) {
    if (!setting.secret || setting.name === NAMES.licenseKey) continue;
    values[setting.name] =
      `${answers.variables[setting.name] ?? ""}\n${answers.localVariables[setting.name] ?? ""}`;
  }
  return values;
}

function changedSecrets(answers: Answers, base: Answers, settings: Setting[]): string[] {
  const now = secretValues(answers, settings);
  const before = secretValues(base, settings);
  return Object.keys(now).filter((name) => now[name] !== before[name]);
}

function withSecretsOf(answers: Answers, source: Answers | undefined, settings: Setting[]) {
  const variables = { ...answers.variables };
  const localVariables = { ...answers.localVariables };
  for (const setting of settings) {
    if (!setting.secret) continue;
    for (const [target, from] of [
      [variables, source?.variables],
      [localVariables, source?.localVariables],
    ] as const) {
      const value = from?.[setting.name];
      if (value) target[setting.name] = value;
      else delete target[setting.name];
    }
  }
  return {
    ...answers,
    licenseKey: source?.licenseKey ?? "",
    postgresPassword: source?.postgresPassword ?? "",
    variables,
    localVariables,
  };
}

export function save(
  state: { answers: Answers; done: StepId[]; forgotten: string[]; downloaded: boolean },
  base: Answers,
  settings: Setting[],
  version: string,
  loadedFrom: string,
): Saved {
  return {
    version,
    loadedFrom,
    answers: withSecretsOf(state.answers, undefined, settings),
    done: state.done,
    secrets: [...new Set([...state.forgotten, ...changedSecrets(state.answers, base, settings)])],
    downloaded: state.downloaded,
  };
}

export function restore(
  text: string | null,
  base: Answers,
  settings: Setting[],
  version: string,
  loadedFrom: string,
): Saved | undefined {
  if (!text) return undefined;
  let saved: Partial<Saved>;
  try {
    saved = JSON.parse(text) as Partial<Saved>;
  } catch {
    return undefined;
  }
  if (saved.version !== version || saved.loadedFrom !== loadedFrom) return undefined;
  if (!saved.answers || !Array.isArray(saved.done) || !Array.isArray(saved.secrets)) {
    return undefined;
  }
  return {
    version,
    loadedFrom,
    answers: withSecretsOf({ ...base, ...saved.answers }, base, settings),
    done: saved.done,
    secrets: saved.secrets,
    downloaded: saved.downloaded === true,
  };
}

export function readSaved(): string | null {
  try {
    return sessionStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

export function writeSaved(text: string | null): void {
  try {
    if (text === null) sessionStorage.removeItem(STORAGE_KEY);
    else sessionStorage.setItem(STORAGE_KEY, text);
  } catch {
    return;
  }
}
