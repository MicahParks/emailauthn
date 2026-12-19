import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/drawer/drawer.js";
import "@awesome.me/webawesome-pro/dist/components/tooltip/tooltip.js";
import { useQuery } from "@connectrpc/connect-query";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faFilter } from "@fortawesome/sharp-regular-svg-icons/faFilter";
import { faListTimeline } from "@fortawesome/sharp-regular-svg-icons/faListTimeline";
import { useId, type ReactNode } from "react";
import { Link } from "react-router";
import { lastSegment } from "~/api/names";
import { isUnanswerable } from "~/api/transport";
import {
  actorKindLabel,
  actorText,
  eventKind,
  eventTypeName,
  outcomeLabel,
  reasonText,
  sourceLabel,
  targetTypeText,
} from "~/data/events";
import { describeAgent } from "~/data/format";
import { SecurityEventService } from "~/gen/emailauthn/admin/v1/security_event_service_pb";
import { EventOutcome, type Event } from "~/gen/emailauthn/v1/event_pb";
import { Code } from "~/ui/Code";
import { CodeBlock } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Definition, EmptyState } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Moment } from "~/ui/Time";
import { ACTOR_KINDS } from "./filter";

type Narrow = (changes: Record<string, string>) => void;

function FilterBy({
  what,
  onClick,
  children,
}: {
  what: string;
  onClick: () => void;
  children: ReactNode;
}) {
  const id = useId();
  const label = `Filter the log by this ${what}`;
  return (
    <span className="flex items-center gap-x-1.5">
      <span className="flex min-w-0">{children}</span>
      <wa-button
        id={id}
        data-icon
        className="shrink-0"
        size="s"
        appearance="plain"
        onClick={onClick}
      >
        <FontAwesomeIcon icon={faFilter} />
        <span className="sr-only">{label}</span>
      </wa-button>
      <wa-tooltip for={id}>{label}</wa-tooltip>
    </span>
  );
}

function Line({ children }: { children: ReactNode }) {
  return <span className="flex flex-wrap items-center gap-x-3 gap-y-1.5">{children}</span>;
}

function Detail({
  event,
  usersPath,
  project,
  onNarrow,
}: {
  event: Event;
  usersPath: string | undefined;
  project: string | undefined;
  onNarrow: Narrow;
}) {
  const actor = event.actor;
  const target = event.target;
  const failed = event.outcome === EventOutcome.FAILURE;
  const actorParam = ACTOR_KINDS.find((option) => option.kind === actor?.kind)?.param ?? "";
  const userId = lastSegment(event.endUser);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <wa-badge variant={failed ? "danger" : "success"} appearance="filled">
          {outcomeLabel(failed ? EventOutcome.FAILURE : EventOutcome.SUCCESS)}
        </wa-badge>
        <Code>{eventTypeName(event.type)}</Code>
        <span className="text-sm text-quiet">
          <Moment value={event.createTime} />
        </span>
      </div>
      <dl className="divide-y divide-line line-y">
        {event.reason && (
          <Definition term="Reason">
            {reasonText(event.reason)} <Code className="text-quiet">{event.reason}</Code>
          </Definition>
        )}
        {actor && (
          <Definition term="Actor">
            <Line>
              <span className="min-w-0 break-all">{actorText(event)}</span>
              {actor.label !== "" && (
                <span className="text-quiet">{actorKindLabel(actor.kind)}</span>
              )}
              {actor.agent && <span className="text-quiet">through {actor.agent}</span>}
            </Line>
            {actor.id && (
              <FilterBy
                what="actor"
                onClick={() => onNarrow({ actor: actorParam, actor_id: actor.id })}
              >
                <CopyValue value={actor.id} label="actor ID" />
              </FilterBy>
            )}
          </Definition>
        )}
        {target && (target.label || target.type) && (
          <Definition term="Target">
            <Line>
              {(target.label || target.id) && (
                <span className="min-w-0 break-all">{target.label || target.id}</span>
              )}
              <span className="text-quiet">{targetTypeText(target.type)}</span>
            </Line>
            {target.resource && (
              <Code wrap="all" className="mt-1 block text-quiet">
                {target.resource}
              </Code>
            )}
          </Definition>
        )}
        {event.email && (
          <Definition term="Address">
            <FilterBy what="address" onClick={() => onNarrow({ email: event.email })}>
              <span className="min-w-0 break-all">{event.email}</span>
            </FilterBy>
          </Definition>
        )}
        {event.endUser && (
          <Definition term="User">
            {usersPath ? (
              <FilterBy what="user" onClick={() => onNarrow({ user: userId })}>
                <Link
                  to={`${usersPath}/${userId}`}
                  className="font-mono text-[0.8125rem] font-medium text-brand-text hover:underline"
                >
                  {userId}
                </Link>
              </FilterBy>
            ) : (
              <Code wrap="all">{event.endUser}</Code>
            )}
          </Definition>
        )}
        {event.ipAddress && (
          <Definition term="IP address">
            <FilterBy what="IP address" onClick={() => onNarrow({ ip: event.ipAddress })}>
              <Code wrap="all">{event.ipAddress}</Code>
            </FilterBy>
          </Definition>
        )}
        {event.userAgent && (
          <Definition term="User agent">
            {describeAgent(event.userAgent)}
            {describeAgent(event.userAgent) !== event.userAgent && (
              <code className="mt-1 block font-mono text-xs break-all text-quiet">
                {event.userAgent}
              </code>
            )}
          </Definition>
        )}
        {sourceLabel(event.source) && (
          <Definition term="Source">{sourceLabel(event.source)}</Definition>
        )}
        {event.oidcClientId && (
          <Definition term="OIDC client">
            <CopyValue value={event.oidcClientId} label="OIDC client ID" />
          </Definition>
        )}
        {project && <Definition term="Project">{project}</Definition>}
        {event.requestId && (
          <Definition term="Request ID">
            <FilterBy what="request" onClick={() => onNarrow({ request: event.requestId })}>
              <CopyValue value={event.requestId} label="request ID" />
            </FilterBy>
          </Definition>
        )}
        <Definition term="Event ID">
          <CopyValue value={lastSegment(event.name)} label="event ID" />
        </Definition>
      </dl>
      {event.detail && Object.keys(event.detail).length > 0 && (
        <div>
          <h3 className="mb-2 font-medium">Detail</h3>
          <CodeBlock code={JSON.stringify(event.detail, null, 2)} label="event detail" wrap />
        </div>
      )}
    </div>
  );
}

export function EventDrawer({
  id,
  loaded,
  usersPath,
  project,
  onNarrow,
  onClose,
}: {
  id: string;
  loaded: Event | undefined;
  usersPath?: string;
  project?: (event: Event) => string;
  onNarrow: Narrow;
  onClose: () => void;
}) {
  const fetched = useQuery(
    SecurityEventService.method.getSecurityEvent,
    { name: `events/${id}` },
    { enabled: id !== "" && !loaded },
  );
  const shown = loaded ?? fetched.data?.event;
  const missing = !shown && isUnanswerable(fetched.error);
  const detail = (event: Event) => (
    <Detail event={event} usersPath={usersPath} project={project?.(event)} onNarrow={onNarrow} />
  );
  let body: ReactNode = null;
  if (loaded) body = detail(loaded);
  else if (missing) {
    body = (
      <EmptyState icon={faListTimeline} title="Event not found">
        No event with this ID is in the log you can read. It may be older than the log keeps, or
        belong to a project you are not in.
      </EmptyState>
    );
  } else if (id !== "") {
    body = (
      <QueryView query={fetched} rows={6}>
        {(data) => data.event && detail(data.event)}
      </QueryView>
    );
  }
  return (
    <wa-drawer
      label={shown ? eventKind(shown.type).label : "Event"}
      open={id !== ""}
      data-detail
      onwa-hide={(hide: globalThis.Event) => {
        if (hide.target === hide.currentTarget) onClose();
      }}
    >
      {body}
    </wa-drawer>
  );
}
