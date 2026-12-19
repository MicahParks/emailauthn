import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useMutation } from "@connectrpc/connect-query";
import { faArrowPointer } from "@fortawesome/sharp-regular-svg-icons/faArrowPointer";
import { faArrowsRotate } from "@fortawesome/sharp-regular-svg-icons/faArrowsRotate";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type FormEvent } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import type { EmailProvider } from "~/gen/emailauthn/admin/v1/email_provider_pb";
import { EmailProviderService } from "~/gen/emailauthn/admin/v1/email_provider_service_pb";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { Failure, isStale, useChangedElsewhere } from "~/ui/Failure";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import { useDraft, type FollowEtag } from "./draft";
import { ProviderFieldInput } from "./ProviderForm";
import {
  acceptsEvents,
  fieldRequired,
  providerConfig,
  providerSpec,
  providerValues,
  storedSecret,
  type ProviderKind,
} from "./providers";

export function DeliveryTracking({
  provider,
  kind,
  onMoved,
}: {
  provider: EmailProvider;
  kind: ProviderKind;
  onMoved: FollowEtag;
}) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const spec = providerSpec(kind);
  const auth = spec.events;
  const draft = useDraft(providerValues(provider, kind));
  const [rotating, setRotating] = useState(false);
  const [rotated, setRotated] = useState(false);
  const changed = useChangedElsewhere("This email provider");

  const update = useMutation(EmailProviderService.method.updateEmailProvider, {
    onMutate: () => draft.value,
    onSuccess: async (response, request, sent) => {
      onMoved(request.emailProvider?.etag ?? "", response.emailProvider?.etag ?? "");
      await refresh();
      draft.settle(sent);
      const accepted = response.emailProvider && acceptsEvents(response.emailProvider, kind);
      toast.success((accepted ? auth?.saved : (auth?.cleared ?? auth?.saved)) ?? "");
    },
  });
  const rotate = useMutation(EmailProviderService.method.rotateEmailProviderWebhookToken, {
    onSuccess: async (response, request) => {
      onMoved(request.etag ?? "", response.emailProvider?.etag ?? "");
      await refresh();
      setRotating(false);
      setRotated(true);
      toast.success("Webhook URL rotated. The old URL no longer works.");
    },
    onError: (error) => {
      setRotating(false);
      changed.onError(error);
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (update.isPending) return;
    update.mutate({
      emailProvider: {
        name: provider.name,
        etag: provider.etag,
        fromAddress: provider.fromAddress,
        fromName: provider.fromName,
        replyTo: provider.replyTo,
        config: providerConfig(kind, draft.value),
      },
    });
  };

  return (
    <>
      {changed.notice}
      <Section
        title="Delivery tracking"
        description="Your provider tells EmailAuthn when an email is delivered, bounces, or is reported as spam. A hard bounce or a complaint adds the address to the suppression list."
        actions={
          auth &&
          (acceptsEvents(provider, kind) ? (
            <wa-badge variant="success" appearance="filled-outlined">
              <FontAwesomeIcon slot="start" icon={faCircleCheck} />
              Accepting events
            </wa-badge>
          ) : (
            <wa-badge variant="warning" appearance="filled-outlined">
              <FontAwesomeIcon slot="start" icon={faTriangleExclamation} />
              Refusing events
            </wa-badge>
          ))
        }
      >
        <div className="flex flex-col gap-5">
          {spec.tracking.length === 0 ? (
            <p className="text-sm">
              SMTP reports no delivery events. An email's status stays at sent, and no address is
              suppressed on its own.
            </p>
          ) : (
            <>
              <div className="flex flex-col gap-1.5">
                <span className="text-sm text-quiet">Webhook URL</span>
                {isAdmin ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <CopyValue value={provider.webhookUri} label="webhook URL" wrap />
                    <wa-button size="s" appearance="outlined" onClick={() => setRotating(true)}>
                      <FontAwesomeIcon slot="start" icon={faArrowsRotate} />
                      Rotate
                    </wa-button>
                  </div>
                ) : (
                  <p className="text-sm">
                    A project admin can see the webhook URL. It holds a token, so other roles are
                    not shown it.
                  </p>
                )}
                {rotated && (
                  <wa-callout variant="warning" size="s" className="mt-1.5 max-w-2xl">
                    <FontAwesomeIcon slot="icon" icon={faArrowsRotate} />
                    <strong className="font-medium">This is the new URL.</strong> The old one no
                    longer works. Give your provider this one: its events are refused until it has
                    it.
                  </wa-callout>
                )}
              </div>
              <ol className="flex max-w-2xl list-decimal flex-col gap-1.5 pl-5 text-sm">
                {spec.tracking.map((step) => (
                  <li key={step}>{step}</li>
                ))}
              </ol>
            </>
          )}
          {auth && (
            <form onSubmit={submit} className="flex max-w-xl flex-col gap-4">
              {auth.fields.map((field) => (
                <ProviderFieldInput
                  key={field.key}
                  field={field}
                  value={draft.value[field.key] ?? ""}
                  stored={storedSecret(provider, kind, field)}
                  required={fieldRequired(field, draft.value)}
                  disabled={!isAdmin}
                  onChange={(value) => draft.set({ [field.key]: value })}
                />
              ))}
              <Failure
                error={update.error}
                what="This email provider"
                onReloaded={() => {
                  draft.reset();
                  update.reset();
                }}
              />
              {isAdmin && (
                <div>
                  <wa-button
                    type="submit"
                    appearance="outlined"
                    disabled={!draft.dirty || isStale(update.error)}
                    loading={update.isPending}
                  >
                    {auth.save}
                  </wa-button>
                </div>
              )}
            </form>
          )}
          <wa-callout variant="neutral" size="s">
            <FontAwesomeIcon slot="icon" icon={faArrowPointer} />
            EmailAuthn turns click tracking off for each message where the provider allows it. If
            yours sets click tracking for a whole domain or account, turn it off there: a rewritten
            magic link does not work.
          </wa-callout>
        </div>
      </Section>

      <Confirm
        open={rotating}
        title="Rotate the webhook URL?"
        confirmLabel="Rotate URL"
        danger
        pending={rotate.isPending}
        onConfirm={() => rotate.mutate({ name: provider.name, etag: provider.etag })}
        onClose={() => setRotating(false)}
      >
        The current URL stops working at once, and every event {spec.label} sends to it is refused.
        You get a new URL, and no delivery, bounce, or complaint is recorded until you give{" "}
        {spec.label} the new one.
      </Confirm>
    </>
  );
}
