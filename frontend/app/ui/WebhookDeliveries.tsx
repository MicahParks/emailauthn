import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/drawer/drawer.js";
import "@awesome.me/webawesome-pro/dist/components/spinner/spinner.js";
import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import { faChevronRight } from "@fortawesome/sharp-regular-svg-icons/faChevronRight";
import { faPaperPlane } from "@fortawesome/sharp-regular-svg-icons/faPaperPlane";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useState } from "react";
import { lastSegment } from "~/api/names";
import { useRefresh } from "~/dashboard/context";
import type { Tone } from "~/data/event-groups";
import { eventTypeName } from "~/data/events";
import {
  WebhookDeliveryState,
  type WebhookDelivery,
  type WebhookEndpoint,
} from "~/gen/emailauthn/admin/v1/webhook_pb";
import { WebhookService } from "~/gen/emailauthn/admin/v1/webhook_service_pb";
import { Code } from "./Code";
import { CodeBlock, prettyJson } from "./CodeBlock";
import { CopyValue } from "./CopyValue";
import { EmptyState, Section } from "./Page";
import { QueryView } from "./Query";
import { Row, Table, Td, Th, ThActions } from "./Table";
import { Time } from "./Time";
import { toast } from "./toast";

const PAGE_SIZE = 20;
const POLL_MS = 3000;

const states: Partial<Record<WebhookDeliveryState, { label: string; variant: Tone }>> = {
  [WebhookDeliveryState.PENDING]: { label: "Pending", variant: "neutral" },
  [WebhookDeliveryState.SUCCEEDED]: { label: "Succeeded", variant: "success" },
  [WebhookDeliveryState.RETRYING]: { label: "Retrying", variant: "warning" },
  [WebhookDeliveryState.FAILED]: { label: "Failed", variant: "danger" },
};

function inFlight(delivery: WebhookDelivery): boolean {
  return (
    delivery.state === WebhookDeliveryState.PENDING ||
    delivery.state === WebhookDeliveryState.RETRYING
  );
}

function NextAttempt({ delivery }: { delivery: WebhookDelivery }) {
  return <Time value={inFlight(delivery) ? delivery.nextAttemptTime : undefined} />;
}

function DeliveryDetail({ delivery }: { delivery: WebhookDelivery }) {
  const heading = "mb-1.5 text-xs font-medium tracking-wide text-quiet uppercase";
  return (
    <div className="sticky left-0 flex w-[100cqi] flex-col gap-4 p-5">
      <div className="grid gap-4 lg:grid-cols-2">
        <div className="min-w-0">
          <h3 className={heading}>Request body</h3>
          <CodeBlock code={prettyJson(delivery.requestBody)} label="request body" />
        </div>
        <div className="min-w-0">
          <h3 className={heading}>Response</h3>
          {delivery.responseExcerpt === "" ? (
            <p className="text-sm text-quiet">
              {delivery.attemptCount === 0 ? "Not attempted yet." : "The response had no body."}
            </p>
          ) : (
            <CodeBlock code={delivery.responseExcerpt} label="response" wrap />
          )}
        </div>
      </div>
      <dl className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <dt className="text-quiet">Event ID</dt>
          <dd className="min-w-0">
            <CopyValue value={lastSegment(delivery.event)} label="event ID" />
          </dd>
        </div>
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <dt className="text-quiet">Delivery ID</dt>
          <dd className="min-w-0">
            <CopyValue value={lastSegment(delivery.name)} label="delivery ID" />
          </dd>
        </div>
      </dl>
    </div>
  );
}

export function WebhookDeliveries({
  endpoint,
  canWrite,
  sendingTest,
  onSendTest,
  onClose,
}: {
  endpoint: WebhookEndpoint | null;
  canWrite: boolean;
  sendingTest: boolean;
  onSendTest: (endpoint: WebhookEndpoint) => void;
  onClose: () => void;
}) {
  const refresh = useRefresh();
  const [last, setLast] = useState(endpoint);
  const [expanded, setExpanded] = useState("");
  const shown = endpoint ?? last;

  useEffect(() => {
    if (endpoint) setLast(endpoint);
  }, [endpoint]);

  const deliveries = useInfiniteQuery(
    WebhookService.method.listWebhookDeliveries,
    { parent: shown?.name ?? "", pageSize: PAGE_SIZE, pageToken: "" },
    {
      enabled: endpoint !== null,
      staleTime: 0,
      pageParamKey: "pageToken",
      getNextPageParam: (page) => page.nextPageToken || undefined,
      refetchInterval: (query) =>
        query.state.data?.pages.some((page) => page.deliveries.some(inFlight)) ? POLL_MS : false,
    },
  );
  const retry = useMutation(WebhookService.method.retryWebhookDelivery, {
    onSuccess: async () => {
      await refresh();
      toast.success("Retry scheduled. The next attempt starts within a few seconds.");
    },
    onError: (error) => toast.error(error),
  });

  const sendTest = canWrite && shown && (
    <wa-button
      size="s"
      appearance="outlined"
      loading={sendingTest}
      onClick={() => onSendTest(shown)}
    >
      Send test event
    </wa-button>
  );
  const settling = deliveries.data?.pages.some((page) => page.deliveries.some(inFlight)) ?? false;

  return (
    <wa-drawer
      label="Deliveries"
      open={endpoint !== null}
      data-wide
      onwa-hide={(event: Event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <Code wrap="all" className="min-w-0">
          {shown?.uri}
        </Code>
        {sendTest}
      </div>
      <Section flush>
        <QueryView query={deliveries}>
          {(data) => {
            const rows = data.pages.flatMap((page) => page.deliveries);
            if (rows.length === 0) {
              return (
                <EmptyState icon={faPaperPlane} title="No deliveries yet" action={sendTest}>
                  Each event this endpoint subscribes to appears here when it is sent.
                </EmptyState>
              );
            }
            return (
              <div className="@container">
                <Table label="Deliveries">
                  <thead>
                    <tr>
                      <Th>Event</Th>
                      <Th>State</Th>
                      <Th>Attempts</Th>
                      <Th>Response</Th>
                      <Th>Last attempt</Th>
                      <Th>Next attempt</Th>
                      <ThActions />
                    </tr>
                  </thead>
                  <tbody>
                    {rows.flatMap((delivery) => {
                      const open = expanded === delivery.name;
                      const state = states[delivery.state];
                      const main = (
                        <Row key={delivery.name}>
                          <Td>
                            <button
                              type="button"
                              aria-expanded={open}
                              className="-mx-2 flex items-center gap-2 px-2 py-1 font-mono text-[0.8125rem] hover:bg-lowered"
                              onClick={() => setExpanded(open ? "" : delivery.name)}
                            >
                              <FontAwesomeIcon
                                icon={faChevronRight}
                                className={`size-3 text-quiet transition-transform ${open ? "rotate-90" : ""}`}
                              />
                              {eventTypeName(delivery.eventType)}
                            </button>
                          </Td>
                          <Td>
                            <wa-badge variant={state?.variant ?? "neutral"} appearance="filled">
                              {state?.label ?? "Unknown"}
                            </wa-badge>
                          </Td>
                          <Td className="tabular-nums">{delivery.attemptCount}</Td>
                          <Td className="tabular-nums">
                            {delivery.responseCode > 0 ? (
                              delivery.responseCode
                            ) : (
                              <span className="text-quiet">—</span>
                            )}
                          </Td>
                          <Td>
                            <Time value={delivery.lastAttemptTime} />
                          </Td>
                          <Td>
                            <NextAttempt delivery={delivery} />
                          </Td>
                          <Td className="text-right">
                            {canWrite &&
                              (delivery.state === WebhookDeliveryState.RETRYING ||
                                delivery.state === WebhookDeliveryState.FAILED) && (
                                <wa-button
                                  size="s"
                                  appearance="outlined"
                                  loading={
                                    retry.isPending && retry.variables?.name === delivery.name
                                  }
                                  onClick={() => retry.mutate({ name: delivery.name })}
                                >
                                  Retry now
                                </wa-button>
                              )}
                          </Td>
                        </Row>
                      );
                      if (!open) return [main];
                      return [
                        main,
                        <tr key={`${delivery.name}/detail`} className="last:[&>td]:border-b-0">
                          <td colSpan={7} className="line-b">
                            <DeliveryDetail delivery={delivery} />
                          </td>
                        </tr>,
                      ];
                    })}
                  </tbody>
                </Table>
                {deliveries.hasNextPage && (
                  <div className="flex justify-center p-4 line-t">
                    <wa-button
                      appearance="outlined"
                      loading={deliveries.isFetchingNextPage}
                      onClick={() => deliveries.fetchNextPage()}
                    >
                      Load older deliveries
                    </wa-button>
                  </div>
                )}
              </div>
            );
          }}
        </QueryView>
      </Section>
      {settling && (
        <p className="flex items-center gap-2 text-sm text-quiet" role="status">
          <wa-spinner />
          Refreshing every few seconds until every delivery settles.
        </p>
      )}
    </wa-drawer>
  );
}
