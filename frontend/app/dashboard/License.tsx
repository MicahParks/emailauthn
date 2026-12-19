import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faScaleBalanced } from "@fortawesome/sharp-regular-svg-icons/faScaleBalanced";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { useState, type ReactNode } from "react";
import { formatDate, formatUtcDate, formatUtcDay, toDate } from "~/api/time";
import { DAY } from "~/data/range";
import { LicenseState, type LicenseStatus } from "~/gen/emailauthn/dashboard/v1/instance_pb";
import { Code } from "~/ui/Code";
import { Dialog } from "~/ui/Dialog";
import { Definition } from "~/ui/Page";
import { useLicense } from "./context";
import { EnvVar } from "./EnvVar";
import { ReadLicense } from "./LicenseText";
import { FREE_LICENSE_VALUES, LICENSE_VARIABLES } from "./licenseVariables";

type Text = { name: string; id: string };

const COMMERCIAL: Text = {
  name: "Hypoxia Commercial License 1.0.0",
  id: "LicenseRef-Hypoxia-Commercial-1.0.0",
};

const BUILDS: Text = {
  name: "Hypoxia Builds License 1.0.0",
  id: "LicenseRef-Hypoxia-Builds-1.0.0",
};

type FreeLicense = Text & { state: LicenseState; value: string; covers: string };

const FREE_LICENSES: FreeLicense[] = [
  {
    state: LicenseState.COMMUNITY,
    value: FREE_LICENSE_VALUES.community,
    name: "Hypoxia Community License 1.0.0",
    id: "LicenseRef-Hypoxia-Community-1.0.0",
    covers:
      "Any noncommercial purpose, including personal use with no anticipated commercial application and use by a charity, school, public research organization, public safety or health organization, environmental protection organization, or government institution; and use for a company with fewer than 100 employees and independent contractors and less than 1,000,000 USD (2019, adjusted for inflation) in revenue in the prior tax year, counting every organization it controls, is controlled by, or shares control with. Not distributing copies, or providing others a product that competes with EmailAuthn.",
  },
  {
    state: LicenseState.FREE_TRIAL,
    value: FREE_LICENSE_VALUES.freeTrial,
    name: "PolyForm Free Trial License 1.0.0",
    id: "LicenseRef-PolyForm-Free-Trial-1.0.0",
    covers:
      "Evaluating whether EmailAuthn suits a particular application, for less than 32 consecutive calendar days from the day it started, once per instance.",
  },
];

const KEY_NEEDED =
  "Anyone a free license does not cover needs a license key, bought at emailauthn.com: valid forever, with a year of updates.";

function freeLicenseOf(state: LicenseState | undefined) {
  const current = state === LicenseState.FREE_TRIAL_ENDED ? LicenseState.FREE_TRIAL : state;
  return FREE_LICENSES.find((free) => free.state === current);
}

function keyHeld(license: LicenseStatus): boolean {
  return license.state === LicenseState.LICENSED || license.state === LicenseState.UPDATES_ENDED;
}

function lastTrialDay(license: LicenseStatus): Date | undefined {
  const end = toDate(license.trialEndTime);
  return end && new Date(end.getTime() - DAY);
}

function badgeOf(
  license: LicenseStatus | undefined,
): { label: string; warning: boolean } | undefined {
  switch (license?.state) {
    case LicenseState.UNLICENSED:
      return { label: "Local mode: no license set", warning: false };
    case LicenseState.COMMUNITY:
      return { label: "Community", warning: false };
    case LicenseState.FREE_TRIAL:
      return { label: `Free Trial until ${formatUtcDay(lastTrialDay(license))}`, warning: false };
    case LicenseState.FREE_TRIAL_ENDED:
      return { label: "Free Trial ended", warning: true };
    case LicenseState.REVOKED:
      return { label: "License key revoked", warning: true };
    case LicenseState.UPDATES_ENDED:
      return {
        label: `Updates ended ${formatUtcDate(toDate(license.license?.updateEndTime))}`,
        warning: true,
      };
    default:
      return undefined;
  }
}

export function LicenseBadge() {
  const license = useLicense();
  const [open, setOpen] = useState(false);
  const badge = badgeOf(license);
  if (!badge) return null;
  return (
    <>
      <wa-button
        size="s"
        variant={badge.warning ? "warning" : "neutral"}
        appearance={badge.warning ? "accent" : "outlined"}
        onClick={() => setOpen(true)}
      >
        <FontAwesomeIcon
          slot="start"
          icon={badge.warning ? faTriangleExclamation : faScaleBalanced}
        />
        <span className="sr-only">License: </span>
        {badge.label}
      </wa-button>
      <Dialog label="License" wide open={open} onClose={() => setOpen(false)}>
        {open && <LicensePanel />}
        <wa-button slot="footer" appearance="outlined" onClick={() => setOpen(false)}>
          Close
        </wa-button>
      </Dialog>
    </>
  );
}

function FreeLicenseTerms({ free, children }: { free: FreeLicense; children?: ReactNode }) {
  return (
    <div>
      <h3 className="mb-1 font-semibold">{free.name}</h3>
      <p className="max-w-2xl text-sm text-pretty">{free.covers}</p>
      {children}
      <ReadLicense name={free.name} id={free.id} className="mt-3" />
    </div>
  );
}

function CurrentLicense({ license }: { license: LicenseStatus }) {
  const held = license.license;
  if (held && keyHeld(license)) {
    const updateEnd = formatUtcDate(toDate(held.updateEndTime));
    return (
      <div>
        <h3 className="mb-1 font-semibold">{COMMERCIAL.name}</h3>
        <p className="max-w-2xl text-sm text-pretty">
          Licensed to {held.licensee}: every instance it runs, forever, and every version of
          EmailAuthn released before {updateEnd}.
        </p>
        {license.state === LicenseState.UPDATES_ENDED && (
          <wa-callout variant="warning" size="s" className="mt-3 max-w-2xl">
            This version was released on {formatUtcDate(toDate(license.releaseTime))}, after this
            key's updates ended on {updateEnd}, so the key does not cover it. Set a renewed key, or
            run a version released before {updateEnd}.
          </wa-callout>
        )}
        <dl className="mt-4 divide-y divide-line">
          <Definition term="Licensee">{held.licensee}</Definition>
          <Definition term="Updates end">{updateEnd}</Definition>
          <Definition term="Issued">{formatDate(held.issueTime)}</Definition>
          <Definition term="License ID">
            <Code>{held.id}</Code>
          </Definition>
        </dl>
        <ReadLicense name={COMMERCIAL.name} id={COMMERCIAL.id} className="mt-3" />
      </div>
    );
  }
  if (license.state === LicenseState.REVOKED) {
    return (
      <wa-callout variant="warning" size="s" className="max-w-2xl">
        emailauthn.com revoked the license key for {held?.licensee ?? "this instance"}, so it no
        longer licenses this version. Set another key, or a free license if one covers you.
      </wa-callout>
    );
  }
  const free = freeLicenseOf(license.state);
  if (!free) {
    return (
      <>
        <div>
          <h3 className="mb-1 font-semibold">No license chosen</h3>
          <p className="max-w-2xl text-sm text-pretty">
            Local mode runs without a license. Once this instance leaves local mode it needs one: an
            instance that sends email does not start until a license is set.
          </p>
          <p className="mt-2 max-w-2xl text-sm text-pretty">
            To choose one then, set <EnvVar>{LICENSE_VARIABLES.free}</EnvVar> to a free license
            below if it covers you, or <EnvVar>{LICENSE_VARIABLES.key}</EnvVar> to a license key.{" "}
            {KEY_NEEDED}
          </p>
        </div>
        {FREE_LICENSES.map((choice) => (
          <FreeLicenseTerms key={choice.id} free={choice} />
        ))}
      </>
    );
  }
  return (
    <FreeLicenseTerms free={free}>
      {license.state === LicenseState.FREE_TRIAL && (
        <p className="mt-2 text-sm">
          Free Trial started on {formatUtcDate(toDate(license.trialStartTime))} and covers this
          instance until {formatUtcDay(lastTrialDay(license))}.
        </p>
      )}
      {license.state === LicenseState.FREE_TRIAL_ENDED && (
        <wa-callout variant="warning" size="s" className="mt-3 max-w-2xl">
          Free Trial started on {formatUtcDate(toDate(license.trialStartTime))} and ended on{" "}
          {formatUtcDate(toDate(license.trialEndTime))}. Set another license.
        </wa-callout>
      )}
      <p className="mt-2 max-w-2xl text-sm text-pretty text-quiet">{KEY_NEEDED}</p>
    </FreeLicenseTerms>
  );
}

function SetBy({ license }: { license: LicenseStatus }) {
  const free = freeLicenseOf(license.state);
  const trialStart = toDate(license.trialStartTime)?.toISOString().slice(0, 10);
  if (free) {
    return (
      <>
        <EnvVar>
          {LICENSE_VARIABLES.free}={free.value}
        </EnvVar>{" "}
        sets this license
        {free.state === LicenseState.FREE_TRIAL ? (
          <>
            , and{" "}
            <EnvVar>
              {LICENSE_VARIABLES.trialStart}={trialStart}
            </EnvVar>{" "}
            the day it started.
          </>
        ) : (
          "."
        )}
      </>
    );
  }
  if (license.state === LicenseState.UNLICENSED) return <>No license variable is set.</>;
  return (
    <>
      <EnvVar>{LICENSE_VARIABLES.key}</EnvVar>{" "}
      {license.state === LicenseState.REVOKED ? "holds the revoked key." : "sets this license."}
    </>
  );
}

const VARIABLES: { name: string; takes: ReactNode }[] = [
  {
    name: LICENSE_VARIABLES.free,
    takes: (
      <>
        <EnvVar>{FREE_LICENSE_VALUES.community}</EnvVar> or{" "}
        <EnvVar>{FREE_LICENSE_VALUES.freeTrial}</EnvVar>: a free license, for whoever it covers.
      </>
    ),
  },
  {
    name: LICENSE_VARIABLES.trialStart,
    takes: (
      <>
        The day Free Trial started, as <EnvVar>YYYY-MM-DD</EnvVar>. Required with{" "}
        <EnvVar>{FREE_LICENSE_VALUES.freeTrial}</EnvVar>.
      </>
    ),
  },
  {
    name: LICENSE_VARIABLES.key,
    takes: (
      <>
        A license key bought at emailauthn.com. It grants the {COMMERCIAL.name}: valid forever, with
        a year of updates; a renewal is a new key. A valid key is used before a free license.{" "}
        <EnvVar>{LICENSE_VARIABLES.key}_FILE</EnvVar> names a file that holds the key instead.
      </>
    ),
  },
];

function LicenseVariables({ license }: { license: LicenseStatus }) {
  return (
    <div>
      <h3 className="mb-1 font-semibold">Set by environment variables</h3>
      <p className="max-w-2xl text-sm text-pretty">
        <SetBy license={license} /> The server reads the license variables when it starts, so a
        change takes effect at the next restart.
      </p>
      <dl className="mt-3 max-w-2xl divide-y divide-line text-sm line-y">
        {VARIABLES.map((variable) => (
          <div key={variable.name} className="py-2.5">
            <dt>
              <EnvVar>{variable.name}</EnvVar>
            </dt>
            <dd className="mt-0.5 text-pretty text-quiet">{variable.takes}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export function LicensePanel() {
  const license = useLicense();
  if (!license) return null;
  return (
    <div className="flex flex-col gap-6">
      <CurrentLicense license={license} />
      <LicenseVariables license={license} />
      <div>
        <p className="max-w-2xl text-sm text-pretty text-quiet">
          The image and binaries Hypoxia provides come only under the {BUILDS.name}, on top of your
          license: install, run, and copy them unchanged. To change EmailAuthn, change its source
          code and build it yourself.
        </p>
        <ReadLicense name={BUILDS.name} id={BUILDS.id} className="mt-3" />
      </div>
    </div>
  );
}
