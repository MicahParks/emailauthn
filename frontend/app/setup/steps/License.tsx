import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import { formatUtcDate } from "~/api/time";
import { ReadLicense } from "~/dashboard/LicenseText";
import { License, LicenseKeyState, type LicenseOption } from "~/gen/emailauthn/setup/v1/setup_pb";
import { FieldHint } from "~/ui/FieldHint";
import { inputValue } from "~/ui/form";
import { IssueGroup } from "../fields";
import { FIELDS, NAMES, settingOf, twin, valueOf } from "../model";
import { useIssue, useSetup } from "../session";
import { StepForm } from "../Shell";

function day(date: string): string {
  return formatUtcDate(new Date(`${date}T00:00:00Z`));
}

function KeyField({ option }: { option: LicenseOption }) {
  const { setup, answers, change, verified, verifying, verifyKey } = useSetup();
  const error = useIssue(NAMES.licenseKey);
  const setting = settingOf(setup.settings, NAMES.licenseKey);
  const key = answers.licenseKey.trim();
  const file = valueOf(answers, twin(NAMES.licenseKey));
  const valid = verified?.key === key && verified.state === LicenseKeyState.VALID;
  return (
    <>
      <wa-input
        label={setting?.title ?? "License key"}
        type="password"
        passwordToggle
        required={file === ""}
        autocomplete="off"
        autocapitalize="off"
        spellcheck={false}
        placeholder={setting?.example}
        data-invalid={error ? "" : undefined}
        value={answers.licenseKey}
        onInput={(event) => change({ licenseKey: inputValue(event) }, NAMES.licenseKey)}
      >
        <FieldHint
          hint={
            file !== "" && key === ""
              ? `Now read from the file ${file}. A key entered here replaces that file.`
              : "Setup verifies it on this machine, with no network, and reads back who it is for."
          }
          error={error}
        />
      </wa-input>
      {valid ? (
        <wa-callout variant="success" role="status">
          <strong className="block font-medium">Licensed to {verified.licensee}</strong>
          Updates end {formatUtcDate(verified.updateEnd)}: this key covers every version released
          before that date, forever.
        </wa-callout>
      ) : (
        <div>
          <wa-button
            appearance="outlined"
            disabled={key === ""}
            loading={verifying}
            onClick={verifyKey}
          >
            Verify the key
          </wa-button>
        </div>
      )}
      {!valid && (
        <p className="text-sm text-pretty text-quiet">
          No key yet?{" "}
          <a
            className="font-medium text-brand-text underline"
            href={option.buyUri}
            target="_blank"
            rel="noopener"
          >
            Buy one at emailauthn.com
          </a>{" "}
          and{" "}
          <button
            type="button"
            className="cursor-pointer font-medium text-brand-text underline"
            onClick={() =>
              change(
                { license: License.FREE_TRIAL },
                FIELDS.license,
                NAMES.licenseKey,
                NAMES.trialStart,
              )
            }
          >
            start on Free Trial
          </button>{" "}
          meanwhile. Run setup again with the key when you have it.
        </p>
      )}
    </>
  );
}

function Trial() {
  const { setup, answers } = useSetup();
  if (setup.trialLastDay === "") return null;
  return (
    <p className="text-pretty">
      {answers.trialStart === "" ? "It starts today, " : "It started on "}
      <strong className="font-medium">{day(answers.trialStart || setup.today)}</strong>, and covers
      through <strong className="font-medium">{day(setup.trialLastDay)}</strong>. The instance is
      told the day it started.
    </p>
  );
}

function Loaded() {
  const { setup } = useSetup();
  if (setup.loadedFrom === "") return null;
  return (
    <wa-callout variant="neutral">
      Setup started from <strong className="font-medium">{setup.loadedFrom}</strong>: every answer
      below is what that file holds.
      {setup.ignored.length > 0 && (
        <>
          {" "}
          Left out, since EmailAuthn {setup.version} has no such setting:{" "}
          <span className="font-mono text-[0.8125rem] wrap-anywhere">
            {setup.ignored.join(", ")}
          </span>
          .
        </>
      )}
    </wa-callout>
  );
}

function Chosen({ option }: { option: LicenseOption }) {
  return (
    <div className="mt-1 flex flex-col gap-4">
      <ul className="flex list-disc flex-col gap-1.5 pl-5 text-sm text-pretty text-quiet">
        {option.points.map((point) => (
          <li key={point}>{point}</li>
        ))}
      </ul>
      {option.keyRequired && <KeyField option={option} />}
      {option.license === License.FREE_TRIAL && <Trial />}
      <ReadLicense name={option.textTitle} id={option.textId} />
    </div>
  );
}

function Cards() {
  const { setup, answers, change } = useSetup();
  const chosen = useIssue(FIELDS.license);
  const trial = useIssue(NAMES.trialStart);
  const error = chosen ?? trial;
  const choose = (license: License) => {
    if (license !== answers.license) {
      change({ license }, FIELDS.license, NAMES.licenseKey, NAMES.trialStart);
    }
  };
  return (
    <IssueGroup error={error}>
      <wa-radio-group
        label="License"
        data-label-hidden
        value={answers.license === License.UNSPECIFIED ? "" : String(answers.license)}
        onChange={(event) => {
          if (event.target === event.currentTarget) choose(Number(inputValue(event)) as License);
        }}
      >
        <div className="flex w-full flex-col gap-3">
          {setup.licenses.map((option) => {
            const chosen = answers.license === option.license;
            return (
              <wa-card
                key={option.license}
                className={chosen ? "w-full" : "w-full cursor-pointer"}
                onClick={() => choose(option.license)}
              >
                <div className="flex flex-col gap-2">
                  <wa-radio className="m-0" value={String(option.license)}>
                    <span className="text-lg font-semibold">{option.title}</span>
                    <span className="ml-2 text-sm text-quiet">{option.textTitle}</span>
                  </wa-radio>
                  <p className="text-pretty">{option.summary}</p>
                  {chosen && <Chosen option={option} />}
                </div>
              </wa-card>
            );
          })}
        </div>
      </wa-radio-group>
    </IssueGroup>
  );
}

export function LicenseStep() {
  return (
    <StepForm
      title="Choose your license"
      lede="EmailAuthn is source-available. Pick the license that covers how you will use it: the instance runs under it, and setup writes your choice into its configuration."
    >
      <Loaded />
      <Cards />
    </StepForm>
  );
}
