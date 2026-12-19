import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import "@awesome.me/webawesome-pro/dist/components/textarea/textarea.js";
import { useState } from "react";
import { errorMessage, errorReason } from "~/api/transport";
import {
  callbackUri,
  changedPaths,
  fieldErrors,
  PROVIDER_KINDS,
  providerFields,
  providerKind,
  providerSettings,
  secretDestination,
  type ProviderFields,
} from "~/data/social";
import type { SocialProvider } from "~/gen/emailauthn/admin/v1/social_provider_pb";
import { SocialProviderService } from "~/gen/emailauthn/admin/v1/social_provider_service_pb";
import { SocialProviderKind } from "~/gen/emailauthn/v1/social_identity_pb";
import { CopyValue } from "./CopyValue";
import { Failure } from "./Failure";
import { FieldHint } from "./FieldHint";
import { FormDialog, useResourceSave } from "./FormDialog";
import { inputChecked, inputValue, keptSecretHint, useSeed } from "./form";
import { ProviderSettingsFields } from "./SocialProviderSettings";

export function SocialProviderDialog({
  open,
  provider,
  parent,
  issuer,
  onClose,
  onCreated,
}: {
  open: boolean;
  provider: SocialProvider | null;
  parent: string;
  issuer: string;
  onClose: () => void;
  onCreated: (provider: SocialProvider) => void;
}) {
  const [fields, setFields] = useState(() => providerFields(provider));
  const [etag, setEtag] = useState("");
  const set = (patch: Partial<ProviderFields>) =>
    setFields((current) => ({ ...current, ...patch }));

  const save = useResourceSave(
    SocialProviderService.method.createSocialProvider,
    SocialProviderService.method.updateSocialProvider,
    {
      saved: "Provider saved.",
      onCreated: (response) => {
        if (response.socialProvider) onCreated(response.socialProvider);
      },
      onClose,
    },
  );
  const reseed = useSeed(open, provider?.name, () => {
    setFields(providerFields(provider));
    setEtag(provider?.etag ?? "");
    save.reset();
  });

  const spec = providerKind(fields.kind);
  const paths = provider ? changedPaths(fields, providerFields(provider)) : [];
  const reason = errorReason(save.failure);
  const issuerRefused = reason === "SOCIAL_ISSUER_INVALID" ? errorMessage(save.failure) : undefined;
  const idTaken =
    reason === "ALREADY_EXISTS"
      ? "This project already has a provider with this ID. Choose another."
      : undefined;
  const local = fieldErrors(fields);
  const errors = {
    ...local.errors,
    id: local.errors.id ?? idTaken,
    baseUri: local.errors.baseUri ?? issuerRefused,
    issuer: local.errors.issuer ?? issuerRefused,
  };
  const atField =
    (issuerRefused !== undefined &&
      (fields.kind === SocialProviderKind.OIDC || fields.kind === SocialProviderKind.GITLAB)) ||
    idTaken !== undefined;

  const submit = () => {
    if (local.invalid) return;
    const settings = providerSettings(fields);
    if (provider) {
      if (paths.length === 0) return onClose();
      save.update({
        socialProvider: {
          name: provider.name,
          etag,
          displayName: fields.displayName.trim(),
          allowSignUp: fields.allowSignUp,
          clientId: fields.clientId.trim(),
          clientSecret: fields.clientSecret,
          settings,
        },
        updateMask: { paths },
      });
      return;
    }
    save.create({
      parent,
      socialProvider: {
        id: fields.id,
        kind: fields.kind,
        displayName: fields.displayName.trim(),
        enabled: fields.enabled,
        allowSignUp: fields.allowSignUp,
        clientId: fields.clientId.trim(),
        clientSecret: fields.clientSecret,
        settings,
      },
    });
  };
  const moved =
    provider !== null && secretDestination(fields) !== secretDestination(providerFields(provider));
  const secretKept = !moved && (provider?.clientSecretSet ?? false);
  const secretHint = moved
    ? `${fields.kind === SocialProviderKind.GITLAB ? "The GitLab URL" : "The issuer"} changed, so enter the ${spec.secretLabel.toLowerCase()} again. The stored one is never sent to a server it was not entered for.`
    : secretKept
      ? keptSecretHint(provider?.clientSecretHint ?? "")
      : "Stored encrypted and never shown again.";

  return (
    <FormDialog
      label={provider ? `Edit ${provider.displayName}` : "Add a social provider"}
      open={open}
      submitLabel={provider ? "Save" : "Add provider"}
      pending={save.pending}
      disabled={save.stale}
      onSubmit={submit}
      onClose={onClose}
    >
      {!provider && (
        <>
          <wa-select
            label="Provider"
            value={String(fields.kind)}
            onChange={(event) => {
              const kind = Number(inputValue(event)) as SocialProviderKind;
              setFields({ ...providerFields(null), kind, id: providerKind(kind).slug });
            }}
          >
            <span slot="hint">{spec.where}</span>
            {PROVIDER_KINDS.map((option) => (
              <wa-option key={option.kind} value={String(option.kind)}>
                {option.label}
              </wa-option>
            ))}
          </wa-select>
          <wa-input
            label="ID"
            autocomplete="off"
            spellcheck={false}
            required
            maxlength={32}
            placeholder={fields.kind === SocialProviderKind.OIDC ? "okta" : undefined}
            value={fields.id}
            onInput={(event) => {
              set({ id: inputValue(event) });
              save.reset();
            }}
          >
            <FieldHint
              hint="Names the provider in the callback URL and the API. It cannot change later."
              error={errors.id}
            />
          </wa-input>
        </>
      )}
      <div>
        <h3 className="font-medium">Callback URL</h3>
        <p className="mt-0.5 mb-2 text-sm text-pretty text-quiet">
          Register this at the provider as the redirect URI, exactly as written.
        </p>
        {provider || (fields.id !== "" && !local.errors.id) ? (
          <CopyValue
            value={provider?.callbackUri ?? callbackUri(issuer, fields.id)}
            label="callback URL"
            wrap
          />
        ) : (
          <p className="text-sm text-quiet">Enter an ID to see it.</p>
        )}
      </div>
      <wa-input
        label={spec.clientIdLabel}
        autocomplete="off"
        spellcheck={false}
        required
        maxlength={255}
        value={fields.clientId}
        onInput={(event) => set({ clientId: inputValue(event) })}
      />
      {fields.kind === SocialProviderKind.APPLE ? (
        <wa-textarea
          data-code=""
          label={spec.secretLabel}
          rows={4}
          autocomplete="off"
          spellcheck={false}
          required={!secretKept}
          placeholder="-----BEGIN PRIVATE KEY-----"
          hint={`The whole file, with its BEGIN and END lines. ${secretHint}`}
          value={fields.clientSecret}
          onInput={(event) => set({ clientSecret: inputValue(event) })}
        />
      ) : (
        <wa-input
          label={spec.secretLabel}
          type="password"
          password-toggle
          autocomplete="off"
          required={!secretKept}
          hint={secretHint}
          value={fields.clientSecret}
          onInput={(event) => set({ clientSecret: inputValue(event) })}
        />
      )}
      <ProviderSettingsFields
        fields={fields}
        errors={errors}
        onChange={set}
        onIssuerChange={(patch) => {
          set(patch);
          save.reset();
        }}
      />
      <wa-input
        label="Button label"
        maxlength={64}
        placeholder={spec.slug === "" ? fields.id || "The ID" : spec.label}
        hint="What the sign-in page calls it: “Continue with …”. Empty uses the provider's name."
        value={fields.displayName}
        onInput={(event) => set({ displayName: inputValue(event) })}
      />
      <wa-switch
        checked={fields.allowSignUp}
        hint="Off: this provider signs in existing users only. An account with no user here is turned away, even while the project allows sign-ups."
        onChange={(event) => set({ allowSignUp: inputChecked(event) })}
      >
        New users may sign up with it
      </wa-switch>
      {!provider && (
        <wa-switch
          checked={fields.enabled}
          hint="Leave it off to test the provider first, then turn it on from the list."
          onChange={(event) => set({ enabled: inputChecked(event) })}
        >
          Show its button as soon as it is added
        </wa-switch>
      )}
      {!atField && <Failure error={save.failure} what="This provider" onReloaded={reseed} />}
    </FormDialog>
  );
}
