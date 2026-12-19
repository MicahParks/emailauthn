import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faArrowsRotate } from "@fortawesome/sharp-regular-svg-icons/faArrowsRotate";
import { faPaperPlane } from "@fortawesome/sharp-regular-svg-icons/faPaperPlane";
import { faPen } from "@fortawesome/sharp-regular-svg-icons/faPen";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { faTrash } from "@fortawesome/sharp-regular-svg-icons/faTrash";
import { faWebhook } from "@fortawesome/sharp-regular-svg-icons/faWebhook";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { latestOf } from "~/api/names";
import { useProject, useRefresh } from "~/dashboard/context";
import type { WebhookEndpoint } from "~/gen/emailauthn/admin/v1/webhook_pb";
import { WebhookService } from "~/gen/emailauthn/admin/v1/webhook_service_pb";
import { Code } from "~/ui/Code";
import { Confirm } from "~/ui/Confirm";
import { useChangedElsewhere } from "~/ui/Failure";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { SecretReveal } from "~/ui/SecretReveal";
import { RowMenu } from "~/ui/RowMenu";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { WebhookDeliveries } from "~/ui/WebhookDeliveries";
import { WebhookEndpointDialog } from "~/ui/WebhookEndpointDialog";
import { eventTypeName } from "~/data/events";
import { WebhookVerifying } from "~/ui/WebhookVerifying";
import { PAGE_DOCS } from "~/site";

const SHOWN_EVENTS = 2;

const ACTIONS = [
  { value: "edit", label: "Edit", icon: faPen },
  { value: "test", label: "Send test event", icon: faPaperPlane },
  { value: "rotate", label: "Rotate secret", icon: faArrowsRotate },
  { value: "delete", label: "Delete", icon: faTrash, danger: true },
] as const;

type Action = (typeof ACTIONS)[number]["value"];

export default function ProjectWebhooks() {
  const { project, canDevelop } = useProject();
  const refresh = useRefresh();
  const [dialog, setDialog] = useState<{ open: boolean; endpoint: WebhookEndpoint | null }>({
    open: false,
    endpoint: null,
  });
  const [secret, setSecret] = useState<{ title: string; value: string } | null>(null);
  const [rotating, setRotating] = useState<WebhookEndpoint | null>(null);
  const [deleting, setDeleting] = useState<WebhookEndpoint | null>(null);
  const [viewing, setViewing] = useState("");
  const changed = useChangedElsewhere("This endpoint");

  const endpoints = useQuery(WebhookService.method.listWebhookEndpoints, { parent: project.name });

  const test = useMutation(WebhookService.method.sendTestWebhook, {
    onSuccess: async (_, variables) => {
      await refresh();
      setViewing(variables.name ?? "");
      toast.success("Test event queued.");
    },
    onError: (error) => toast.error(error),
  });
  const rotate = useMutation(WebhookService.method.rotateWebhookEndpointSecret, {
    onSuccess: async (response) => {
      await refresh();
      setRotating(null);
      setSecret({
        title: "Your new signing secret",
        value: response.webhookEndpoint?.secret ?? "",
      });
    },
    onError: (error) => toast.error(error),
  });
  const remove = useMutation(WebhookService.method.deleteWebhookEndpoint, {
    onSuccess: async () => {
      await refresh();
      setDeleting(null);
      toast.success("Endpoint deleted.");
    },
    onError: (error) => {
      setDeleting(null);
      changed.onError(error);
    },
  });

  const newButton = canDevelop && (
    <wa-button variant="brand" onClick={() => setDialog({ open: true, endpoint: null })}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New endpoint
    </wa-button>
  );
  const act = (action: Action, endpoint: WebhookEndpoint) => {
    if (action === "edit") setDialog({ open: true, endpoint });
    else if (action === "test") test.mutate({ name: endpoint.name });
    else if (action === "rotate") setRotating(endpoint);
    else setDeleting(endpoint);
  };

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.webhooks}
        title="Webhooks"
        description="Signed POST requests to your server when something happens in this project: a user signs up, a session is revoked, an email bounces."
        actions={newButton}
      />

      {changed.notice}
      <Section title="Endpoints" flush>
        <QueryView query={endpoints}>
          {(data) =>
            data.webhookEndpoints.length === 0 ? (
              <EmptyState icon={faWebhook} title="No endpoints yet" action={newButton}>
                Add the URL of your server to be told about events as they happen.
              </EmptyState>
            ) : (
              <Table label="Webhook endpoints">
                <thead>
                  <tr>
                    <Th>URL</Th>
                    <Th>Events</Th>
                    <Th>Status</Th>
                    <Th>Created</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {data.webhookEndpoints.map((endpoint) => (
                    <Row key={endpoint.name}>
                      <Td className="min-w-72">
                        <Code wrap="all">{endpoint.uri}</Code>
                      </Td>
                      <Td>
                        {endpoint.eventTypes.length === 0 ? (
                          "All events"
                        ) : (
                          <div className="flex flex-col items-start gap-0.5">
                            {endpoint.eventTypes.slice(0, SHOWN_EVENTS).map((type) => (
                              <code key={type} className="font-mono text-[0.8125rem]">
                                {eventTypeName(type)}
                              </code>
                            ))}
                            {endpoint.eventTypes.length > SHOWN_EVENTS && (
                              <span className="text-xs text-quiet">
                                and {endpoint.eventTypes.length - SHOWN_EVENTS} more
                              </span>
                            )}
                          </div>
                        )}
                      </Td>
                      <Td>
                        <wa-badge
                          variant={endpoint.disabled ? "neutral" : "success"}
                          appearance="filled"
                        >
                          {endpoint.disabled ? "Disabled" : "Enabled"}
                        </wa-badge>
                      </Td>
                      <Td>
                        <Time value={endpoint.createTime} />
                      </Td>
                      <Td className="text-right">
                        <div className="flex items-center justify-end gap-2">
                          <wa-button
                            size="s"
                            appearance="outlined"
                            onClick={() => setViewing(endpoint.name)}
                          >
                            Deliveries
                          </wa-button>
                          {canDevelop && (
                            <RowMenu
                              label={`More actions for ${endpoint.uri}`}
                              items={ACTIONS}
                              onSelect={(action) => act(action, endpoint)}
                            />
                          )}
                        </div>
                      </Td>
                    </Row>
                  ))}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      <WebhookVerifying />

      <WebhookEndpointDialog
        open={dialog.open}
        endpoint={latestOf(endpoints.data?.webhookEndpoints, dialog.endpoint)}
        parent={project.name}
        onClose={() => setDialog({ ...dialog, open: false })}
        onCreated={(endpoint) => {
          setDialog({ ...dialog, open: false });
          setSecret({ title: "Your endpoint's signing secret", value: endpoint.secret });
        }}
      />

      <WebhookDeliveries
        endpoint={endpoints.data?.webhookEndpoints.find((e) => e.name === viewing) ?? null}
        canWrite={canDevelop}
        sendingTest={test.isPending}
        onSendTest={(endpoint) => test.mutate({ name: endpoint.name })}
        onClose={() => setViewing("")}
      />

      <SecretReveal
        open={secret !== null}
        title={secret?.title ?? ""}
        label="signing secret"
        secret={secret?.value ?? ""}
        onClose={() => setSecret(null)}
      >
        <p className="text-sm text-quiet">
          Your server uses it to check the <code className="font-mono">EmailAuthn-Signature</code>{" "}
          header of each delivery.
        </p>
      </SecretReveal>

      <Confirm
        open={rotating !== null}
        title="Rotate the signing secret?"
        confirmLabel="Rotate secret"
        danger
        pending={rotate.isPending}
        onConfirm={() => rotating && rotate.mutate({ name: rotating.name })}
        onClose={() => setRotating(null)}
      >
        Deliveries to <code className="font-mono break-all">{rotating?.uri}</code> are signed with
        the new secret at once. Your server rejects them until it has the new secret, and rejected
        deliveries are retried.
      </Confirm>

      <Confirm
        open={deleting !== null}
        title="Delete this endpoint?"
        confirmLabel="Delete endpoint"
        danger
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate({ name: deleting.name, etag: deleting.etag })}
        onClose={() => setDeleting(null)}
      >
        <code className="font-mono break-all">{deleting?.uri}</code> stops receiving events, and its
        delivery history is removed. This cannot be undone.
      </Confirm>
    </>
  );
}
