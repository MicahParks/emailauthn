import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import type { ReactNode } from "react";
import { formatClock, formatDateTime, formatDay, toDate } from "~/api/time";
import {
  actorKindLabel,
  actorText,
  eventKind,
  eventSubject,
  eventTypeName,
  reasonText,
  sourceLabel,
  targetTypeText,
} from "~/data/events";
import { EventActorKind, type Event, type EventType } from "~/gen/emailauthn/v1/event_pb";
import { Row, Table, Td, Th } from "~/ui/Table";

const NONE = <span className="text-quiet">—</span>;
const FLUID = "w-[26%] max-w-0 min-w-36";

function EventBadge({ type }: { type: EventType }) {
  const kind = eventKind(type);
  return (
    <wa-badge variant={kind.tone} appearance="filled" title={eventTypeName(type)}>
      {kind.label}
    </wa-badge>
  );
}

function actorNote(event: Event): string {
  const actor = event.actor;
  if (!actor || actor.kind === EventActorKind.SYSTEM) return "";
  const kind = actor.label !== "" ? actorKindLabel(actor.kind) : "";
  const source = sourceLabel(event.source);
  const via = actor.agent ? `${source} (${actor.agent})` : source;
  return [kind, via].filter((part) => part !== "" && part !== actor.label).join(" · ");
}

export function SecurityEventTable({
  events,
  label,
  project,
  onOpen,
}: {
  events: Event[];
  label: string;
  project?: (event: Event) => ReactNode;
  onOpen: (event: Event) => void;
}) {
  return (
    <Table label={label}>
      <thead>
        <tr>
          <Th>Time</Th>
          <Th>Event</Th>
          {project && <Th>Project</Th>}
          <Th>Actor</Th>
          <Th>Subject</Th>
          <Th>IP address</Th>
        </tr>
      </thead>
      <tbody>
        {events.map((event) => {
          const subject = eventSubject(event);
          const note = actorNote(event);
          const when = `${formatDay(event.createTime)}, ${formatClock(event.createTime)}`;
          return (
            <Row key={event.name} onClick={() => onOpen(event)}>
              <Td className="whitespace-nowrap">
                <time
                  dateTime={toDate(event.createTime)?.toISOString()}
                  title={formatDateTime(event.createTime)}
                >
                  <span className="block tabular-nums">{formatClock(event.createTime)}</span>
                  <span className="block text-xs text-quiet">{formatDay(event.createTime)}</span>
                </time>
              </Td>
              <Td>
                <button
                  type="button"
                  className="-m-1 p-1 whitespace-nowrap"
                  aria-label={`${eventKind(event.type).label}, ${when}: open details`}
                  onClick={(click) => {
                    click.stopPropagation();
                    onOpen(event);
                  }}
                >
                  <EventBadge type={event.type} />
                </button>
                {event.reason && (
                  <div className="mt-0.5 max-w-52 text-xs wrap-break-word text-quiet">
                    {reasonText(event.reason)}
                  </div>
                )}
              </Td>
              {project && (
                <Td className={FLUID}>
                  <div className="truncate">{project(event) || NONE}</div>
                </Td>
              )}
              <Td className={FLUID}>
                <div className="truncate" title={actorText(event)}>
                  {actorText(event) || NONE}
                </div>
                {note && <div className="truncate text-xs text-quiet">{note}</div>}
              </Td>
              <Td className={FLUID}>
                <div className="truncate" title={subject}>
                  {subject || NONE}
                </div>
                {event.target?.type && (
                  <div className="truncate text-xs text-quiet">
                    {targetTypeText(event.target.type)}
                  </div>
                )}
              </Td>
              <Td className="font-mono text-[0.8125rem]">
                {event.ipAddress ? (
                  <span
                    className={
                      event.ipAddress.includes(":") ? "block w-30 break-all" : "whitespace-nowrap"
                    }
                  >
                    {event.ipAddress}
                  </span>
                ) : (
                  <span className="font-sans">{NONE}</span>
                )}
              </Td>
            </Row>
          );
        })}
      </tbody>
    </Table>
  );
}
