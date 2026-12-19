import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/divider/divider.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/number-input/number-input.js";
import { useMutation } from "@connectrpc/connect-query";
import { faPaperPlane } from "@fortawesome/sharp-regular-svg-icons/faPaperPlane";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type FormEvent, type ReactNode } from "react";
import { useEmailFate, useProject, useRefresh } from "~/dashboard/context";
import type { EmailProvider } from "~/gen/emailauthn/admin/v1/email_provider_pb";
import { EmailProviderService } from "~/gen/emailauthn/admin/v1/email_provider_service_pb";
import { Confirm } from "~/ui/Confirm";
import { Failure, isStale, useChangedElsewhere } from "~/ui/Failure";
import { inputValue, keptSecretHint } from "~/ui/form";
import { Section } from "~/ui/Page";
import { Segmented } from "~/ui/Segmented";
import { toast } from "~/ui/toast";
import { ChoiceCards } from "./ChoiceCards";
import { useDraft, usePinnedEtag, type FollowEtag } from "./draft";
import {
  fieldRequired,
  providerConfig,
  providers,
  providerSpec,
  providerValues,
  secretMoved,
  storedSecret,
  type ProviderField,
  type ProviderKind,
} from "./providers";

export function ProviderFieldInput({
  field,
  value,
  stored,
  moved = false,
  required,
  disabled,
  onChange,
}: {
  field: ProviderField;
  value: string;
  stored: string | undefined;
  moved?: boolean;
  required: boolean;
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  if (field.choices) {
    return (
      <Segmented
        label={field.label}
        value={value}
        choices={field.choices}
        disabled={disabled}
        onChange={onChange}
      />
    );
  }
  if (field.type === "number") {
    return (
      <wa-number-input
        label={field.label}
        min={1}
        max={65535}
        withoutSteppers
        required={required}
        disabled={disabled}
        value={value}
        onInput={(event) => onChange(inputValue(event))}
      />
    );
  }
  const secret = field.type === "secret";
  const again = moved ? field.sentTo?.again : undefined;
  return (
    <wa-input
      label={field.label}
      type={secret ? "password" : "text"}
      passwordToggle={secret}
      autocomplete={secret ? "new-password" : "off"}
      spellcheck={false}
      placeholder={field.placeholder}
      hint={stored === undefined ? field.hint : (again ?? keptSecretHint(stored))}
      required={again !== undefined || (required && stored === undefined)}
      minlength={field.minLength}
      disabled={disabled}
      value={value}
      onInput={(event) => onChange(inputValue(event))}
    />
  );
}

export function ProviderForm({
  name,
  provider,
  etag,
  children,
}: {
  name: string;
  provider: EmailProvider | undefined;
  etag: string;
  children?: (follow: FollowEtag) => ReactNode;
}) {
  const { project, isAdmin } = useProject();
  const refresh = useRefresh();
  const local = useEmailFate(project) === "logged";
  const savedKind = provider?.config.case;
  const [picked, setPicked] = useState<ProviderKind>();
  const kind = picked ?? savedKind;
  const [removing, setRemoving] = useState(false);
  const shared = useDraft({
    fromAddress: provider?.fromAddress ?? "",
    fromName: provider?.fromName ?? "",
    replyTo: provider?.replyTo ?? "",
  });
  const config = useDraft(providerValues(provider, kind ?? "resend"));
  const dirty = shared.dirty || config.dirty || kind !== savedKind;
  const pin = usePinnedEtag(dirty, etag);
  const changed = useChangedElsewhere("This email provider", "");
  const clear = () => {
    setPicked(undefined);
    shared.reset();
    config.reset();
  };

  const update = useMutation(EmailProviderService.method.updateEmailProvider, {
    onMutate: () => ({ picked, shared: shared.value, config: config.value }),
    onSuccess: async (response, request, sent) => {
      pin.follow(request.emailProvider?.etag ?? "", response.emailProvider?.etag ?? "");
      await refresh();
      setPicked((current) => (current === sent.picked ? undefined : current));
      shared.settle(sent.shared);
      config.settle(sent.config);
      toast.success(
        local
          ? "Provider saved. Local mode logs every email, so nothing is sent through it."
          : "Provider saved. Send a test email to verify it.",
      );
    },
  });
  const remove = useMutation(EmailProviderService.method.deleteEmailProvider, {
    onSuccess: async () => {
      await refresh();
      setRemoving(false);
      clear();
      toast.success(
        local
          ? "Provider removed. Local mode logs this project's emails either way."
          : "Provider removed. Emails are captured in the email log until you add one.",
      );
    },
    onError: (error) => {
      setRemoving(false);
      changed.onError(error);
    },
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!kind || update.isPending) return;
    update.mutate({
      emailProvider: {
        name,
        etag: pin.etag,
        ...shared.value,
        config: providerConfig(kind, config.value),
      },
    });
  };
  const discard = () => {
    clear();
    update.reset();
  };

  return (
    <>
      <Section
        title="Sending account"
        description="Where this project's emails are sent from. Credentials are stored encrypted and never shown again."
      >
        {!provider && (
          <wa-callout variant="brand" size="s" className="mb-6">
            <FontAwesomeIcon slot="icon" icon={faPaperPlane} />
            <strong className="font-medium">No provider yet.</strong>{" "}
            {local
              ? "In local mode every email is logged, not sent, with or without a provider. One saved here sends nothing while the instance is in local mode."
              : "Emails go out through your own sending account. Until you connect one, this project captures every email in the email log, with its code and link, and sends nothing."}
          </wa-callout>
        )}
        <ChoiceCards
          label={provider ? "Provider" : "Choose a provider"}
          value={kind}
          columns="sm:grid-cols-2 xl:grid-cols-3"
          disabled={!isAdmin}
          choices={providers.map((spec) => ({
            value: spec.kind,
            title: spec.label,
            description: spec.blurb,
          }))}
          onChange={(next) => {
            setPicked(next === savedKind ? undefined : next);
            config.reset();
            update.reset();
          }}
        />
        {kind && (
          <form onSubmit={submit} className="mt-6 flex max-w-xl flex-col gap-5">
            <wa-input
              label="From address"
              type="email"
              required
              placeholder="auth@example.com"
              hint="The address your emails come from. Its domain must be verified with the provider."
              disabled={!isAdmin}
              value={shared.value.fromAddress}
              onInput={(event) => shared.set({ fromAddress: inputValue(event) })}
            />
            <wa-input
              label="From name"
              placeholder={project.displayName}
              hint="Shown beside the address in the inbox. Optional."
              disabled={!isAdmin}
              value={shared.value.fromName}
              onInput={(event) => shared.set({ fromName: inputValue(event) })}
            />
            <wa-input
              label="Reply-to"
              type="email"
              placeholder="support@example.com"
              hint="Where a reply goes. Optional."
              disabled={!isAdmin}
              value={shared.value.replyTo}
              onInput={(event) => shared.set({ replyTo: inputValue(event) })}
            />
            <wa-divider style={{ "--spacing": "0" }}></wa-divider>
            {providerSpec(kind).fields.map((field) => (
              <ProviderFieldInput
                key={`${kind}.${field.key}`}
                field={field}
                value={config.value[field.key] ?? ""}
                stored={storedSecret(provider, kind, field)}
                moved={secretMoved(provider, kind, field, config.value)}
                required={fieldRequired(field, config.value)}
                disabled={!isAdmin}
                onChange={(value) => config.set({ [field.key]: value })}
              />
            ))}
            <Failure error={update.error} what="This email provider" onReloaded={discard} />
            {changed.notice}
            {isAdmin && (
              <div className="flex flex-wrap items-center justify-between gap-3">
                <wa-button
                  type="submit"
                  variant="brand"
                  disabled={!dirty || isStale(update.error)}
                  loading={update.isPending}
                >
                  Save provider
                </wa-button>
                {provider && (
                  <wa-button
                    variant="danger"
                    appearance="outlined"
                    onClick={() => setRemoving(true)}
                  >
                    Remove provider
                  </wa-button>
                )}
              </div>
            )}
          </form>
        )}

        <Confirm
          open={removing}
          title="Remove this provider?"
          confirmLabel="Remove provider"
          danger
          pending={remove.isPending}
          onConfirm={() => remove.mutate({ name, etag })}
          onClose={() => setRemoving(false)}
        >
          {local
            ? "The stored credentials are deleted. In local mode this project's emails are logged, not sent, with or without a provider."
            : "This project stops sending email at once: every email is captured in the email log instead, so nobody receives a code or a link until you add a provider again. The stored credentials are deleted."}
        </Confirm>
      </Section>
      {children?.(pin.follow)}
    </>
  );
}
