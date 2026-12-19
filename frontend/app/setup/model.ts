import type { MessageInitShape } from "@bufbuild/protobuf";
import { FREE_LICENSE_VALUES, LICENSE_VARIABLES } from "~/dashboard/licenseVariables";
import { sentence } from "~/data/format";
import {
  DatabaseChoice,
  License,
  Mode,
  Path,
  Runtime,
  Section,
  TargetKind,
  Tls,
  type Draft,
  type DraftSchema,
  type Setting,
} from "~/gen/emailauthn/setup/v1/setup_pb";

export type StepId =
  | "license"
  | "mode"
  | "path"
  | "agent"
  | "url"
  | "database"
  | "email"
  | "admin"
  | "security"
  | "review"
  | "files";

type Way = "manual" | "iac" | "agent";

export type Answers = {
  license: License;
  licenseKey: string;
  trialStart: string;
  mode: Mode;
  way: Way;
  runtime: Runtime;
  tls: Tls;
  database: DatabaseChoice;
  targets: TargetKind[];
  postgresPassword: string;
  bootstrapToken: boolean;
  variables: Record<string, string>;
  localVariables: Record<string, string>;
};

export type Issue = { step: StepId; field: string; text: string };

type Problem = { field: string; text: string };

export const NAMES = {
  mode: "EMAILAUTHN_MODE",
  licenseKey: LICENSE_VARIABLES.key,
  licenseFree: LICENSE_VARIABLES.free,
  trialStart: LICENSE_VARIABLES.trialStart,
  publicUrl: "EMAILAUTHN_PUBLIC_URL",
  clientIpHeader: "EMAILAUTHN_CLIENT_IP_HEADER",
  databaseUrl: "EMAILAUTHN_DATABASE_URL",
  admins: "EMAILAUTHN_ADMINS",
  adminMfa: "EMAILAUTHN_ADMIN_MFA",
  adminPassword: "EMAILAUTHN_ADMIN_PASSWORD",
  bootstrapToken: "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256",
  captchaProvider: "EMAILAUTHN_CAPTCHA_PROVIDER",
  captchaSecret: "EMAILAUTHN_CAPTCHA_SECRET",
  emailKind: "EMAILAUTHN_SYSTEM_EMAIL_KIND",
  fromAddress: "EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS",
  fromName: "EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME",
  replyTo: "EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO",
  smtpHost: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST",
  smtpPort: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT",
  smtpUsername: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME",
  smtpPassword: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD",
  sesRegion: "EMAILAUTHN_SYSTEM_EMAIL_SES_REGION",
  sesAccessKeyId: "EMAILAUTHN_SYSTEM_EMAIL_SES_ACCESS_KEY_ID",
  sesSecretAccessKey: "EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY",
  mailgunDomain: "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN",
  webhookUrl: "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL",
  webhookSecret: "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET",
  postgresPassword: "POSTGRES_PASSWORD",
} as const;

export const FIELDS = {
  license: "license",
  mode: "mode",
  path: "path",
  runtime: "runtime",
  targets: "targets",
  tls: "tls",
  database: "database",
  postgresPassword: "postgres_password",
} as const;

const FILE_SUFFIX = "_FILE";

const PROVIDER_KEYS: Record<string, string> = {
  resend: "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY",
  mailgun: "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY",
  sendgrid: "EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY",
  postmark: "EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN",
};

const PROVIDER_NEEDS: Record<string, string[]> = {
  ses: [NAMES.sesRegion],
  mailgun: [NAMES.mailgunDomain],
  smtp: [NAMES.smtpHost, NAMES.smtpPort],
};

const FIELD_STEPS: Record<string, StepId> = {
  [FIELDS.license]: "license",
  [FIELDS.mode]: "mode",
  [FIELDS.path]: "path",
  [FIELDS.runtime]: "path",
  [FIELDS.targets]: "path",
  [FIELDS.tls]: "url",
  [FIELDS.database]: "database",
  [FIELDS.postgresPassword]: "database",
};

const VARIABLE_STEPS: Record<string, StepId> = {
  [NAMES.publicUrl]: "url",
  [NAMES.clientIpHeader]: "url",
  [NAMES.databaseUrl]: "database",
  [NAMES.admins]: "admin",
  [NAMES.adminMfa]: "admin",
  [NAMES.adminPassword]: "admin",
};

const SECTION_STEPS: Partial<Record<Section, StepId>> = {
  [Section.LICENSE]: "license",
  [Section.SYSTEM_EMAIL]: "email",
  [Section.SECURITY_LOG]: "security",
};

const TARGET_ORDER = [
  TargetKind.COMPOSE,
  TargetKind.SYSTEMD,
  TargetKind.HELM,
  TargetKind.KUSTOMIZE,
  TargetKind.RENDER,
  TargetKind.FLY,
  TargetKind.CLOUD_RUN,
];

export function twin(name: string): string {
  return name + FILE_SUFFIX;
}

function baseName(field: string): string {
  return field.endsWith(FILE_SUFFIX) ? field.slice(0, -FILE_SUFFIX.length) : field;
}

function take(variables: Record<string, string>, name: string): string {
  const value = variables[name] ?? "";
  delete variables[name];
  return value;
}

export function initialAnswers(draft: Draft | undefined): Answers {
  const variables = { ...draft?.variables };
  const licenseKey = take(variables, NAMES.licenseKey);
  const free = take(variables, NAMES.licenseFree);
  const trialStart = take(variables, NAMES.trialStart);
  delete variables[NAMES.mode];
  let license = License.UNSPECIFIED;
  if (licenseKey !== "" || variables[twin(NAMES.licenseKey)]) license = License.COMMERCIAL;
  else if (free === FREE_LICENSE_VALUES.community) license = License.COMMUNITY;
  else if (free === FREE_LICENSE_VALUES.freeTrial) license = License.FREE_TRIAL;
  const mode = draft?.mode ?? Mode.UNSPECIFIED;
  const fresh = mode === Mode.UNSPECIFIED;
  return {
    license,
    licenseKey,
    trialStart: license === License.FREE_TRIAL ? trialStart : "",
    mode,
    way: draft?.path === Path.IAC ? "iac" : "manual",
    runtime: draft?.runtime || Runtime.COMPOSE,
    tls: draft?.tls || (fresh ? Tls.CADDY : Tls.PROXY),
    database: draft?.database || DatabaseChoice.COMPOSE,
    targets: [...(draft?.targets ?? [])],
    postgresPassword: draft?.postgresPassword ?? "",
    bootstrapToken: draft?.bootstrapToken ?? false,
    variables: mode === Mode.LOCAL ? {} : variables,
    localVariables: mode === Mode.LOCAL ? variables : {},
  };
}

function variablesOf(answers: Answers): Record<string, string> {
  return answers.mode === Mode.LOCAL ? answers.localVariables : answers.variables;
}

export function valueOf(answers: Answers, name: string): string {
  return variablesOf(answers)[name] ?? "";
}

function given(answers: Answers, name: string): boolean {
  return valueOf(answers, name) !== "" || valueOf(answers, twin(name)) !== "";
}

export function withVariable(answers: Answers, name: string, value: string): Answers {
  const variables = { ...variablesOf(answers) };
  if (value === "") delete variables[name];
  else {
    variables[name] = value;
    delete variables[twin(name)];
  }
  return answers.mode === Mode.LOCAL
    ? { ...answers, localVariables: variables }
    : { ...answers, variables };
}

function outputs(answers: Answers): TargetKind[] {
  if (answers.mode !== Mode.PRODUCTION) return [TargetKind.COMPOSE];
  if (answers.way === "iac") return TARGET_ORDER.filter((kind) => answers.targets.includes(kind));
  return [answers.runtime === Runtime.SYSTEMD ? TargetKind.SYSTEMD : TargetKind.COMPOSE];
}

export function caddyAvailable(answers: Answers): boolean {
  const kinds = outputs(answers);
  return kinds.includes(TargetKind.COMPOSE) || kinds.includes(TargetKind.SYSTEMD);
}

export function composeDatabaseAvailable(answers: Answers): boolean {
  const kinds = outputs(answers);
  return kinds.length === 1 && kinds[0] === TargetKind.COMPOSE;
}

export function tlsOf(answers: Answers): Tls {
  return answers.tls === Tls.CADDY && caddyAvailable(answers) ? Tls.CADDY : Tls.PROXY;
}

export function databaseOf(answers: Answers): DatabaseChoice {
  return answers.database === DatabaseChoice.COMPOSE && composeDatabaseAvailable(answers)
    ? DatabaseChoice.COMPOSE
    : DatabaseChoice.EXTERNAL;
}

export function stepsOf(answers: Answers): StepId[] {
  if (answers.mode !== Mode.PRODUCTION) return ["license", "mode", "review", "files"];
  if (answers.way === "agent") return ["license", "mode", "path", "agent"];
  return [
    "license",
    "mode",
    "path",
    "url",
    "database",
    "email",
    "admin",
    "security",
    "review",
    "files",
  ];
}

export function reachable(answers: Answers, done: StepId[], step: StepId): boolean {
  const steps = stepsOf(answers);
  const index = steps.indexOf(step);
  return index >= 0 && steps.slice(0, index).every((earlier) => done.includes(earlier));
}

export function resumeAt(answers: Answers, done: StepId[]): StepId {
  const steps = stepsOf(answers);
  return steps.find((step) => !done.includes(step)) ?? steps[steps.length - 1];
}

export function loadedSteps(answers: Answers): StepId[] {
  if (answers.mode === Mode.UNSPECIFIED) return [];
  return stepsOf(answers).filter((step) => step !== "review" && step !== "files");
}

export function settingOf(settings: Setting[], name: string): Setting | undefined {
  return settings.find((setting) => setting.name === name);
}

export function settingTitle(settings: Setting[], name: string): string {
  if (name === NAMES.postgresPassword) return "PostgreSQL password";
  return settingOf(settings, name)?.title ?? name;
}

function stepOf(field: string, answers: Answers, settings: Setting[]): StepId {
  const name = baseName(field);
  const setting = settingOf(settings, name);
  let step: StepId | undefined = FIELD_STEPS[field];
  if (setting?.section === Section.LICENSE) step = "license";
  else if (!step && setting && answers.mode === Mode.PRODUCTION) {
    step = VARIABLE_STEPS[name] ?? SECTION_STEPS[setting.section];
  }
  return step && stepsOf(answers).includes(step) ? step : "review";
}

export function settingStep(name: string, answers: Answers, settings: Setting[]): StepId {
  return name === NAMES.postgresPassword ? "database" : stepOf(name, answers, settings);
}

export function settingAsked(name: string, answers: Answers, settings: Setting[]): boolean {
  if (!stepsOf(answers).includes(settingStep(name, answers, settings))) return false;
  if (name === NAMES.postgresPassword) return databaseOf(answers) === DatabaseChoice.COMPOSE;
  if (name === NAMES.licenseKey) return answers.license === License.COMMERCIAL;
  if (name === NAMES.webhookSecret && answers.mode === Mode.PRODUCTION) {
    return valueOf(answers, NAMES.webhookUrl) !== "";
  }
  return sent(answers, settings, name);
}

export function otherSettings(answers: Answers, settings: Setting[]): Setting[] {
  return settings.filter(
    (setting) =>
      setting.name !== NAMES.mode &&
      setting.section !== Section.LICENSE &&
      stepOf(setting.name, answers, settings) === "review",
  );
}

export function emailSettings(answers: Answers, settings: Setting[]): Setting[] {
  const kind = valueOf(answers, NAMES.emailKind);
  return settings.filter(
    (setting) =>
      setting.section === Section.SYSTEM_EMAIL &&
      setting.name !== NAMES.emailKind &&
      (setting.provider === "" || setting.provider === kind),
  );
}

export function leftToSecretsManager(answers: Answers, name: string): boolean {
  if (answers.mode !== Mode.PRODUCTION || answers.way !== "iac") return false;
  const kind = valueOf(answers, NAMES.emailKind);
  switch (name) {
    case NAMES.databaseUrl:
      return databaseOf(answers) === DatabaseChoice.EXTERNAL;
    case NAMES.smtpPassword:
      return kind === "smtp" && valueOf(answers, NAMES.smtpUsername) !== "";
    case NAMES.sesSecretAccessKey:
      return kind === "ses" && valueOf(answers, NAMES.sesAccessKeyId) !== "";
    case NAMES.captchaSecret: {
      const provider = valueOf(answers, NAMES.captchaProvider);
      return provider !== "" && provider !== "none";
    }
    default:
      return PROVIDER_KEYS[kind] === name;
  }
}

export function requiredNames(answers: Answers): string[] {
  if (answers.mode !== Mode.PRODUCTION) return [];
  const names: string[] = [NAMES.publicUrl, NAMES.admins, NAMES.emailKind, NAMES.fromAddress];
  if (databaseOf(answers) === DatabaseChoice.EXTERNAL) names.push(NAMES.databaseUrl);
  const kind = valueOf(answers, NAMES.emailKind);
  if (PROVIDER_KEYS[kind]) names.push(PROVIDER_KEYS[kind]);
  names.push(...(PROVIDER_NEEDS[kind] ?? []));
  return names.filter((name) => !leftToSecretsManager(answers, name));
}

function licenseIssues(answers: Answers): Problem[] {
  switch (answers.license) {
    case License.UNSPECIFIED:
      return [{ field: FIELDS.license, text: "Choose a license to continue." }];
    case License.COMMERCIAL:
      return given(answers, NAMES.licenseKey) || answers.licenseKey !== ""
        ? []
        : [
            {
              field: NAMES.licenseKey,
              text: "Enter your license key. Without one yet, start on Free Trial.",
            },
          ];
    default:
      return [];
  }
}

export function unanswered(step: StepId, answers: Answers): Issue[] {
  const problems: Problem[] = [];
  if (step === "license") problems.push(...licenseIssues(answers));
  if (step === "mode" && answers.mode === Mode.UNSPECIFIED) {
    problems.push({ field: FIELDS.mode, text: "Choose where it will run." });
  }
  return problems.map((problem) => ({ ...problem, step }));
}

function wording(field: string, text: string): string {
  const prefix = `${field}: `;
  if (!text.startsWith(prefix)) return sentence(text);
  const rest = text.slice(prefix.length);
  return sentence(rest.startsWith("is ") ? `${field} ${rest}` : rest);
}

export function issuesOf(problems: Problem[], answers: Answers, settings: Setting[]): Issue[] {
  return problems.map((problem) => ({
    step: stepOf(problem.field, answers, settings),
    field: baseName(problem.field),
    text: wording(problem.field, problem.text),
  }));
}

function licenseVariables(answers: Answers): Record<string, string> {
  switch (answers.license) {
    case License.COMMERCIAL:
      return answers.licenseKey === "" ? {} : { [NAMES.licenseKey]: answers.licenseKey };
    case License.COMMUNITY:
      return { [NAMES.licenseFree]: FREE_LICENSE_VALUES.community };
    case License.FREE_TRIAL:
      return answers.trialStart === ""
        ? { [NAMES.licenseFree]: FREE_LICENSE_VALUES.freeTrial }
        : {
            [NAMES.licenseFree]: FREE_LICENSE_VALUES.freeTrial,
            [NAMES.trialStart]: answers.trialStart,
          };
    default:
      return {};
  }
}

function sent(answers: Answers, settings: Setting[], name: string): boolean {
  const base = baseName(name);
  if (base === NAMES.mode) return false;
  if (name === twin(NAMES.licenseKey)) {
    return answers.license === License.COMMERCIAL && answers.licenseKey === "";
  }
  if (answers.mode !== Mode.PRODUCTION) return true;
  if (base === NAMES.databaseUrl) return databaseOf(answers) === DatabaseChoice.EXTERNAL;
  if (base === NAMES.clientIpHeader) return tlsOf(answers) === Tls.PROXY;
  const provider = settingOf(settings, base)?.provider ?? "";
  return provider === "" || provider === valueOf(answers, NAMES.emailKind);
}

export function draftOf(
  answers: Answers,
  settings: Setting[],
): MessageInitShape<typeof DraftSchema> {
  const all = { ...variablesOf(answers), ...licenseVariables(answers) };
  const variables: Record<string, string> = {};
  for (const name of Object.keys(all).sort()) {
    if (all[name].trim() !== "" && sent(answers, settings, name)) variables[name] = all[name];
  }
  if (answers.mode !== Mode.PRODUCTION) {
    return { mode: answers.mode, variables, bootstrapToken: answers.bootstrapToken };
  }
  const iac = answers.way === "iac";
  const database = databaseOf(answers);
  return {
    mode: Mode.PRODUCTION,
    path: iac ? Path.IAC : Path.MANUAL,
    runtime: iac ? Runtime.UNSPECIFIED : answers.runtime,
    tls: tlsOf(answers),
    database,
    targets: iac ? outputs(answers) : [],
    variables,
    postgresPassword: database === DatabaseChoice.COMPOSE ? answers.postgresPassword : "",
    bootstrapToken: answers.bootstrapToken,
  };
}
