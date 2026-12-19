import { create } from "@bufbuild/protobuf";
import { expect, test } from "vitest";
import {
  DatabaseChoice,
  DraftSchema,
  License,
  Mode,
  Path,
  Runtime,
  Section,
  SettingSchema,
  TargetKind,
  Tls,
  type Setting,
} from "~/gen/emailauthn/setup/v1/setup_pb";
import {
  databaseOf,
  draftOf,
  FIELDS,
  initialAnswers,
  issuesOf,
  NAMES,
  reachable,
  resumeAt,
  settingAsked,
  stepsOf,
  tlsOf,
  twin,
  unanswered,
  withVariable,
  type Answers,
  type StepId,
} from "./model";
import { restore, save } from "./persist";

const RESEND_KEY = "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY";
const MAILGUN_KEY = "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY";
const RETENTION = "EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS";
const LOG_LEVEL = "EMAILAUTHN_LOG_LEVEL";

function setting(
  name: string,
  title: string,
  section: Section,
  more: { secret?: boolean; provider?: string } = {},
): Setting {
  return create(SettingSchema, { name, title, section, ...more });
}

const settings = [
  setting(NAMES.licenseKey, "License key", Section.LICENSE, { secret: true }),
  setting(NAMES.licenseFree, "Free license", Section.LICENSE),
  setting(NAMES.trialStart, "Free Trial start", Section.LICENSE),
  setting(NAMES.publicUrl, "Public URL", Section.INSTANCE),
  setting(NAMES.admins, "Instance admins", Section.ADMINS),
  setting(NAMES.databaseUrl, "Database URL", Section.DATABASE, { secret: true }),
  setting(NAMES.clientIpHeader, "Client IP header", Section.OTHER),
  setting(NAMES.emailKind, "Provider", Section.SYSTEM_EMAIL),
  setting(NAMES.fromAddress, "From address", Section.SYSTEM_EMAIL),
  setting(NAMES.replyTo, "Reply-to", Section.SYSTEM_EMAIL),
  setting(RESEND_KEY, "Resend API key", Section.SYSTEM_EMAIL, { secret: true, provider: "resend" }),
  setting(MAILGUN_KEY, "Mailgun API key", Section.SYSTEM_EMAIL, {
    secret: true,
    provider: "mailgun",
  }),
  setting(NAMES.mailgunDomain, "Mailgun domain", Section.SYSTEM_EMAIL, { provider: "mailgun" }),
  setting(RETENTION, "Retention in days", Section.SECURITY_LOG),
  setting(LOG_LEVEL, "Log level", Section.OTHER),
];

const fresh = initialAnswers(undefined);

function production(change: Partial<Answers> = {}, variables: Record<string, string> = {}) {
  return { ...fresh, license: License.COMMUNITY, mode: Mode.PRODUCTION, ...change, variables };
}

test("a fresh draft starts unanswered, with the recommended production choices ready", () => {
  expect(fresh).toMatchObject({
    license: License.UNSPECIFIED,
    mode: Mode.UNSPECIFIED,
    way: "manual",
    runtime: Runtime.COMPOSE,
    tls: Tls.CADDY,
    database: DatabaseChoice.COMPOSE,
    targets: [],
  });
});

test("a loaded draft's license comes out of its variables", () => {
  const cases: Record<string, { variables: Record<string, string>; want: Partial<Answers> }> = {
    "a key": {
      variables: { [NAMES.licenseKey]: "EMAILAUTHN-1.a.b" },
      want: { license: License.COMMERCIAL, licenseKey: "EMAILAUTHN-1.a.b" },
    },
    "a key in a file": {
      variables: { [twin(NAMES.licenseKey)]: "/run/secrets/key" },
      want: { license: License.COMMERCIAL, licenseKey: "" },
    },
    community: {
      variables: { [NAMES.licenseFree]: "community" },
      want: { license: License.COMMUNITY },
    },
    "a started trial": {
      variables: { [NAMES.licenseFree]: "free-trial", [NAMES.trialStart]: "2026-12-01" },
      want: { license: License.FREE_TRIAL, trialStart: "2026-12-01" },
    },
  };
  for (const [name, { variables, want }] of Object.entries(cases)) {
    const answers = initialAnswers(
      create(DraftSchema, {
        mode: Mode.PRODUCTION,
        variables: { ...variables, [NAMES.publicUrl]: "https://auth.example.com" },
      }),
    );
    expect(answers, name).toMatchObject({ ...want, tls: Tls.PROXY });
    expect(answers.variables[NAMES.licenseKey], name).toBeUndefined();
    expect(answers.variables[NAMES.licenseFree], name).toBeUndefined();
    expect(answers.variables[NAMES.publicUrl], name).toBe("https://auth.example.com");
  }
});

test("the steps follow the mode and the path", () => {
  const cases: Record<string, { answers: Answers; want: StepId[] }> = {
    unanswered: { answers: fresh, want: ["license", "mode", "review", "files"] },
    local: {
      answers: { ...fresh, mode: Mode.LOCAL },
      want: ["license", "mode", "review", "files"],
    },
    agent: { answers: production({ way: "agent" }), want: ["license", "mode", "path", "agent"] },
    manual: {
      answers: production(),
      want: [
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
      ],
    },
  };
  for (const [name, { answers, want }] of Object.entries(cases)) {
    expect(stepsOf(answers), name).toEqual(want);
  }
});

test("a step opens once every step before it is done", () => {
  const answers = production();
  expect(reachable(answers, ["license"], "mode")).toBe(true);
  expect(reachable(answers, ["license"], "path")).toBe(false);
  expect(reachable(answers, ["license", "mode"], "agent")).toBe(false);
  expect(resumeAt(answers, ["license", "mode", "url"])).toBe("path");
});

test("Caddy and the Compose PostgreSQL are offered only where the files can hold them", () => {
  const cases: Record<string, { change: Partial<Answers>; tls: Tls; database: DatabaseChoice }> = {
    "manual Compose": { change: {}, tls: Tls.CADDY, database: DatabaseChoice.COMPOSE },
    "manual systemd": {
      change: { runtime: Runtime.SYSTEMD },
      tls: Tls.CADDY,
      database: DatabaseChoice.EXTERNAL,
    },
    "IaC with no target": {
      change: { way: "iac" },
      tls: Tls.PROXY,
      database: DatabaseChoice.EXTERNAL,
    },
    "IaC with Compose": {
      change: { way: "iac", targets: [TargetKind.COMPOSE] },
      tls: Tls.CADDY,
      database: DatabaseChoice.COMPOSE,
    },
    "IaC with Compose and Helm": {
      change: { way: "iac", targets: [TargetKind.HELM, TargetKind.COMPOSE] },
      tls: Tls.CADDY,
      database: DatabaseChoice.EXTERNAL,
    },
    "IaC with Helm": {
      change: { way: "iac", targets: [TargetKind.HELM] },
      tls: Tls.PROXY,
      database: DatabaseChoice.EXTERNAL,
    },
  };
  for (const [name, { change, tls, database }] of Object.entries(cases)) {
    const answers = production(change);
    expect(tlsOf(answers), name).toBe(tls);
    expect(databaseOf(answers), name).toBe(database);
    expect(answers.tls, name).toBe(Tls.CADDY);
  }
});

test("a draft carries only what the choices leave in force", () => {
  const variables = {
    [NAMES.publicUrl]: "https://auth.example.com",
    [NAMES.databaseUrl]: "postgres://db.example.com/emailauthn",
    [NAMES.clientIpHeader]: "X-Real-IP",
    [NAMES.emailKind]: "resend",
    [RESEND_KEY]: "re_1",
    [MAILGUN_KEY]: "key-1",
    [NAMES.mode]: "production",
    [LOG_LEVEL]: "  ",
  };
  expect(draftOf(production({ postgresPassword: "kept" }, variables), settings)).toEqual({
    mode: Mode.PRODUCTION,
    path: Path.MANUAL,
    runtime: Runtime.COMPOSE,
    tls: Tls.CADDY,
    database: DatabaseChoice.COMPOSE,
    targets: [],
    variables: {
      [NAMES.licenseFree]: "community",
      [NAMES.publicUrl]: "https://auth.example.com",
      [NAMES.emailKind]: "resend",
      [RESEND_KEY]: "re_1",
    },
    postgresPassword: "kept",
    bootstrapToken: false,
  });

  const iac = production(
    { way: "iac", targets: [TargetKind.FLY, TargetKind.HELM], postgresPassword: "dropped" },
    variables,
  );
  expect(draftOf(iac, settings)).toMatchObject({
    path: Path.IAC,
    runtime: Runtime.UNSPECIFIED,
    tls: Tls.PROXY,
    database: DatabaseChoice.EXTERNAL,
    targets: [TargetKind.HELM, TargetKind.FLY],
    postgresPassword: "",
  });
  expect(draftOf(iac, settings).variables).toMatchObject({
    [NAMES.databaseUrl]: "postgres://db.example.com/emailauthn",
    [NAMES.clientIpHeader]: "X-Real-IP",
  });
});

test("the license choice becomes its variables", () => {
  const cases: Record<string, { change: Partial<Answers>; want: Record<string, string> }> = {
    commercial: {
      change: { license: License.COMMERCIAL, licenseKey: "EMAILAUTHN-1.a.b" },
      want: { [NAMES.licenseKey]: "EMAILAUTHN-1.a.b" },
    },
    community: {
      change: { license: License.COMMUNITY },
      want: { [NAMES.licenseFree]: "community" },
    },
    "a new trial": {
      change: { license: License.FREE_TRIAL },
      want: { [NAMES.licenseFree]: "free-trial" },
    },
    "a started trial": {
      change: { license: License.FREE_TRIAL, trialStart: "2026-12-01" },
      want: { [NAMES.licenseFree]: "free-trial", [NAMES.trialStart]: "2026-12-01" },
    },
  };
  for (const [name, { change, want }] of Object.entries(cases)) {
    const draft = draftOf({ ...fresh, mode: Mode.LOCAL, ...change }, settings);
    expect(draft.variables, name).toEqual(want);
  }
});

test("typing a value replaces the file it was read from", () => {
  const answers = production({}, { [twin(RESEND_KEY)]: "/run/secrets/resend" });
  expect(withVariable(answers, RESEND_KEY, "re_1").variables).toEqual({ [RESEND_KEY]: "re_1" });
  expect(withVariable(answers, RESEND_KEY, "").variables).toEqual(answers.variables);
});

test("a step asks its own questions before the server sees the draft", () => {
  const texts = (step: StepId, answers: Answers) =>
    unanswered(step, answers).map((issue) => `${issue.field}: ${issue.text}`);

  expect(texts("license", fresh)).toEqual([`${FIELDS.license}: Choose a license to continue.`]);
  expect(texts("license", { ...fresh, license: License.COMMERCIAL })).toEqual([
    `${NAMES.licenseKey}: Enter your license key. Without one yet, start on Free Trial.`,
  ]);
  expect(
    texts("license", { ...fresh, license: License.COMMERCIAL, licenseKey: "EMAILAUTHN-1.a.b" }),
  ).toEqual([]);
  expect(
    texts("license", { ...fresh, license: License.FREE_TRIAL, trialStart: "2026-11-01" }),
  ).toEqual([]);
  expect(texts("mode", { ...fresh, license: License.COMMUNITY })).toEqual([
    `${FIELDS.mode}: Choose where it will run.`,
  ]);
  expect(texts("email", production())).toEqual([]);
  expect(texts("review", { ...fresh, license: License.COMMUNITY, mode: Mode.LOCAL })).toEqual([]);
});

test("the server's problems land on the step and the field that fix them", () => {
  const answers = production({}, { [NAMES.emailKind]: "mailgun" });
  expect(
    issuesOf(
      [
        { field: NAMES.publicUrl, text: "Public URL is required" },
        { field: twin(NAMES.databaseUrl), text: "the file is not readable" },
        { field: NAMES.trialStart, text: "this Free Trial started on 2026-11-01 and ended" },
        { field: MAILGUN_KEY, text: "Mailgun API key is required" },
        { field: NAMES.replyTo, text: 'reply-to "x" is not an email address' },
        { field: RETENTION, text: '"5" is not a whole number from 30 to 36500' },
        { field: LOG_LEVEL, text: `${LOG_LEVEL}: "loud" is not one of debug, info` },
        { field: FIELDS.targets, text: "pick at least one target" },
      ],
      answers,
      settings,
    ),
  ).toEqual([
    { step: "url", field: NAMES.publicUrl, text: "Public URL is required." },
    { step: "database", field: NAMES.databaseUrl, text: "The file is not readable." },
    {
      step: "license",
      field: NAMES.trialStart,
      text: "This Free Trial started on 2026-11-01 and ended.",
    },
    { step: "email", field: MAILGUN_KEY, text: "Mailgun API key is required." },
    { step: "email", field: NAMES.replyTo, text: 'Reply-to "x" is not an email address.' },
    { step: "security", field: RETENTION, text: '"5" is not a whole number from 30 to 36500.' },
    { step: "review", field: LOG_LEVEL, text: '"loud" is not one of debug, info.' },
    { step: "path", field: FIELDS.targets, text: "Pick at least one target." },
  ]);
});

test("local mode sends every problem but the license's to the review", () => {
  const local = { ...fresh, license: License.COMMUNITY, mode: Mode.LOCAL };
  expect(
    issuesOf(
      [
        { field: NAMES.publicUrl, text: "is not a URL" },
        { field: NAMES.licenseFree, text: "is not a free license" },
        { field: NAMES.mode, text: "local mode serves localhost only" },
      ],
      local,
      settings,
    ).map((issue) => issue.step),
  ).toEqual(["review", "license", "review"]);
});

test("what is saved for a reload holds no secret, only the names to ask for again", () => {
  const base = initialAnswers(
    create(DraftSchema, {
      mode: Mode.PRODUCTION,
      variables: { [NAMES.databaseUrl]: "postgres://loaded", [NAMES.licenseFree]: "community" },
    }),
  );
  const answers: Answers = {
    ...base,
    licenseKey: "EMAILAUTHN-1.a.b",
    postgresPassword: "hunter2",
    variables: {
      ...base.variables,
      [NAMES.publicUrl]: "https://auth.example.com",
      [RESEND_KEY]: "re_secret",
    },
  };
  const saved = save(
    { answers, done: ["license", "mode"], forgotten: [], downloaded: true },
    base,
    settings,
    "1.0.0",
    "production.env",
  );
  const text = JSON.stringify(saved);
  for (const secret of ["EMAILAUTHN-1.a.b", "hunter2", "re_secret", "postgres://loaded"]) {
    expect(text).not.toContain(secret);
  }
  expect(saved.secrets.sort()).toEqual(
    [NAMES.licenseKey, RESEND_KEY, NAMES.postgresPassword].sort(),
  );

  const restored = restore(text, base, settings, "1.0.0", "production.env");
  expect(restored).toMatchObject({ done: ["license", "mode"], downloaded: true });
  expect(restored?.answers).toMatchObject({ licenseKey: "", postgresPassword: "" });
  expect(restored?.answers.variables).toEqual({
    [NAMES.databaseUrl]: "postgres://loaded",
    [NAMES.publicUrl]: "https://auth.example.com",
  });

  expect(restore(text, base, settings, "1.0.1", "production.env")).toBeUndefined();
  expect(restore(text, base, settings, "1.0.0", "")).toBeUndefined();
  expect(restore("{", base, settings, "1.0.0", "production.env")).toBeUndefined();
  expect(restore(null, base, settings, "1.0.0", "production.env")).toBeUndefined();
});

test("a secret a reload lost is asked for after every later reload, until it is entered again", () => {
  const base = initialAnswers(undefined);
  const again = (answers: Answers, forgotten: string[]) => {
    const state = { answers, done: [], forgotten, downloaded: false };
    const text = JSON.stringify(save(state, base, settings, "1.0.0", ""));
    return restore(text, base, settings, "1.0.0", "")!;
  };
  const typed = production({ postgresPassword: "hunter2" }, { [RESEND_KEY]: "re_secret" });

  const once = again(typed, []);
  expect(once.secrets.sort()).toEqual([RESEND_KEY, NAMES.postgresPassword].sort());
  expect(once.answers.postgresPassword).toBe("");

  const twice = again(once.answers, once.secrets);
  expect(twice.secrets.sort()).toEqual([RESEND_KEY, NAMES.postgresPassword].sort());

  const entered = again({ ...twice.answers, postgresPassword: "hunter2" }, [RESEND_KEY]);
  expect(entered.secrets.sort()).toEqual([RESEND_KEY, NAMES.postgresPassword].sort());
});

test("a secret is asked for only while its field shows", () => {
  const cases: Record<string, { answers: Answers; name: string; want: boolean }> = {
    "the chosen provider's key": {
      answers: production({}, { [NAMES.emailKind]: "resend" }),
      name: RESEND_KEY,
      want: true,
    },
    "another provider's key": {
      answers: production({}, { [NAMES.emailKind]: "mailgun" }),
      name: RESEND_KEY,
      want: false,
    },
    "the Compose PostgreSQL's password": {
      answers: production(),
      name: NAMES.postgresPassword,
      want: true,
    },
    "its password once the database is one you run": {
      answers: production({ database: DatabaseChoice.EXTERNAL }),
      name: NAMES.postgresPassword,
      want: false,
    },
    "the URL of a database you run": {
      answers: production({ database: DatabaseChoice.EXTERNAL }),
      name: NAMES.databaseUrl,
      want: true,
    },
    "that URL beside the Compose PostgreSQL": {
      answers: production(),
      name: NAMES.databaseUrl,
      want: false,
    },
    "the PostgreSQL password in local mode": {
      answers: { ...fresh, license: License.COMMUNITY, mode: Mode.LOCAL },
      name: NAMES.postgresPassword,
      want: false,
    },
    "a provider's key in local mode, among the other settings": {
      answers: { ...fresh, license: License.COMMUNITY, mode: Mode.LOCAL },
      name: RESEND_KEY,
      want: true,
    },
    "the key of a commercial license": {
      answers: production({ license: License.COMMERCIAL }),
      name: NAMES.licenseKey,
      want: true,
    },
    "a license key under a free license": {
      answers: production(),
      name: NAMES.licenseKey,
      want: false,
    },
    "a provider's key on the path an agent takes": {
      answers: production({ way: "agent" }, { [NAMES.emailKind]: "resend" }),
      name: RESEND_KEY,
      want: false,
    },
  };
  for (const [name, { answers, name: secret, want }] of Object.entries(cases)) {
    expect(settingAsked(secret, answers, settings), name).toBe(want);
  }
});
