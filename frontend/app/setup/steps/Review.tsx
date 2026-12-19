import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/dialog/dialog.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation } from "@connectrpc/connect-query";
import { useEffect, useState } from "react";
import { plural } from "~/data/format";
import { Section } from "~/gen/emailauthn/setup/v1/setup_pb";
import { SetupService } from "~/gen/emailauthn/setup/v1/setup_service_pb";
import { Code } from "~/ui/Code";
import { inputChecked } from "~/ui/form";
import { Loading } from "~/ui/Query";
import { Panel, SecretValue, SettingField, Variable } from "../fields";
import { STEP_TITLES, summaryOf } from "../labels";
import {
  draftOf,
  issuesOf,
  NAMES,
  otherSettings,
  settingOf,
  settingStep,
  settingTitle,
  unanswered,
  type Issue,
  type StepId,
} from "../model";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

const SECTION_TITLES: [Section, string][] = [
  [Section.INSTANCE, "Instance"],
  [Section.ADMINS, "Dashboard accounts"],
  [Section.DATABASE, "Database"],
  [Section.SYSTEM_EMAIL, "System email"],
  [Section.SECURITY_LOG, "Security log"],
  [Section.OTHER, "Server"],
];

type Row = {
  name: string;
  value: string;
  secret: boolean;
  generated: boolean;
  pending: boolean;
  generate: string;
};

function RowValue({ row, label }: { row: Row; label: string }) {
  if (row.pending) {
    return (
      <span className="flex flex-wrap items-center gap-2">
        <wa-badge variant="warning" appearance="filled-outlined">
          You supply
        </wa-badge>
        <span className="text-sm text-quiet">Empty in secrets.env, for your secrets manager.</span>
      </span>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-2">
      {row.secret ? (
        <SecretValue value={row.value} label={label} />
      ) : (
        <Code wrap="anywhere">{row.value}</Code>
      )}
      {row.generated && (
        <wa-badge variant="neutral" appearance="filled-outlined">
          Generated
        </wa-badge>
      )}
    </span>
  );
}

function Rows({ rows, issues }: { rows: Row[]; issues: Issue[] }) {
  const { setup } = useSetup();
  if (rows.length === 0) return null;
  return (
    <dl className="flex flex-col">
      {rows.map((row) => {
        const title = settingTitle(setup.settings, row.name);
        const found = issues.filter((issue) => issue.field === row.name);
        return (
          <div
            key={row.name}
            className="grid gap-x-6 gap-y-1 py-3 line-t sm:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]"
          >
            <dt className="min-w-0">
              <span className="font-medium">{title}</span>
              <Variable name={row.name} />
            </dt>
            <dd className="min-w-0">
              <RowValue row={row} label={title} />
              {found.map((issue) => (
                <p key={issue.text} className="mt-1 text-sm text-danger-text">
                  {issue.text}
                </p>
              ))}
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

function OtherSettings({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { setup, answers } = useSetup();
  const others = otherSettings(answers, setup.settings);
  return (
    <wa-dialog
      label="Other settings"
      data-wide
      open={open}
      onwa-hide={(event: Event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="flex flex-col gap-8">
        <p className="text-pretty text-quiet">
          Every other setting of EmailAuthn {setup.version}. Each one left alone keeps the default
          shown in it.
        </p>
        {SECTION_TITLES.map(([section, title]) => {
          const settings = others.filter((setting) => setting.section === section);
          if (settings.length === 0) return null;
          return (
            <section key={section} className="flex flex-col gap-5">
              <h3 className="text-lg font-semibold">{title}</h3>
              {settings.map((setting) => (
                <SettingField key={setting.name} name={setting.name} />
              ))}
            </section>
          );
        })}
      </div>
      <wa-button slot="footer" variant="brand" onClick={onClose}>
        Done
      </wa-button>
    </wa-dialog>
  );
}

function Problems({ issues, onOther }: { issues: Issue[]; onOther: () => void }) {
  const { go } = useSetup();
  if (issues.length === 0) return null;
  return (
    <wa-callout variant="danger" role="alert">
      <strong className="font-medium">
        {plural(issues.length, "thing")} to fix before the files can be built.
      </strong>
      <ul className="mt-2 flex list-disc flex-col gap-2 pl-5">
        {issues.map((issue) => (
          <li key={`${issue.field}:${issue.text}`}>
            <span className="wrap-anywhere">{issue.text}</span>{" "}
            <button
              type="button"
              className="cursor-pointer font-medium underline"
              onClick={() => (issue.step === "review" ? onOther() : go(issue.step))}
            >
              {issue.step === "review"
                ? "Open other settings"
                : `Fix under ${STEP_TITLES[issue.step]}`}
            </button>
          </li>
        ))}
      </ul>
    </wa-callout>
  );
}

function Group({ step, rows, onOther }: { step: StepId; rows: Row[]; onOther: () => void }) {
  const { setup, answers, issues, go } = useSetup();
  const other = step === "review";
  const summary = summaryOf(step, setup, answers);
  if (other && rows.length === 0) return null;
  return (
    <section className="flex flex-col gap-3 bg-raised p-5 line sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
        <div className="min-w-0">
          <h2 className="text-lg font-semibold">{other ? "Other settings" : STEP_TITLES[step]}</h2>
          {summary !== "" && <p className="text-pretty text-quiet">{summary}</p>}
        </div>
        <wa-button size="s" appearance="outlined" onClick={() => (other ? onOther() : go(step))}>
          Change<span className="sr-only"> {other ? "other settings" : STEP_TITLES[step]}</span>
        </wa-button>
      </div>
      <Rows rows={rows} issues={issues} />
    </section>
  );
}

export function ReviewStep() {
  const session = useSetup();
  const { setup, answers, issues, built, draftKey, failure, change } = session;
  const { setBuilt, setIssues, setFailure } = session;
  const { settings } = setup;
  const buildFiles = useMutation(SetupService.method.buildFiles);
  const build = buildFiles.mutateAsync;
  const [editing, setEditing] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const current = built?.key === draftKey;
  const files = current ? built.files : undefined;

  useEffect(() => {
    if (editing || current) return;
    const blocked = unanswered("license", answers);
    if (blocked.length > 0) {
      setIssues(blocked);
      setBuilt({ key: draftKey, files: undefined });
      return;
    }
    let stale = false;
    setFailure(undefined);
    build({ draft: draftOf(answers, settings) })
      .then((response) => {
        if (stale) return;
        const found = issuesOf(response.problems, answers, settings);
        setIssues(found);
        setBuilt({ key: draftKey, files: found.length > 0 ? undefined : response });
      })
      .catch((error: unknown) => {
        if (!stale) setFailure(error);
      });
    return () => {
      stale = true;
    };
  }, [draftKey, editing, current, attempt]);

  const draft = draftOf(answers, settings);
  const shown = failure === undefined ? built?.files : files;
  const rows: Row[] = shown
    ? shown.variables
    : Object.entries(draft.variables ?? {}).map(([name, value]) => ({
        name,
        value,
        secret: settingOf(settings, name)?.secret ?? false,
        generated: false,
        pending: false,
        generate: "",
      }));
  const steps = session.steps.filter((step) => step !== "review" && step !== "files");
  const tokenRows = rows.filter((row) => row.name === NAMES.bootstrapToken);
  const placed = (step: StepId) =>
    rows.filter(
      (row) => !tokenRows.includes(row) && settingStep(row.name, answers, settings) === step,
    );

  return (
    <StepForm
      title="Review"
      lede="Everything the files will set. Secrets stay hidden until you show them. Nothing is final until you download."
      action="Get the files"
      ready={files !== undefined}
    >
      <Problems issues={issues} onOther={() => setEditing(true)} />
      {failure !== undefined && !current && (
        <div>
          <wa-button appearance="outlined" onClick={() => setAttempt(attempt + 1)}>
            Try again
          </wa-button>
        </div>
      )}
      {!current && failure === undefined && !built ? (
        <Loading rows={4} />
      ) : (
        <div className="flex flex-col gap-4" aria-busy={!current}>
          {steps.map((step) => (
            <Group key={step} step={step} rows={placed(step)} onOther={() => setEditing(true)} />
          ))}
          <Group step="review" rows={placed("review")} onOther={() => setEditing(true)} />
        </div>
      )}
      <Panel title="Your first project">
        <p className="text-pretty text-quiet">
          Projects, their API keys, and their settings live in the instance's database, never in
          these files. Create the first one in the dashboard after you sign in, or have Terraform
          create it.
        </p>
        <wa-switch
          checked={answers.bootstrapToken}
          hint="The token acts as an instance admin through the management API only, so Terraform can create the first project before anyone signs in."
          onChange={(event) => change({ bootstrapToken: inputChecked(event) })}
        >
          Add a bootstrap token and a starter Terraform file
        </wa-switch>
        <Rows rows={tokenRows} issues={issues} />
      </Panel>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-pretty text-quiet">
          Log level, metrics, CAPTCHA on the dashboard's sign-in, and the rest keep their defaults.
        </p>
        <wa-button appearance="outlined" onClick={() => setEditing(true)}>
          Other settings
        </wa-button>
      </div>
      <OtherSettings open={editing} onClose={() => setEditing(false)} />
    </StepForm>
  );
}
