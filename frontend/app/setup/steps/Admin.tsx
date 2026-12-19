import { Panel, SettingField } from "../fields";
import { NAMES } from "../model";
import { StepForm } from "../Shell";

export function AdminStep() {
  return (
    <StepForm
      title="Instance admin"
      lede="Who runs this instance. An instance admin creates projects and invites everyone else. The first sign-in is a code sent by the system email."
    >
      <Panel>
        <SettingField name={NAMES.admins} />
      </Panel>
      <Panel title="How dashboard accounts sign in">
        <SettingField name={NAMES.adminMfa} />
        <SettingField name={NAMES.adminPassword} />
      </Panel>
    </StepForm>
  );
}
