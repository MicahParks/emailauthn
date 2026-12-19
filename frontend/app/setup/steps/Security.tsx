import { Section } from "~/gen/emailauthn/setup/v1/setup_pb";
import { Panel, SettingField } from "../fields";
import { NAMES, valueOf } from "../model";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

export function SecurityStep() {
  const { setup, answers } = useSetup();
  const streaming = valueOf(answers, NAMES.webhookUrl) !== "";
  const kept = setup.settings.filter(
    (setting) =>
      setting.section === Section.SECURITY_LOG &&
      setting.name !== NAMES.webhookUrl &&
      setting.name !== NAMES.webhookSecret,
  );
  return (
    <StepForm
      title="Security log"
      lede="EmailAuthn records every security event of every project, and of the instance, in its database. The defaults suit most instances: continue to keep them."
    >
      <Panel title="In the instance">
        {kept.map((setting) => (
          <SettingField key={setting.name} name={setting.name} />
        ))}
      </Panel>
      <Panel title="To your SIEM or log pipeline">
        <SettingField name={NAMES.webhookUrl} />
        {streaming && (
          <SettingField name={NAMES.webhookSecret} note="Leave it empty and setup generates one." />
        )}
      </Panel>
    </StepForm>
  );
}
