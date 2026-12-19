import "@awesome.me/webawesome-pro/dist/components/checkbox/checkbox.js";
import { useId } from "react";
import { Runtime, TargetKind } from "~/gen/emailauthn/setup/v1/setup_pb";
import { inputChecked } from "~/ui/form";
import { Choices, IssueGroup } from "../fields";
import { targetOf, WAY_TITLES } from "../labels";
import { FIELDS } from "../model";
import { useIssue, useSetup } from "../session";
import { StepForm } from "../Shell";

function Targets() {
  const { setup, answers, change } = useSetup();
  const error = useIssue(FIELDS.targets);
  const heading = useId();
  const toggle = (kind: TargetKind, on: boolean) =>
    change(
      { targets: on ? [...answers.targets, kind] : answers.targets.filter((k) => k !== kind) },
      FIELDS.targets,
    );
  return (
    <IssueGroup
      as="section"
      role="group"
      aria-labelledby={heading}
      className="flex flex-col gap-4 bg-raised p-5 line sm:p-6"
      error={error}
    >
      <div>
        <h2 id={heading} className="text-lg font-semibold">
          Deployment files to include
        </h2>
        <p className="mt-1 text-sm text-pretty text-quiet">
          Pick the ones you deploy with. Setup builds variables.env and secrets.env either way, and
          no deployment file you did not ask for.
        </p>
      </div>
      {setup.targets.map((target) => (
        <wa-checkbox
          key={target.kind}
          checked={answers.targets.includes(target.kind)}
          hint={target.summary}
          onChange={(event) => toggle(target.kind, inputChecked(event))}
        >
          {target.title}
        </wa-checkbox>
      ))}
    </IssueGroup>
  );
}

export function PathStep() {
  const { setup, answers, change } = useSetup();
  return (
    <StepForm
      title="How do you want to set it up?"
      lede={`Each way ends with files made for EmailAuthn ${setup.version}. Not sure? Manual with Docker Compose runs everything on one server.`}
    >
      <Choices
        field={FIELDS.path}
        label="Path"
        value={answers.way}
        columns="lg:grid-cols-3"
        onChange={(way) => change({ way }, FIELDS.path)}
        choices={[
          {
            value: "manual",
            title: WAY_TITLES.manual,
            badge: "Recommended",
            description:
              "A complete .env with every secret generated, and the files that run it. Copy them to a server and start it.",
          },
          {
            value: "iac",
            title: WAY_TITLES.iac,
            description:
              "The variables, with each secret marked for your secrets manager, and only the deployment files you pick.",
          },
          {
            value: "agent",
            title: WAY_TITLES.agent,
            description:
              "Your coding agent asks you these questions through setup's MCP server, checks the answers, and writes the files.",
          },
        ]}
      />
      {answers.way === "manual" && (
        <Choices
          field={FIELDS.runtime}
          label="Run it with"
          value={answers.runtime}
          columns="sm:grid-cols-2"
          onChange={(runtime) => change({ runtime }, FIELDS.runtime)}
          choices={[
            {
              value: Runtime.COMPOSE,
              title: targetOf(setup, TargetKind.COMPOSE)?.title ?? "",
              badge: "Recommended",
              description: targetOf(setup, TargetKind.COMPOSE)?.summary ?? "",
            },
            {
              value: Runtime.SYSTEMD,
              title: targetOf(setup, TargetKind.SYSTEMD)?.title ?? "",
              description: targetOf(setup, TargetKind.SYSTEMD)?.summary ?? "",
            },
          ]}
        />
      )}
      {answers.way === "iac" && <Targets />}
    </StepForm>
  );
}
