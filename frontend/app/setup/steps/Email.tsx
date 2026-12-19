import { providers, SMTP_PORT } from "~/settings/providers";
import { Choices, Panel, SettingField } from "../fields";
import { emailSettings, NAMES, valueOf } from "../model";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

export function EmailStep() {
  const { setup, answers, setVariable } = useSetup();
  const kind = valueOf(answers, NAMES.emailKind);
  const choose = (next: string) => {
    setVariable(NAMES.emailKind, next);
    if (next === "smtp" && valueOf(answers, NAMES.smtpPort) === "") {
      setVariable(NAMES.smtpPort, SMTP_PORT);
    }
  };
  return (
    <StepForm
      title="System email"
      lede="How the dashboard sends its own email, such as sign-in codes and invitations. Each project connects its own provider later, in the dashboard."
    >
      <Choices
        field={NAMES.emailKind}
        label="Provider"
        value={kind === "" ? undefined : kind}
        columns="sm:grid-cols-2 xl:grid-cols-3"
        onChange={choose}
        choices={providers.map((spec) => ({
          value: spec.kind as string,
          title: spec.label,
          description: spec.systemBlurb ?? spec.blurb,
        }))}
      />
      {kind !== "" && (
        <Panel>
          {emailSettings(answers, setup.settings).map((setting) => (
            <SettingField key={setting.name} name={setting.name} />
          ))}
        </Panel>
      )}
    </StepForm>
  );
}
