import { hostOf } from "~/data/format";
import {
  DatabaseChoice,
  Mode,
  Runtime,
  TargetKind,
  Tls,
  type License,
} from "~/gen/emailauthn/setup/v1/setup_pb";
import type { GetSetupResponse } from "~/gen/emailauthn/setup/v1/setup_service_pb";
import { providers } from "~/settings/providers";
import { databaseOf, NAMES, settingOf, tlsOf, valueOf, type Answers, type StepId } from "./model";

const RETENTION = "EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS";

export const STEP_TITLES: Record<StepId, string> = {
  license: "License",
  mode: "Mode",
  path: "Path",
  agent: "Your agent",
  url: "URL and HTTPS",
  database: "Database",
  email: "System email",
  admin: "Instance admin",
  security: "Security log",
  review: "Review",
  files: "Files",
};

export const WAY_TITLES = {
  manual: "Manual",
  iac: "Infrastructure as code",
  agent: "AI-assisted",
} as const;

export const MODE_TITLES: Record<Mode, string> = {
  [Mode.UNSPECIFIED]: "",
  [Mode.LOCAL]: "Local mode",
  [Mode.PRODUCTION]: "Production or staging",
};

export const DATABASE_TITLES: Record<DatabaseChoice, string> = {
  [DatabaseChoice.UNSPECIFIED]: "",
  [DatabaseChoice.COMPOSE]: "PostgreSQL in the Compose file",
  [DatabaseChoice.EXTERNAL]: "A PostgreSQL I run",
};

export const TLS_TITLES: Record<Tls, string> = {
  [Tls.UNSPECIFIED]: "",
  [Tls.CADDY]: "Caddy",
  [Tls.PROXY]: "A reverse proxy I run",
};

export function licenseTitle(setup: GetSetupResponse, license: License): string {
  return setup.licenses.find((option) => option.license === license)?.title ?? "";
}

function providerTitle(kind: string): string {
  return providers.find((spec) => spec.kind === kind)?.label ?? kind;
}

export function targetOf(setup: GetSetupResponse, kind: TargetKind) {
  return setup.targets.find((target) => target.kind === kind);
}

function runtimeKind(runtime: Runtime): TargetKind {
  return runtime === Runtime.SYSTEMD ? TargetKind.SYSTEMD : TargetKind.COMPOSE;
}

function pathSummary(setup: GetSetupResponse, answers: Answers): string {
  switch (answers.way) {
    case "agent":
      return WAY_TITLES.agent;
    case "iac": {
      const titles = setup.targets
        .filter((target) => answers.targets.includes(target.kind))
        .map((target) => target.title);
      return titles.length > 0 ? `IaC: ${titles.join(", ")}` : "IaC, no deployment files";
    }
    default:
      return `${WAY_TITLES.manual}, ${targetOf(setup, runtimeKind(answers.runtime))?.title ?? ""}`;
  }
}

export function summaryOf(step: StepId, setup: GetSetupResponse, answers: Answers): string {
  switch (step) {
    case "license":
      return licenseTitle(setup, answers.license);
    case "mode":
      return MODE_TITLES[answers.mode];
    case "path":
      return pathSummary(setup, answers);
    case "url":
      return `${hostOf(valueOf(answers, NAMES.publicUrl))}, ${tlsOf(answers) === Tls.CADDY ? "Caddy" : "your proxy"}`;
    case "database":
      return databaseOf(answers) === DatabaseChoice.COMPOSE
        ? "In the Compose file"
        : "Your PostgreSQL";
    case "email":
      return providerTitle(valueOf(answers, NAMES.emailKind));
    case "admin": {
      const [first, ...rest] = valueOf(answers, NAMES.admins)
        .split(",")
        .map((address) => address.trim())
        .filter(Boolean);
      return rest.length > 0 ? `${first} and ${rest.length} more` : (first ?? "");
    }
    case "security": {
      const fallback = settingOf(setup.settings, RETENTION)?.defaultValue;
      return `Kept ${valueOf(answers, RETENTION) || fallback} days`;
    }
    default:
      return "";
  }
}
