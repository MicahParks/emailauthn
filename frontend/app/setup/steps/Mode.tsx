import { Mode } from "~/gen/emailauthn/setup/v1/setup_pb";
import { Choices } from "../fields";
import { MODE_TITLES } from "../labels";
import { FIELDS } from "../model";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

export function ModeStep() {
  const { answers, change } = useSetup();
  return (
    <StepForm
      title="Where will it run?"
      lede="New to EmailAuthn? Try local mode first: two files and one command. Run setup again when you are ready for production."
    >
      <Choices
        field={FIELDS.mode}
        label="Mode"
        value={answers.mode === Mode.UNSPECIFIED ? undefined : answers.mode}
        columns="sm:grid-cols-2"
        onChange={(mode) => change({ mode }, FIELDS.mode)}
        choices={[
          {
            value: Mode.LOCAL,
            title: MODE_TITLES[Mode.LOCAL],
            description:
              "Try EmailAuthn on this machine with nothing but Docker. Every email is written to the log, not sent, so it needs no email provider and no domain.",
          },
          {
            value: Mode.PRODUCTION,
            title: MODE_TITLES[Mode.PRODUCTION],
            description:
              "An instance that sends real email through your provider, at its own HTTPS address, with a database you keep.",
          },
        ]}
      />
    </StepForm>
  );
}
