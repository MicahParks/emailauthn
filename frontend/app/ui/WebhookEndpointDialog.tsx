import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useState } from "react";
import type { WebhookEndpoint } from "~/gen/emailauthn/admin/v1/webhook_pb";
import { WebhookService } from "~/gen/emailauthn/admin/v1/webhook_service_pb";
import type { EventType } from "~/gen/emailauthn/v1/event_pb";
import { Failure } from "./Failure";
import { FormDialog, useResourceSave } from "./FormDialog";
import { inputChecked, inputValue, useSeed } from "./form";
import { WebhookEventSelect } from "./WebhookEvents";

export function WebhookEndpointDialog({
  open,
  endpoint,
  parent,
  onClose,
  onCreated,
}: {
  open: boolean;
  endpoint: WebhookEndpoint | null;
  parent: string;
  onClose: () => void;
  onCreated: (endpoint: WebhookEndpoint) => void;
}) {
  const [uri, setUri] = useState("");
  const [eventTypes, setEventTypes] = useState<EventType[]>([]);
  const [disabled, setDisabled] = useState(false);
  const [etag, setEtag] = useState("");

  const save = useResourceSave(
    WebhookService.method.createWebhookEndpoint,
    WebhookService.method.updateWebhookEndpoint,
    {
      saved: "Endpoint saved.",
      onCreated: (response) => {
        if (response.webhookEndpoint) onCreated(response.webhookEndpoint);
      },
      onClose,
    },
  );
  const reseed = useSeed(open, endpoint?.name, () => {
    setUri(endpoint?.uri ?? "");
    setEventTypes(endpoint?.eventTypes ?? []);
    setDisabled(endpoint?.disabled ?? false);
    setEtag(endpoint?.etag ?? "");
    save.reset();
  });

  const submit = () => {
    if (endpoint) {
      save.update({
        webhookEndpoint: { name: endpoint.name, etag, uri, eventTypes, disabled },
        updateMask: { paths: ["uri", "event_types", "disabled"] },
      });
    } else {
      save.create({ parent, webhookEndpoint: { uri, eventTypes, disabled } });
    }
  };

  return (
    <FormDialog
      label={endpoint ? "Edit endpoint" : "New endpoint"}
      open={open}
      submitLabel={endpoint ? "Save" : "Create endpoint"}
      pending={save.pending}
      disabled={save.stale}
      onSubmit={submit}
      onClose={onClose}
    >
      <wa-input
        label="URL"
        type="url"
        inputmode="url"
        hint="Events are sent here as POST requests. Use https."
        placeholder="https://api.example.com/webhooks/emailauthn"
        required
        value={uri}
        onInput={(event) => setUri(inputValue(event))}
      />
      <WebhookEventSelect value={eventTypes} onChange={setEventTypes} />
      {endpoint ? (
        <wa-switch
          checked={!disabled}
          hint="A disabled endpoint receives nothing, and events that happen meanwhile are not queued for it."
          onChange={(event) => setDisabled(!inputChecked(event))}
        >
          Enabled
        </wa-switch>
      ) : (
        <wa-switch
          checked={disabled}
          hint="Nothing is delivered until you enable it."
          onChange={(event) => setDisabled(inputChecked(event))}
        >
          Start disabled
        </wa-switch>
      )}
      <Failure error={save.failure} what="This endpoint" onReloaded={reseed} />
    </FormDialog>
  );
}
