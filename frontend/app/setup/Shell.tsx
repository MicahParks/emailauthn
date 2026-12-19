import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/drawer/drawer.js";
import "@awesome.me/webawesome-pro/dist/components/progress-bar/progress-bar.js";
import "@awesome.me/webawesome-pro/dist/components/step/step.js";
import "@awesome.me/webawesome-pro/dist/components/stepper/stepper.js";
import { Code, ConnectError } from "@connectrpc/connect";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faListCheck } from "@fortawesome/sharp-regular-svg-icons/faListCheck";
import { faRotateLeft } from "@fortawesome/sharp-regular-svg-icons/faRotateLeft";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router";
import { errorMessage, isUnauthenticated } from "~/api/transport";
import { plural } from "~/data/format";
import { Dialog } from "~/ui/Dialog";
import { Logo } from "~/ui/Logo";
import { SchemeToggle } from "~/ui/SchemeToggle";
import { STEP_TITLES, summaryOf } from "./labels";
import { reachable, settingAsked, settingStep, settingTitle, type StepId } from "./model";
import { stepPath, useSetup } from "./session";

const NO_ANSWER = [Code.Internal, Code.Unknown, Code.Unavailable, Code.DeadlineExceeded];

const NEW_LINK =
  "in this tab: the page keeps your answers, and asks again only for the secrets you entered.";

function failureText(failure: unknown): string {
  if (isUnauthenticated(failure)) {
    return `Setup was started again, and each run has its own link. Open the link it printed this time, ${NEW_LINK}`;
  }
  const said =
    failure instanceof ConnectError && !NO_ANSWER.includes(failure.code)
      ? errorMessage(failure)
      : "Setup did not answer.";
  return `${said} If setup was stopped, start it again and open the link it prints, ${NEW_LINK}`;
}

function Brand() {
  return (
    <span className="flex items-baseline gap-2.5 text-lg">
      <Logo compact />
      <span className="text-sm font-medium tracking-wide text-quiet uppercase">Setup</span>
    </span>
  );
}

function StepNav() {
  const { setup, steps, step, done, answers, issues, go } = useSetup();
  const [stepper, setStepper] = useState<HTMLElement | null>(null);
  useEffect(() => {
    stepper?.querySelector(`wa-step[name="${step}"]`)?.scrollIntoView({ block: "nearest" });
  }, [stepper, step]);
  return (
    <wa-stepper
      ref={setStepper}
      orientation="vertical"
      clickable
      active={step}
      label="Setup steps"
      style={{ "--gap": "var(--wa-space-s)" }}
      onwa-before-step-change={(event: Event) => {
        event.preventDefault();
        const name = (event as CustomEvent<{ name: StepId }>).detail.name;
        if (name !== step && reachable(answers, done, name)) go(name);
      }}
    >
      {steps.map((id) => {
        const count = issues.filter((issue) => issue.step === id).length;
        const passed = done.includes(id);
        let description = passed && id !== step ? summaryOf(id, setup, answers) : "";
        if (count > 0) description = `${plural(count, "thing")} to fix`;
        return (
          <wa-step
            key={id}
            name={id}
            completed={passed}
            disabled={!reachable(answers, done, id)}
            variant={count > 0 ? "danger" : "brand"}
          >
            {STEP_TITLES[id]}
            {description !== "" && <span slot="description">{description}</span>}
          </wa-step>
        );
      })}
    </wa-stepper>
  );
}

function StartOver() {
  const { startOver } = useSetup();
  const [asking, setAsking] = useState(false);
  return (
    <>
      <wa-button size="s" appearance="plain" onClick={() => setAsking(true)}>
        <FontAwesomeIcon slot="start" icon={faRotateLeft} />
        Start over
      </wa-button>
      <Dialog label="Start over?" open={asking} onClose={() => setAsking(false)}>
        Every answer in this page is cleared, and the files it built are gone unless you downloaded
        them.
        <wa-button slot="footer" appearance="outlined" onClick={() => setAsking(false)}>
          Keep my answers
        </wa-button>
        <wa-button
          slot="footer"
          variant="danger"
          onClick={() => {
            setAsking(false);
            startOver();
          }}
        >
          Start over
        </wa-button>
      </Dialog>
    </>
  );
}

function Sidebar() {
  const { setup } = useSetup();
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      <div className="min-h-0 flex-1 overflow-y-auto py-1">
        <StepNav />
      </div>
      <div className="flex flex-col gap-2 pt-3 text-sm text-quiet line-t">
        <p className="text-pretty">
          Setup for EmailAuthn {setup.version} stores nothing. Your answers stay in this page until
          you download the files.
        </p>
        <div className="-ml-2">
          <StartOver />
        </div>
      </div>
    </div>
  );
}

function Forgotten() {
  const { forgotten, answers, setup } = useSetup();
  const asked = forgotten.filter((name) => settingAsked(name, answers, setup.settings));
  if (asked.length === 0) return null;
  return (
    <wa-callout variant="warning">
      <strong className="font-medium">This page was reloaded.</strong> Secrets are kept in memory
      only, so they did not survive it. Enter again:
      <ul className="mt-1 list-disc pl-5">
        {asked.map((name) => {
          const step = settingStep(name, answers, setup.settings);
          return (
            <li key={name}>
              {settingTitle(setup.settings, name)}, under{" "}
              <Link className="font-medium underline" to={stepPath(step)}>
                {STEP_TITLES[step]}
              </Link>
            </li>
          );
        })}
      </ul>
    </wa-callout>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const { steps, step } = useSetup();
  const [open, setOpen] = useState(false);
  useEffect(() => setOpen(false), [step]);
  const position = steps.indexOf(step) + 1;
  return (
    <div className="min-h-dvh bg-lowered lg:grid lg:grid-cols-[19rem_minmax(0,1fr)]">
      <aside className="sticky top-0 hidden h-dvh flex-col gap-4 bg-raised px-5 py-4 line-r lg:flex">
        <Brand />
        <Sidebar />
      </aside>

      <wa-drawer
        label="Setup steps"
        placement="start"
        open={open}
        light-dismiss
        onwa-hide={(event: Event) => {
          if (event.target === event.currentTarget) setOpen(false);
        }}
        onwa-after-show={(event: Event) => {
          (event.currentTarget as HTMLElement)
            .querySelector(`wa-step[name="${step}"]`)
            ?.scrollIntoView({ block: "nearest" });
        }}
      >
        <div className="flex h-full flex-col">
          <Sidebar />
        </div>
      </wa-drawer>

      <div className="relative flex min-w-0 flex-col">
        <SchemeToggle className="absolute top-3 right-3 max-lg:hidden" />
        <header className="sticky top-0 z-10 bg-raised line-b lg:hidden">
          <div className="flex items-center justify-between gap-3 px-4 py-2.5 sm:px-6">
            <Brand />
            <div className="flex items-center gap-2">
              <wa-button size="s" appearance="outlined" onClick={() => setOpen(true)}>
                <FontAwesomeIcon slot="start" icon={faListCheck} />
                Step {position} of {steps.length}
              </wa-button>
              <SchemeToggle />
            </div>
          </div>
          <wa-progress-bar
            value={(position / steps.length) * 100}
            label="Setup progress"
            style={{ "--track-height": "0.25rem" }}
          />
        </header>
        <main className="mx-auto w-full max-w-3xl px-4 py-8 sm:px-6 lg:px-10 lg:py-12">
          {children}
        </main>
      </div>
    </div>
  );
}

export function StepForm({
  title,
  lede,
  action = "Continue",
  ready = true,
  children,
}: {
  title: string;
  lede: ReactNode;
  action?: string;
  ready?: boolean;
  children: ReactNode;
}) {
  const { steps, step, busy, failure, advance, back } = useSetup();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);
  const last = steps[steps.length - 1] === step;
  return (
    <form
      noValidate
      className="flex flex-col gap-8"
      onSubmit={(event) => {
        event.preventDefault();
        advance();
      }}
      onKeyDown={(event) => {
        if (event.key === "Enter" && (event.target as Element).localName === "wa-radio") advance();
      }}
    >
      <header className="flex flex-col gap-3">
        <h1
          ref={heading}
          tabIndex={-1}
          className="text-3xl font-semibold text-balance outline-none!"
        >
          {title}
        </h1>
        <p className="max-w-2xl text-lg text-pretty text-quiet">{lede}</p>
      </header>
      <Forgotten />
      {children}
      {failure !== undefined && (
        <wa-callout variant="danger" role="alert">
          {failureText(failure)}
        </wa-callout>
      )}
      <footer className="flex flex-wrap items-center justify-between gap-3 pt-6 line-t">
        {back ? (
          <wa-button appearance="outlined" onClick={back}>
            Back
          </wa-button>
        ) : (
          <span />
        )}
        {!last && (
          <wa-button type="submit" variant="brand" loading={busy} disabled={!ready}>
            {action}
          </wa-button>
        )}
      </footer>
    </form>
  );
}
