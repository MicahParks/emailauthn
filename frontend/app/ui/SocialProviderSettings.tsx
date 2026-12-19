import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import type { ProviderFields } from "~/data/social";
import { SocialProviderKind } from "~/gen/emailauthn/v1/social_identity_pb";
import { FieldHint } from "./FieldHint";
import { inputChecked, inputValue } from "./form";

type SettingsErrors = { teamId?: string; keyId?: string; baseUri?: string; issuer?: string };

export function ProviderSettingsFields({
  fields,
  errors,
  onChange,
  onIssuerChange,
}: {
  fields: ProviderFields;
  errors: SettingsErrors;
  onChange: (patch: Partial<ProviderFields>) => void;
  onIssuerChange: (patch: Partial<ProviderFields>) => void;
}) {
  return (
    <>
      {fields.kind === SocialProviderKind.APPLE && (
        <div className="grid gap-5 sm:grid-cols-2">
          <wa-input
            label="Team ID"
            autocomplete="off"
            spellcheck={false}
            required
            maxlength={10}
            value={fields.teamId}
            onInput={(event) => onChange({ teamId: inputValue(event).toUpperCase() })}
          >
            <FieldHint hint="Top right of your Apple developer account." error={errors.teamId} />
          </wa-input>
          <wa-input
            label="Key ID"
            autocomplete="off"
            spellcheck={false}
            required
            maxlength={10}
            value={fields.keyId}
            onInput={(event) => onChange({ keyId: inputValue(event).toUpperCase() })}
          >
            <FieldHint hint="Shown beside the key you downloaded." error={errors.keyId} />
          </wa-input>
        </div>
      )}
      {fields.kind === SocialProviderKind.MICROSOFT && (
        <wa-input
          label="Tenant"
          autocomplete="off"
          spellcheck={false}
          placeholder="common"
          hint="common takes work, school, and personal accounts; organizations and consumers take one side; a tenant ID or domain takes one directory. Empty means common."
          value={fields.tenant}
          onInput={(event) => onChange({ tenant: inputValue(event) })}
        />
      )}
      {fields.kind === SocialProviderKind.GITLAB && (
        <wa-input
          label="GitLab URL"
          type="url"
          inputmode="url"
          autocomplete="off"
          placeholder="https://gitlab.com"
          value={fields.baseUri}
          onInput={(event) => onIssuerChange({ baseUri: inputValue(event) })}
        >
          <FieldHint
            hint="For a self-managed GitLab. Empty means gitlab.com."
            error={errors.baseUri}
          />
        </wa-input>
      )}
      {fields.kind === SocialProviderKind.OIDC && (
        <>
          <wa-input
            label="Issuer"
            type="url"
            inputmode="url"
            autocomplete="off"
            required
            placeholder="https://id.example.com"
            value={fields.issuer}
            onInput={(event) => onIssuerChange({ issuer: inputValue(event) })}
          >
            <FieldHint
              hint="Its discovery document is read from /.well-known/openid-configuration under this URL, and must name this issuer exactly."
              error={errors.issuer}
            />
          </wa-input>
          <wa-input
            label="Extra scopes"
            autocomplete="off"
            spellcheck={false}
            placeholder="profile groups"
            hint="Separated by spaces, beyond openid and email, which are always asked for. At most 20."
            value={fields.scopes}
            onInput={(event) => onChange({ scopes: inputValue(event) })}
          />
          <wa-switch
            checked={fields.trustUnverifiedEmail}
            hint="Treats every address from this issuer as verified, even without email_verified. Turn it on only for an issuer that verifies every address: with it on, whoever controls an account there can take over the user with that address here."
            onChange={(event) => onChange({ trustUnverifiedEmail: inputChecked(event) })}
          >
            Trust addresses the issuer has not marked verified
          </wa-switch>
        </>
      )}
    </>
  );
}
